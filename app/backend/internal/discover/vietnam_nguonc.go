package discover

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

func (s *VietnamService) fetchNguonCCatalog(ctx context.Context, category, query string, year, page int) (VietnamCatalog, error) {
	base := s.ncBase()
	var u string
	switch {
	case query != "":
		u = fmt.Sprintf("%s/api/films/search?keyword=%s&page=%d", base, url.QueryEscape(query), page)
	case category == "latest":
		u = fmt.Sprintf("%s/api/films/phim-moi-cap-nhat?page=%d", base, page)
	default:
		u = fmt.Sprintf("%s/api/films/quoc-gia/viet-nam?page=%d", base, page)
	}
	var res struct {
		Paginate struct {
			CurrentPage int `json:"current_page"`
			TotalPage   int `json:"total_page"`
			TotalItems  int `json:"total_items"`
		} `json:"paginate"`
		Items []struct {
			Slug           string          `json:"slug"`
			Name           string          `json:"name"`
			OriginalName   string          `json:"original_name"`
			Year           json.RawMessage `json:"year"`
			TotalEpisodes  int             `json:"total_episodes"`
			CurrentEpisode string          `json:"current_episode"`
			Time           string          `json:"time"`
			Quality        string          `json:"quality"`
			Language       string          `json:"language"`
			PosterURL      string          `json:"poster_url"`
			ThumbURL       string          `json:"thumb_url"`
			TMDB           struct {
				ID json.RawMessage `json:"id"`
			} `json:"tmdb"`
		} `json:"items"`
	}
	if err := s.getJSON(ctx, u, &res); err != nil {
		return VietnamCatalog{}, err
	}
	items := make([]VietnamItem, 0, len(res.Items))
	for _, it := range res.Items {
		if it.Slug == "" {
			continue
		}
		kind := "movie"
		if it.TotalEpisodes > 1 {
			kind = "show"
		}
		if (category == "movies" || category == "theater") && kind != "movie" {
			continue
		}
		if category == "shows" && kind != "show" {
			continue
		}
		y := vnFlexYear(it.Year)
		if year > 0 && y != year {
			continue
		}
		poster := strings.TrimSpace(it.ThumbURL)
		backdrop := strings.TrimSpace(it.PosterURL)
		if poster == "" {
			poster = backdrop
		}
		items = append(items, VietnamItem{
			Slug:           it.Slug,
			Source:         vietnamSourceNguonC,
			Name:           strings.TrimSpace(it.Name),
			OriginName:     strings.TrimSpace(it.OriginalName),
			Kind:           kind,
			TMDBID:         vnFlexID(it.TMDB.ID),
			Year:           y,
			Quality:        strings.TrimSpace(it.Quality),
			Language:       strings.TrimSpace(it.Language),
			EpisodeCurrent: strings.TrimSpace(it.CurrentEpisode),
			Duration:       strings.TrimSpace(it.Time),
			Poster:         s.registerImage(poster),
			Backdrop:       s.registerImage(backdrop),
		})
	}
	totalPages := res.Paginate.TotalPage
	if totalPages < 1 {
		totalPages = 1
	}
	cur := res.Paginate.CurrentPage
	if cur < 1 {
		cur = page
	}
	return VietnamCatalog{
		Source:     vietnamSourceNguonC,
		Category:   category,
		Query:      query,
		Page:       cur,
		TotalPages: totalPages,
		TotalItems: res.Paginate.TotalItems,
		Items:      items,
	}, nil
}

func (s *VietnamService) fetchNguonCDetail(ctx context.Context, slug string) (VietnamDetail, error) {
	u := fmt.Sprintf("%s/api/film/%s", s.ncBase(), url.PathEscape(slug))
	var res struct {
		Movie struct {
			Slug           string          `json:"slug"`
			Name           string          `json:"name"`
			OriginalName   string          `json:"original_name"`
			Year           json.RawMessage `json:"year"`
			Description    string          `json:"description"`
			TotalEpisodes  int             `json:"total_episodes"`
			CurrentEpisode string          `json:"current_episode"`
			Time           string          `json:"time"`
			Quality        string          `json:"quality"`
			Language       string          `json:"language"`
			Director       string          `json:"director"`
			Casts          string          `json:"casts"`
			PosterURL      string          `json:"poster_url"`
			ThumbURL       string          `json:"thumb_url"`
			TMDB           struct {
				ID json.RawMessage `json:"id"`
			} `json:"tmdb"`
			Category       map[string]struct {
				Group struct {
					Name string `json:"name"`
				} `json:"group"`
				List []struct {
					Name string `json:"name"`
				} `json:"list"`
			} `json:"category"`
			Episodes []struct {
				ServerName string `json:"server_name"`
				Items      []struct {
					Name  string `json:"name"`
					Slug  string `json:"slug"`
					Embed string `json:"embed"`
					M3U8  string `json:"m3u8"`
				} `json:"items"`
			} `json:"episodes"`
		} `json:"movie"`
	}
	if err := s.getJSON(ctx, u, &res); err != nil {
		return VietnamDetail{}, err
	}
	m := res.Movie
	if m.Slug == "" {
		return VietnamDetail{}, errors.New("title not found")
	}
	kind := "movie"
	if m.TotalEpisodes > 1 {
		kind = "show"
	}
	poster := strings.TrimSpace(m.ThumbURL)
	backdrop := strings.TrimSpace(m.PosterURL)
	if poster == "" {
		poster = backdrop
	}
	var genres, countries []string
	for _, grp := range m.Category {
		gn := strings.ToLower(strings.TrimSpace(grp.Group.Name))
		for _, item := range grp.List {
			name := strings.TrimSpace(item.Name)
			if name == "" {
				continue
			}
			switch {
			case strings.Contains(gn, "thể loại"):
				genres = append(genres, name)
			case strings.Contains(gn, "quốc gia"):
				countries = append(countries, name)
			}
		}
	}
	servers := make([]VietnamServer, 0, len(m.Episodes))
	for _, srv := range m.Episodes {
		eps := make([]VietnamEpisode, 0, len(srv.Items))
		for _, ep := range srv.Items {
			m3u8 := strings.TrimSpace(ep.M3U8)
			embed := strings.TrimSpace(ep.Embed)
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
			Source:         vietnamSourceNguonC,
			Name:           strings.TrimSpace(m.Name),
			OriginName:     strings.TrimSpace(m.OriginalName),
			Kind:           kind,
			TMDBID:         vnFlexID(m.TMDB.ID),
			Year:           vnFlexYear(m.Year),
			Quality:        strings.TrimSpace(m.Quality),
			Language:       strings.TrimSpace(m.Language),
			EpisodeCurrent: strings.TrimSpace(m.CurrentEpisode),
			Duration:       strings.TrimSpace(m.Time),
			Poster:         s.registerImage(poster),
			Backdrop:       s.registerImage(backdrop),
		},
		Description: vnCleanText(m.Description),
		Genres:      genres,
		Countries:   countries,
		Actors:      vnSplitComma(m.Casts),
		Directors:   vnSplitComma(m.Director),
		Servers:     servers,
	}, nil
}
