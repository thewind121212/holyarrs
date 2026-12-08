package discover

import (
	"container/list"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

const (
	vietnamSourceAuto   = "auto"
	vietnamSourceKKPhim = "kkphim"
	vietnamSourceNguonC = "nguonc"

	vietnamKKPhimBase   = "https://phimapi.com"
	vietnamKKPhimImgCDN = "https://phimimg.com"
	vietnamNguonCBase   = "https://phim.nguonc.com"

	vietnamCatalogTTL  = 5 * time.Minute
	vietnamDetailTTL   = 15 * time.Minute
	vietnamMaxImages   = 2000
	vietnamHTTPTimeout = 20 * time.Second
	vietnamMaxJSONBody = 8 << 20
	vietnamMaxImgBody  = 12 << 20
)

var (
	vietnamHTMLTagRe = regexp.MustCompile(`<[^>]+>`)
	vietnamSpaceRe   = regexp.MustCompile(`\s+`)
)

// VietnamItem is one movie or TV show card shown on the Vietnam page.
type VietnamItem struct {
	Slug           string  `json:"slug"`
	Source         string  `json:"source"`
	Name           string  `json:"name"`
	OriginName     string  `json:"origin_name"`
	Kind           string  `json:"kind"` // "movie" or "show"
	TMDBID         string  `json:"tmdb_id,omitempty"`
	Year           int     `json:"year,omitempty"`
	Quality        string  `json:"quality,omitempty"`
	Language       string  `json:"language,omitempty"`
	EpisodeCurrent string  `json:"episode_current,omitempty"`
	Duration       string  `json:"duration,omitempty"`
	Poster         string  `json:"poster,omitempty"`
	Backdrop       string  `json:"backdrop,omitempty"`
	Rating         float64 `json:"rating,omitempty"`
}

// VietnamCatalog is one page of browse or search results.
type VietnamCatalog struct {
	Source     string        `json:"source"`
	Category   string        `json:"category"`
	Query      string        `json:"query,omitempty"`
	Page       int           `json:"page"`
	TotalPages int           `json:"total_pages"`
	TotalItems int           `json:"total_items"`
	Items      []VietnamItem `json:"items"`
}

// VietnamEpisode is one playable episode or full movie entry.
type VietnamEpisode struct {
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	HasStream  bool   `json:"has_stream"`
	m3u8URL    string
	embedURL   string
}

// VietnamServer groups episodes by audio or subtitle track (Vietsub, Dubbed).
type VietnamServer struct {
	Name     string           `json:"name"`
	Episodes []VietnamEpisode `json:"episodes"`
}

// VietnamDetail is the full title view with playable servers and episodes.
type VietnamDetail struct {
	VietnamItem
	Description string          `json:"description,omitempty"`
	Status      string          `json:"status,omitempty"`
	Genres      []string        `json:"genres,omitempty"`
	Countries   []string        `json:"countries,omitempty"`
	Actors      []string        `json:"actors,omitempty"`
	Directors   []string        `json:"directors,omitempty"`
	Servers     []VietnamServer `json:"servers"`
}

// VietnamService fetches Vietnamese catalogs and relays same-origin HLS streams
// for Watch Now. Zero value is ready after lazy init.
type VietnamService struct {
	mu           sync.Mutex
	client       *http.Client
	kkphimBase   string
	nguoncBase   string
	vsmovBase    string
	catalogCache map[string]vnCachedCatalog
	detailCache  map[string]vnCachedDetail
	images       vnImageCache
	relay        vnRelay
}

type vnCachedCatalog struct {
	val VietnamCatalog
	at  time.Time
}

type vnCachedDetail struct {
	val VietnamDetail
	at  time.Time
}

type vnImageEntry struct {
	id  string
	url string
}

type vnImageCache struct {
	mu    sync.Mutex
	byID  map[string]*list.Element
	byURL map[string]string
	order list.List
}

func (s *VietnamService) httpClient() *http.Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client != nil {
		return s.client
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DialContext = outbound.PolicyDialer(outbound.PublicOnly).DialContext
	s.client = &http.Client{
		Transport: tr,
		Timeout:   vietnamHTTPTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return errors.New("redirect scheme refused")
			}
			return nil
		},
	}
	return s.client
}

// streamClient uses the same outbound dialer without an overall client timeout
// so long video downloads or relayed segments do not cut off mid-transfer.
func (s *VietnamService) streamClient() *http.Client {
	base := s.httpClient()
	cp := *base
	cp.Timeout = 0
	return &cp
}

func (s *VietnamService) kkBase() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.kkphimBase != "" {
		return strings.TrimRight(s.kkphimBase, "/")
	}
	return vietnamKKPhimBase
}

func (s *VietnamService) ncBase() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.nguoncBase != "" {
		return strings.TrimRight(s.nguoncBase, "/")
	}
	return vietnamNguonCBase
}

func (s *VietnamService) registerImage(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	c := &s.images
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byID == nil {
		c.byID = map[string]*list.Element{}
		c.byURL = map[string]string{}
	}
	if id, ok := c.byURL[raw]; ok {
		if el, ok2 := c.byID[id]; ok2 {
			c.order.MoveToFront(el)
		}
		return "/api/v1/vietnam/image/" + id
	}
	for c.order.Len() >= vietnamMaxImages {
		back := c.order.Back()
		if back == nil {
			break
		}
		ev := back.Value.(vnImageEntry)
		c.order.Remove(back)
		delete(c.byID, ev.id)
		delete(c.byURL, ev.url)
	}
	id := vnRandID(10)
	el := c.order.PushFront(vnImageEntry{id: id, url: raw})
	c.byID[id] = el
	c.byURL[raw] = id
	return "/api/v1/vietnam/image/" + id
}

func (s *VietnamService) lookupImage(id string) (string, bool) {
	c := &s.images
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byID == nil {
		return "", false
	}
	el, ok := c.byID[id]
	if !ok {
		return "", false
	}
	c.order.MoveToFront(el)
	return el.Value.(vnImageEntry).url, true
}

func vnRandID(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *VietnamService) getJSON(ctx context.Context, rawURL string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "HolyArrs/1.0")
	resp, err := s.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("source returned status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, vietnamMaxJSONBody))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

// Catalog fetches a page of Vietnamese titles or search matches.
func (s *VietnamService) Catalog(ctx context.Context, source, category, query string, year, page int) (VietnamCatalog, error) {
	source = normalizeVNSource(source)
	category = normalizeVNCategory(category)
	query = strings.TrimSpace(query)
	if year < 1900 || year > 2100 {
		year = 0
	}
	if page < 1 {
		page = 1
	}
	cacheKey := fmt.Sprintf("%s|%s|%s|%d|%d", source, category, strings.ToLower(query), year, page)
	s.mu.Lock()
	if s.catalogCache != nil {
		if hit, ok := s.catalogCache[cacheKey]; ok && time.Since(hit.at) < vietnamCatalogTTL {
			s.mu.Unlock()
			return hit.val, nil
		}
	}
	s.mu.Unlock()

	var (
		cat VietnamCatalog
		err error
	)
	switch source {
	case vietnamSourceNguonC:
		cat, err = s.fetchNguonCCatalog(ctx, category, query, year, page)
	case vietnamSourceVSMov:
		cat, err = s.fetchVSMovCatalog(ctx, category, query, year, page)
	case vietnamSourceKKPhim:
		cat, err = s.fetchKKPhimCatalog(ctx, category, query, year, page)
	default:
		cat, err = s.fetchKKPhimCatalog(ctx, category, query, year, page)
		if err != nil {
			cat, err = s.fetchNguonCCatalog(ctx, category, query, year, page)
		}
		if err != nil {
			cat, err = s.fetchVSMovCatalog(ctx, category, query, year, page)
		}
	}
	if err != nil {
		return VietnamCatalog{}, err
	}
	if cat.Items == nil {
		cat.Items = []VietnamItem{}
	}
	if query == "" && category != "latest" {
		vnSortNewestFirst(cat.Items)
	}
	s.mu.Lock()
	if s.catalogCache == nil {
		s.catalogCache = map[string]vnCachedCatalog{}
	}
	if len(s.catalogCache) > 128 {
		clear(s.catalogCache)
	}
	s.catalogCache[cacheKey] = vnCachedCatalog{val: cat, at: time.Now()}
	s.mu.Unlock()
	return cat, nil
}

// Detail fetches full metadata and playable servers for one title.
func (s *VietnamService) Detail(ctx context.Context, source, slug string) (VietnamDetail, error) {
	source = normalizeVNSource(source)
	slug = strings.TrimSpace(slug)
	if slug == "" || strings.ContainsAny(slug, "/\\?# ") {
		return VietnamDetail{}, errors.New("invalid title slug")
	}
	if source == vietnamSourceAuto {
		source = vietnamSourceKKPhim
	}
	cacheKey := source + "|" + slug
	s.mu.Lock()
	if s.detailCache != nil {
		if hit, ok := s.detailCache[cacheKey]; ok && time.Since(hit.at) < vietnamDetailTTL {
			s.mu.Unlock()
			return hit.val, nil
		}
	}
	s.mu.Unlock()

	var (
		det VietnamDetail
		err error
	)
	switch source {
	case vietnamSourceNguonC:
		det, err = s.fetchNguonCDetail(ctx, slug)
		if err == nil && !vnDetailHasStream(det) {
			// NguonC often provides embed links only; check KKPhim for matching HLS streams.
			if kk, kerr := s.fetchKKPhimDetail(ctx, slug); kerr == nil && vnDetailHasStream(kk) {
				det.Servers = kk.Servers
			}
		}
	case vietnamSourceVSMov:
		det, err = s.fetchVSMovDetail(ctx, slug)
	default:
		det, err = s.fetchKKPhimDetail(ctx, slug)
	}
	if err != nil {
		return VietnamDetail{}, err
	}
	if det.Servers == nil {
		det.Servers = []VietnamServer{}
	}
	s.mu.Lock()
	if s.detailCache == nil {
		s.detailCache = map[string]vnCachedDetail{}
	}
	if len(s.detailCache) > 128 {
		clear(s.detailCache)
	}
	s.detailCache[cacheKey] = vnCachedDetail{val: det, at: time.Now()}
	s.mu.Unlock()
	return det, nil
}

func vnDetailHasStream(d VietnamDetail) bool {
	for _, srv := range d.Servers {
		for _, ep := range srv.Episodes {
			if ep.HasStream && ep.m3u8URL != "" {
				return true
			}
		}
	}
	return false
}

func normalizeVNSource(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case vietnamSourceKKPhim:
		return vietnamSourceKKPhim
	case vietnamSourceNguonC:
		return vietnamSourceNguonC
	case vietnamSourceVSMov:
		return vietnamSourceVSMov
	default:
		return vietnamSourceAuto
	}
}

func normalizeVNCategory(c string) string {
	switch strings.ToLower(strings.TrimSpace(c)) {
	case "theater", "cinema":
		return "theater"
	case "movies", "shows", "latest", "all":
		return strings.ToLower(strings.TrimSpace(c))
	default:
		return "theater"
	}
}

func vnSortNewestFirst(items []VietnamItem) {
	for i := 1; i < len(items); i++ {
		cur := items[i]
		j := i - 1
		for j >= 0 && items[j].Year < cur.Year {
			items[j+1] = items[j]
			j--
		}
		items[j+1] = cur
	}
}

func vnCleanText(s string) string {
	s = html.UnescapeString(vietnamHTMLTagRe.ReplaceAllString(s, " "))
	return strings.TrimSpace(vietnamSpaceRe.ReplaceAllString(s, " "))
}

func vnResolveImg(cdn, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	if cdn == "" {
		cdn = vietnamKKPhimImgCDN
	}
	return strings.TrimRight(cdn, "/") + "/" + strings.TrimLeft(raw, "/")
}

func vnFlexYear(raw json.RawMessage) int {
	s := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	n, _ := strconv.Atoi(s)
	return n
}

func vnFlexID(raw json.RawMessage) string {
	s := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if s == "" || s == "null" || s == "0" {
		return ""
	}
	if _, err := strconv.Atoi(s); err != nil {
		return ""
	}
	return s
}

func (s *VietnamService) fetchKKPhimCatalog(ctx context.Context, category, query string, year, page int) (VietnamCatalog, error) {
	base := s.kkBase()
	yearParam := ""
	if year > 0 {
		yearParam = fmt.Sprintf("&year=%d", year)
	}
	if query != "" {
		u := fmt.Sprintf("%s/v1/api/tim-kiem?keyword=%s&page=%d&limit=24%s", base, url.QueryEscape(query), page, yearParam)
		return s.parseKKV1Catalog(ctx, u, category, query, page)
	}
	switch category {
	case "theater":
		u := fmt.Sprintf("%s/v1/api/danh-sach/phim-chieu-rap?country=viet-nam&sort_field=year&sort_type=desc&page=%d&limit=24%s", base, page, yearParam)
		return s.parseKKV1Catalog(ctx, u, "theater", "", page)
	case "movies":
		u := fmt.Sprintf("%s/v1/api/danh-sach/phim-le?country=viet-nam&sort_field=year&sort_type=desc&page=%d&limit=24%s", base, page, yearParam)
		return s.parseKKV1Catalog(ctx, u, "movies", "", page)
	case "shows":
		u := fmt.Sprintf("%s/v1/api/danh-sach/phim-bo?country=viet-nam&sort_field=year&sort_type=desc&page=%d&limit=24%s", base, page, yearParam)
		return s.parseKKV1Catalog(ctx, u, "shows", "", page)
	case "latest":
		u := fmt.Sprintf("%s/danh-sach/phim-moi-cap-nhat?page=%d", base, page)
		return s.parseKKLatestCatalog(ctx, u, page)
	default:
		u := fmt.Sprintf("%s/v1/api/quoc-gia/viet-nam?sort_field=year&sort_type=desc&page=%d&limit=24%s", base, page, yearParam)
		return s.parseKKV1Catalog(ctx, u, "all", "", page)
	}
}

type kkV1Item struct {
	Slug           string          `json:"slug"`
	Name           string          `json:"name"`
	OriginName     string          `json:"origin_name"`
	Type           string          `json:"type"`
	PosterURL      string          `json:"poster_url"`
	ThumbURL       string          `json:"thumb_url"`
	Year           json.RawMessage `json:"year"`
	Quality        string          `json:"quality"`
	Lang           string          `json:"lang"`
	EpisodeCurrent string          `json:"episode_current"`
	Time           string          `json:"time"`
	TMDB           struct {
		ID          json.RawMessage `json:"id"`
		VoteAverage float64         `json:"vote_average"`
	} `json:"tmdb"`
}

func (s *VietnamService) parseKKV1Catalog(ctx context.Context, rawURL, category, query string, page int) (VietnamCatalog, error) {
	var res struct {
		Data struct {
			CDN    string     `json:"APP_DOMAIN_CDN_IMAGE"`
			Items  []kkV1Item `json:"items"`
			Params struct {
				Pagination struct {
					TotalItems        int `json:"totalItems"`
					TotalItemsPerPage int `json:"totalItemsPerPage"`
					CurrentPage       int `json:"currentPage"`
					TotalPages        int `json:"totalPages"`
				} `json:"pagination"`
			} `json:"params"`
		} `json:"data"`
	}
	if err := s.getJSON(ctx, rawURL, &res); err != nil {
		return VietnamCatalog{}, err
	}
	cdn := res.Data.CDN
	if cdn == "" {
		cdn = vietnamKKPhimImgCDN
	}
	items := make([]VietnamItem, 0, len(res.Data.Items))
	for _, it := range res.Data.Items {
		if it.Slug == "" {
			continue
		}
		poster := vnResolveImg(cdn, it.PosterURL)
		backdrop := vnResolveImg(cdn, it.ThumbURL)
		if poster == "" {
			poster = backdrop
		}
		items = append(items, VietnamItem{
			Slug:           it.Slug,
			Source:         vietnamSourceKKPhim,
			Name:           strings.TrimSpace(it.Name),
			OriginName:     strings.TrimSpace(it.OriginName),
			Kind:           kkKind(it.Type, it.EpisodeCurrent),
			TMDBID:         vnFlexID(it.TMDB.ID),
			Year:           vnFlexYear(it.Year),
			Quality:        strings.TrimSpace(it.Quality),
			Language:       strings.TrimSpace(it.Lang),
			EpisodeCurrent: strings.TrimSpace(it.EpisodeCurrent),
			Duration:       strings.TrimSpace(it.Time),
			Poster:         s.registerImage(poster),
			Backdrop:       s.registerImage(backdrop),
			Rating:         it.TMDB.VoteAverage,
		})
	}
	pg := res.Data.Params.Pagination
	totalPages := pg.TotalPages
	if totalPages == 0 && pg.TotalItems > 0 && pg.TotalItemsPerPage > 0 {
		totalPages = (pg.TotalItems + pg.TotalItemsPerPage - 1) / pg.TotalItemsPerPage
	}
	if totalPages < 1 {
		totalPages = 1
	}
	cur := pg.CurrentPage
	if cur < 1 {
		cur = page
	}
	return VietnamCatalog{
		Source:     vietnamSourceKKPhim,
		Category:   category,
		Query:      query,
		Page:       cur,
		TotalPages: totalPages,
		TotalItems: pg.TotalItems,
		Items:      items,
	}, nil
}

func (s *VietnamService) parseKKLatestCatalog(ctx context.Context, rawURL string, page int) (VietnamCatalog, error) {
	var res struct {
		Items      []kkV1Item `json:"items"`
		Pagination struct {
			TotalItems  int `json:"totalItems"`
			CurrentPage int `json:"currentPage"`
			TotalPages  int `json:"totalPages"`
		} `json:"pagination"`
	}
	if err := s.getJSON(ctx, rawURL, &res); err != nil {
		return VietnamCatalog{}, err
	}
	items := make([]VietnamItem, 0, len(res.Items))
	for _, it := range res.Items {
		if it.Slug == "" {
			continue
		}
		poster := vnResolveImg(vietnamKKPhimImgCDN, it.PosterURL)
		backdrop := vnResolveImg(vietnamKKPhimImgCDN, it.ThumbURL)
		if poster == "" {
			poster = backdrop
		}
		items = append(items, VietnamItem{
			Slug:           it.Slug,
			Source:         vietnamSourceKKPhim,
			Name:           strings.TrimSpace(it.Name),
			OriginName:     strings.TrimSpace(it.OriginName),
			Kind:           kkKind(it.Type, it.EpisodeCurrent),
			TMDBID:         vnFlexID(it.TMDB.ID),
			Year:           vnFlexYear(it.Year),
			Quality:        strings.TrimSpace(it.Quality),
			Language:       strings.TrimSpace(it.Lang),
			EpisodeCurrent: strings.TrimSpace(it.EpisodeCurrent),
			Duration:       strings.TrimSpace(it.Time),
			Poster:         s.registerImage(poster),
			Backdrop:       s.registerImage(backdrop),
			Rating:         it.TMDB.VoteAverage,
		})
	}
	totalPages := res.Pagination.TotalPages
	if totalPages < 1 {
		totalPages = 1
	}
	cur := res.Pagination.CurrentPage
	if cur < 1 {
		cur = page
	}
	return VietnamCatalog{
		Source:     vietnamSourceKKPhim,
		Category:   "latest",
		Page:       cur,
		TotalPages: totalPages,
		TotalItems: res.Pagination.TotalItems,
		Items:      items,
	}, nil
}

func (s *VietnamService) fetchKKPhimDetail(ctx context.Context, slug string) (VietnamDetail, error) {
	u := fmt.Sprintf("%s/phim/%s", s.kkBase(), url.PathEscape(slug))
	var res struct {
		Status bool `json:"status"`
		Movie  struct {
			Slug           string          `json:"slug"`
			Name           string          `json:"name"`
			OriginName     string          `json:"origin_name"`
			Content        string          `json:"content"`
			Type           string          `json:"type"`
			Status         string          `json:"status"`
			PosterURL      string          `json:"poster_url"`
			ThumbURL       string          `json:"thumb_url"`
			Time           string          `json:"time"`
			EpisodeCurrent string          `json:"episode_current"`
			Quality        string          `json:"quality"`
			Lang           string          `json:"lang"`
			Year           json.RawMessage `json:"year"`
			Actor          []string        `json:"actor"`
			Director       []string        `json:"director"`
			Category       []struct {
				Name string `json:"name"`
			} `json:"category"`
			Country []struct {
				Name string `json:"name"`
			} `json:"country"`
			TMDB struct {
				ID          json.RawMessage `json:"id"`
				VoteAverage float64         `json:"vote_average"`
			} `json:"tmdb"`
		} `json:"movie"`
		Episodes []struct {
			ServerName string `json:"server_name"`
			ServerData []struct {
				Name      string `json:"name"`
				Slug      string `json:"slug"`
				LinkEmbed string `json:"link_embed"`
				LinkM3U8  string `json:"link_m3u8"`
			} `json:"server_data"`
		} `json:"episodes"`
	}
	if err := s.getJSON(ctx, u, &res); err != nil {
		return VietnamDetail{}, err
	}
	m := res.Movie
	if m.Slug == "" {
		return VietnamDetail{}, errors.New("title not found")
	}
	poster := vnResolveImg(vietnamKKPhimImgCDN, m.PosterURL)
	backdrop := vnResolveImg(vietnamKKPhimImgCDN, m.ThumbURL)
	if poster == "" {
		poster = backdrop
	}
	genres := make([]string, 0, len(m.Category))
	for _, g := range m.Category {
		if t := strings.TrimSpace(g.Name); t != "" {
			genres = append(genres, t)
		}
	}
	countries := make([]string, 0, len(m.Country))
	for _, c := range m.Country {
		if t := strings.TrimSpace(c.Name); t != "" {
			countries = append(countries, t)
		}
	}
	servers := make([]VietnamServer, 0, len(res.Episodes))
	for _, srv := range res.Episodes {
		eps := make([]VietnamEpisode, 0, len(srv.ServerData))
		for _, ep := range srv.ServerData {
			m3u8 := strings.TrimSpace(ep.LinkM3U8)
			embed := strings.TrimSpace(ep.LinkEmbed)
			if m3u8 == "" && embed == "" {
				continue
			}
			eps = append(eps, VietnamEpisode{
				Name:      strings.TrimSpace(ep.Name),
				Slug:      strings.TrimSpace(ep.Slug),
				HasStream: m3u8 != "",
				m3u8URL:   m3u8,
				embedURL:  embed,
			})
		}
		if len(eps) > 0 {
			servers = append(servers, VietnamServer{Name: strings.TrimSpace(srv.ServerName), Episodes: eps})
		}
	}
	return VietnamDetail{
		VietnamItem: VietnamItem{
			Slug:           m.Slug,
			Source:         vietnamSourceKKPhim,
			Name:           strings.TrimSpace(m.Name),
			OriginName:     strings.TrimSpace(m.OriginName),
			Kind:           kkKind(m.Type, m.EpisodeCurrent),
			TMDBID:         vnFlexID(m.TMDB.ID),
			Year:           vnFlexYear(m.Year),
			Quality:        strings.TrimSpace(m.Quality),
			Language:       strings.TrimSpace(m.Lang),
			EpisodeCurrent: strings.TrimSpace(m.EpisodeCurrent),
			Duration:       strings.TrimSpace(m.Time),
			Poster:         s.registerImage(poster),
			Backdrop:       s.registerImage(backdrop),
			Rating:         m.TMDB.VoteAverage,
		},
		Description: vnCleanText(m.Content),
		Status:      strings.TrimSpace(m.Status),
		Genres:      genres,
		Countries:   countries,
		Actors:      vnCleanList(m.Actor),
		Directors:   vnCleanList(m.Director),
		Servers:     servers,
	}, nil
}

func kkKind(typ, epCurrent string) string {
	t := strings.ToLower(strings.TrimSpace(typ))
	if t == "single" || t == "movie" {
		return "movie"
	}
	if t == "series" || t == "hoathinh" || t == "tvshows" {
		return "show"
	}
	if strings.EqualFold(strings.TrimSpace(epCurrent), "full") {
		return "movie"
	}
	return "show"
}

func vnCleanList(in []string) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v != "" && !strings.EqualFold(v, "đang cập nhật") {
			out = append(out, v)
		}
	}
	return out
}

func vnSplitComma(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return vnCleanList(strings.Split(s, ","))
}
