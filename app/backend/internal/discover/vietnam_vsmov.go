package discover

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const (
	vietnamSourceVSMov = "vsmov"
	vietnamVSMovBase   = "https://vsmov.com"
	vietnamVSMovRef    = "https://vsmov.com/"
)

var (
	vnVSMovBaseRe = regexp.MustCompile(`baseUrl\s*=\s*"([^"]+)"`)
	vnVSMovHashRe = regexp.MustCompile(`videoHash\s*=\s*"([^"]+)"`)
	vnM3U8URLRe   = regexp.MustCompile(`https?://[^"'\s<>]+\.m3u8[^"'\s<>]*`)
)

func (s *VietnamService) vsBase() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vsmovBase != "" {
		return strings.TrimRight(s.vsmovBase, "/")
	}
	return vietnamVSMovBase
}

func (s *VietnamService) fetchVSMovCatalog(ctx context.Context, category, query string, year, page int) (VietnamCatalog, error) {
	base := s.vsBase()
	var u string
	switch {
	case query != "":
		u = fmt.Sprintf("%s/api/tim-kiem?keyword=%s&page=%d", base, url.QueryEscape(query), page)
	case category == "shows":
		u = fmt.Sprintf("%s/api/danh-sach/phim-bo?page=%d&limit=24", base, page)
	case category == "movies" || category == "theater":
		u = fmt.Sprintf("%s/api/danh-sach/phim-le?page=%d&limit=24", base, page)
	case category == "latest":
		u = fmt.Sprintf("%s/api/danh-sach/phim-moi-cap-nhat?page=%d", base, page)
	default:
		u = fmt.Sprintf("%s/api/quoc-gia/viet-nam?page=%d", base, page)
	}
	var res struct {
		Items []struct {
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
				Type        string          `json:"type"`
				VoteAverage json.RawMessage `json:"vote_average"`
			} `json:"tmdb"`
		} `json:"items"`
		Pagination struct {
			TotalItems  int `json:"totalItems"`
			CurrentPage int `json:"currentPage"`
			TotalPages  int `json:"totalPages"`
		} `json:"pagination"`
	}
	if err := s.getJSON(ctx, u, &res); err != nil {
		return VietnamCatalog{}, err
	}
	items := make([]VietnamItem, 0, len(res.Items))
	for _, it := range res.Items {
		if it.Slug == "" {
			continue
		}
		y := vnFlexYear(it.Year)
		if year > 0 && y != year {
			continue
		}
		kind := kkKind(it.Type, it.EpisodeCurrent)
		if it.Type == "" && strings.EqualFold(it.TMDB.Type, "movie") {
			kind = "movie"
		} else if it.Type == "" && strings.EqualFold(it.TMDB.Type, "tv") {
			kind = "show"
		}
		poster := strings.TrimSpace(it.PosterURL)
		backdrop := strings.TrimSpace(it.ThumbURL)
		if poster == "" {
			poster = backdrop
		}
		items = append(items, VietnamItem{
			Slug:           it.Slug,
			Source:         vietnamSourceVSMov,
			Name:           strings.TrimSpace(it.Name),
			OriginName:     strings.TrimSpace(it.OriginName),
			Kind:           kind,
			TMDBID:         vnFlexID(it.TMDB.ID),
			Year:           y,
			Quality:        strings.TrimSpace(it.Quality),
			Language:       strings.TrimSpace(it.Lang),
			EpisodeCurrent: strings.TrimSpace(it.EpisodeCurrent),
			Duration:       strings.TrimSpace(it.Time),
			Poster:         s.registerImage(poster),
			Backdrop:       s.registerImage(backdrop),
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
		Source:     vietnamSourceVSMov,
		Category:   category,
		Query:      query,
		Page:       cur,
		TotalPages: totalPages,
		TotalItems: res.Pagination.TotalItems,
		Items:      items,
	}, nil
}

func (s *VietnamService) fetchVSMovDetail(ctx context.Context, slug string) (VietnamDetail, error) {
	u := fmt.Sprintf("%s/api/phim/%s", s.vsBase(), url.PathEscape(slug))
	var res struct {
		Movie struct {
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
				ID json.RawMessage `json:"id"`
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
	poster := strings.TrimSpace(m.PosterURL)
	backdrop := strings.TrimSpace(m.ThumbURL)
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
				HasStream: m3u8 != "" || embed != "",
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
			Source:         vietnamSourceVSMov,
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

// resolveEmbedM3U8 extracts the direct master.m3u8 URL from a VSMOV embed page.
func (s *VietnamService) resolveEmbedM3U8(ctx context.Context, embedURL string) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, embedURL, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Referer", vietnamVSMovRef)
	resp, err := s.httpClient().Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("embed returned status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", "", err
	}
	text := string(body)
	if bm, vh := vnVSMovBaseRe.FindStringSubmatch(text), vnVSMovHashRe.FindStringSubmatch(text); len(bm) == 2 && len(vh) == 2 {
		return strings.TrimRight(bm[1], "/") + "/stream/" + vh[1] + "/master.m3u8", embedURL, nil
	}
	if m := vnM3U8URLRe.FindString(text); m != "" {
		return m, embedURL, nil
	}
	return "", "", errors.New("could not find HLS stream inside embed page")
}
