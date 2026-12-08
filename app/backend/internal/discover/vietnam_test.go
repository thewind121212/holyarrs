package discover

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

func TestVietnamCatalogAndWatchRelay(t *testing.T) {
	var srvURL string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/api/quoc-gia/viet-nam", "/v1/api/danh-sach/phim-chieu-rap", "/v1/api/danh-sach/phim-le":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"APP_DOMAIN_CDN_IMAGE": srvURL,
					"items": []map[string]any{{
						"slug":            "tho-oi",
						"name":            "Thỏ Ơi!!",
						"origin_name":     "Bunny!!",
						"type":            "single",
						"poster_url":      "img/tho.jpg",
						"thumb_url":       "img/tho-bg.jpg",
						"year":            2026,
						"quality":         "FHD",
						"lang":            "Vietsub",
						"episode_current": "Full",
						"time":            "120 phút",
						"tmdb":            map[string]any{"id": "1628819", "vote_average": 7.5},
					}},
					"params": map[string]any{
						"pagination": map[string]any{
							"totalItems":        1,
							"totalItemsPerPage": 24,
							"currentPage":       1,
							"totalPages":        1,
						},
					},
				},
			})
		case "/phim/tho-oi":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"movie": map[string]any{
					"slug":            "tho-oi",
					"name":            "Thỏ Ơi!!",
					"origin_name":     "Bunny!!",
					"content":         "<p>A Vietnamese theater release.</p>",
					"type":            "single",
					"poster_url":      srvURL + "/img/tho.jpg",
					"thumb_url":       srvURL + "/img/tho-bg.jpg",
					"year":            2026,
					"quality":         "FHD",
					"lang":            "Vietsub",
					"episode_current": "Full",
					"time":            "120 phút",
					"tmdb":            map[string]any{"id": "1628819", "vote_average": 7.5},
				},
				"episodes": []map[string]any{{
					"server_name": "Vietsub",
					"server_data": []map[string]any{{
						"name":      "Full",
						"slug":      "full",
						"link_m3u8": srvURL + "/hls/master.m3u8",
					}},
				}},
			})
		case "/img/tho.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("fakejpg"))
		case "/hls/master.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			_, _ = w.Write([]byte("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=2000000,RESOLUTION=1920x1080\n1080/index.m3u8\n"))
		case "/hls/1080/index.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			_, _ = w.Write([]byte("#EXTM3U\n#EXT-X-VERSION:3\n#EXTINF:4.0,\nseg1.ts\n#EXT-X-ENDLIST\n"))
		case "/hls/1080/seg1.ts":
			_, _ = w.Write([]byte("SEG1"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer fake.Close()
	srvURL = fake.URL

	vn := &VietnamService{client: fake.Client(), kkphimBase: fake.URL, nguoncBase: fake.URL}
	h := &Handlers{Deps: Deps{
		UserID:  func(*http.Request) int64 { return 7 },
		Vietnam: vn,
	}}
	mux := http.NewServeMux()
	h.vietnamRoutes(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/vietnam/catalog?source=kkphim&category=theater&page=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("catalog status %d: %s", rec.Code, rec.Body.String())
	}
	var cat VietnamCatalog
	if err := json.Unmarshal(rec.Body.Bytes(), &cat); err != nil {
		t.Fatal(err)
	}
	if len(cat.Items) != 1 || cat.Items[0].TMDBID != "1628819" || !strings.HasPrefix(cat.Items[0].Poster, "/api/v1/vietnam/image/") {
		t.Fatalf("unexpected catalog: %+v", cat)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, cat.Items[0].Poster, nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "fakejpg" {
		t.Fatalf("image proxy status=%d body=%q", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/vietnam/title/kkphim/tho-oi", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("detail status %d: %s", rec.Code, rec.Body.String())
	}
	var det VietnamDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &det); err != nil {
		t.Fatal(err)
	}
	if det.TMDBID != "1628819" || det.Description != "A Vietnamese theater release." {
		t.Fatalf("unexpected detail: %+v", det)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/vietnam/stream", bytes.NewBufferString(`{"source":"kkphim","slug":"tho-oi","server":0,"episode":0}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("stream start status %d: %s", rec.Code, rec.Body.String())
	}
	var st struct {
		ID          string `json:"id"`
		ManifestURL string `json:"manifest_url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, st.ManifestURL, nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "/api/v1/vietnam/stream/"+st.ID+"/seg/1") {
		t.Fatalf("manifest status=%d body=%q", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/vietnam/stream/"+st.ID+"/seg/1", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "/api/v1/vietnam/stream/"+st.ID+"/seg/2") {
		t.Fatalf("sub-playlist status=%d body=%q", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/vietnam/stream/"+st.ID+"/seg/2", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "SEG1" {
		t.Fatalf("seg1 status=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestVietnamVSMovEmbedResolve(t *testing.T) {
	var srvURL string
	var gotManifestRef, gotSegRef string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/quoc-gia/viet-nam":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{{
					"slug":            "lat-mat-8",
					"name":            "Lật Mặt 8",
					"origin_name":     "Face Off 8",
					"type":            "single",
					"poster_url":      srvURL + "/img/lm8.jpg",
					"year":            2026,
					"quality":         "4K",
					"lang":            "Vietsub",
					"episode_current": "Full",
					"tmdb":            map[string]any{"id": 998877, "type": "movie"},
				}},
				"pagination": map[string]any{
					"totalItems":  1,
					"currentPage": 1,
					"totalPages":  1,
				},
			})
		case "/api/phim/lat-mat-8":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"movie": map[string]any{
					"slug":            "lat-mat-8",
					"name":            "Lật Mặt 8",
					"origin_name":     "Face Off 8",
					"content":         "<p>VSMOV release</p>",
					"type":            "single",
					"poster_url":      srvURL + "/img/lm8.jpg",
					"year":            2026,
					"quality":         "4K",
					"lang":            "Vietsub",
					"episode_current": "Full",
					"tmdb":            map[string]any{"id": 998877},
				},
				"episodes": []map[string]any{{
					"server_name": "Thuyết Minh",
					"server_data": []map[string]any{{
						"name":       "Full",
						"slug":       "full",
						"link_embed": srvURL + "/video/abc123",
					}},
				}},
			})
		case "/video/abc123":
			_, _ = w.Write([]byte(`<script>const baseUrl = "` + srvURL + `"; const videoHash = "abc123";</script>`))
		case "/stream/abc123/master.m3u8":
			gotManifestRef = r.Header.Get("Referer")
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			_, _ = w.Write([]byte("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=18000000,RESOLUTION=3840x2160\n2160/index.m3u8\n"))
		case "/stream/abc123/2160/index.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			_, _ = w.Write([]byte("#EXTM3U\n#EXTINF:4.0,\nseg4k.ts\n#EXT-X-ENDLIST\n"))
		case "/stream/abc123/2160/seg4k.ts":
			gotSegRef = r.Header.Get("Referer")
			_, _ = w.Write([]byte("4KDATA"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer fake.Close()
	srvURL = fake.URL

	vn := &VietnamService{client: fake.Client(), kkphimBase: fake.URL, nguoncBase: fake.URL, vsmovBase: fake.URL}
	h := &Handlers{Deps: Deps{
		UserID:  func(*http.Request) int64 { return 9 },
		Vietnam: vn,
	}}
	mux := http.NewServeMux()
	h.vietnamRoutes(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/vietnam/catalog?source=vsmov&category=movies&page=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("vsmov catalog status %d: %s", rec.Code, rec.Body.String())
	}
	var cat VietnamCatalog
	if err := json.Unmarshal(rec.Body.Bytes(), &cat); err != nil {
		t.Fatal(err)
	}
	if len(cat.Items) != 1 || cat.Items[0].Source != "vsmov" || cat.Items[0].TMDBID != "998877" {
		t.Fatalf("unexpected vsmov catalog: %+v", cat)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/vietnam/stream", bytes.NewBufferString(`{"source":"vsmov","slug":"lat-mat-8","server":0,"episode":0}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("vsmov stream start status %d: %s", rec.Code, rec.Body.String())
	}
	var st struct {
		ID          string `json:"id"`
		ManifestURL string `json:"manifest_url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, st.ManifestURL, nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "RESOLUTION=3840x2160") {
		t.Fatalf("vsmov manifest status=%d body=%q", rec.Code, rec.Body.String())
	}
	if gotManifestRef != srvURL+"/video/abc123" {
		t.Fatalf("expected embed Referer on manifest, got %q", gotManifestRef)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/vietnam/stream/"+st.ID+"/seg/1", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "/api/v1/vietnam/stream/"+st.ID+"/seg/2") {
		t.Fatalf("vsmov sub-playlist status=%d body=%q", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/vietnam/stream/"+st.ID+"/seg/2", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "4KDATA" {
		t.Fatalf("vsmov seg4k status=%d body=%q", rec.Code, rec.Body.String())
	}
	if gotSegRef != srvURL+"/video/abc123" {
		t.Fatalf("expected embed Referer on segment, got %q", gotSegRef)
	}
}

func TestVietnamWatchProgressPersistence(t *testing.T) {
	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	uid := int64(7)
	vn := &VietnamService{}
	proxied := vn.registerImage("https://phimimg.com/upload/tho-oi.jpg")

	h := &Handlers{Deps: Deps{
		Store:   st,
		UserID:  func(*http.Request) int64 { return uid },
		Vietnam: vn,
	}}
	mux := http.NewServeMux()
	h.vietnamRoutes(mux)

	put := func(body string) {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/vietnam/history", bytes.NewBufferString(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("PUT history status %d: %s", rec.Code, rec.Body.String())
		}
	}

	put(`{"source":"kkphim","slug":"tho-oi","name":"Thỏ Ơi!!","kind":"show","tmdb_id":"1628819","year":2026,"poster":"` + proxied + `","server_idx":0,"episode_idx":0,"episode_name":"Tập 1","time":120.5,"duration":2400,"updated_at":1000}`)
	put(`{"source":"kkphim","slug":"tho-oi","name":"Thỏ Ơi!!","kind":"show","tmdb_id":"1628819","year":2026,"poster":"` + proxied + `","server_idx":0,"episode_idx":1,"episode_name":"Tập 2","time":345,"duration":2400,"updated_at":2000}`)
	put(`{"source":"vsmov","slug":"mai","name":"Mai","kind":"movie","year":2024,"poster":"https://phimimg.com/mai.jpg","server_idx":0,"episode_idx":0,"episode_name":"Full","time":600,"duration":7800,"updated_at":1500}`)

	// Simulate server restart with a fresh VietnamService so image IDs must re-register from DB.
	h.Vietnam = &VietnamService{}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/vietnam/history", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET history status %d: %s", rec.Code, rec.Body.String())
	}
	var listResp struct {
		Items []VietnamHistoryRow `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Items) != 2 {
		t.Fatalf("expected 2 titles in history, got %d: %+v", len(listResp.Items), listResp.Items)
	}
	if listResp.Items[0].Slug != "tho-oi" || listResp.Items[0].EpisodeIdx != 1 || listResp.Items[0].Time != 345 {
		t.Fatalf("expected latest episode of tho-oi first, got %+v", listResp.Items[0])
	}
	if !strings.HasPrefix(listResp.Items[0].Poster, "/api/v1/vietnam/image/") {
		t.Fatalf("expected re-proxied poster after restart, got %q", listResp.Items[0].Poster)
	}

	// Title-scoped query returns all episodes for that title.
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/vietnam/history?source=kkphim&slug=tho-oi", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET title history status %d: %s", rec.Code, rec.Body.String())
	}
	listResp.Items = nil
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Items) != 2 {
		t.Fatalf("expected 2 episodes for tho-oi, got %+v", listResp.Items)
	}

	// Another user sees empty history.
	uid = 8
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/vietnam/history", nil))
	listResp.Items = nil
	_ = json.Unmarshal(rec.Body.Bytes(), &listResp)
	if len(listResp.Items) != 0 {
		t.Fatalf("expected user isolation, got %+v", listResp.Items)
	}

	// Delete removes title for user 7.
	uid = 7
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/vietnam/history/kkphim/tho-oi", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE history status %d: %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/vietnam/history", nil))
	listResp.Items = nil
	_ = json.Unmarshal(rec.Body.Bytes(), &listResp)
	if len(listResp.Items) != 1 || listResp.Items[0].Slug != "mai" {
		t.Fatalf("expected only mai after delete, got %+v", listResp.Items)
	}
}

func TestVietnamMergedSourcesAndMovies(t *testing.T) {
	var srvURL string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/api/danh-sach/phim-chieu-rap":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"APP_DOMAIN_CDN_IMAGE": srvURL,
					"items": []map[string]any{{
						"slug": "tho-oi", "name": "Thỏ Ơi!!", "type": "single", "year": 2026,
						"poster_url": "img/tho.jpg", "tmdb": map[string]any{"id": "1628819"},
					}},
					"params": map[string]any{"pagination": map[string]any{"totalItems": 1, "totalItemsPerPage": 24, "currentPage": 1, "totalPages": 1}},
				},
			})
		case "/v1/api/danh-sach/phim-le":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"APP_DOMAIN_CDN_IMAGE": srvURL,
					"items": []map[string]any{{
						"slug": "mai", "name": "Mai", "type": "single", "year": 2024, "poster_url": "img/mai.jpg",
					}},
					"params": map[string]any{"pagination": map[string]any{"totalItems": 1, "totalItemsPerPage": 24, "currentPage": 1, "totalPages": 1}},
				},
			})
		case "/api/quoc-gia/viet-nam":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{
					{"slug": "tho-oi", "name": "Thỏ Ơi!!", "type": "single", "year": 2026, "poster_url": srvURL + "/img/tho.jpg"},
					{"slug": "vsmov-only", "name": "Phim VSMOV", "type": "single", "year": 2025, "poster_url": srvURL + "/img/vs.jpg"},
				},
				"pagination": map[string]any{"totalItems": 2, "currentPage": 1, "totalPages": 1},
			})
		case "/api/films/quoc-gia/viet-nam":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"paginate": map[string]any{"current_page": 1, "total_page": 1, "total_items": 1},
				"items": []map[string]any{
					{"slug": "nguonc-only", "name": "Phim NguonC", "year": 2025, "total_episodes": 1, "thumb_url": srvURL + "/img/nc.jpg"},
				},
			})
		case "/phim/tho-oi":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"movie":  map[string]any{"slug": "tho-oi", "name": "Thỏ Ơi!!", "type": "single", "year": 2026},
				"episodes": []map[string]any{{
					"server_name": "Vietsub",
					"server_data": []map[string]any{{"name": "Full", "slug": "full", "link_m3u8": srvURL + "/kk.m3u8"}},
				}},
			})
		case "/api/phim/tho-oi":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"movie": map[string]any{"slug": "tho-oi", "name": "Thỏ Ơi!!", "type": "single", "year": 2026},
				"episodes": []map[string]any{{
					"server_name": "Thuyết Minh",
					"server_data": []map[string]any{{"name": "Full", "slug": "full", "link_embed": srvURL + "/video/vs1"}},
				}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer fake.Close()
	srvURL = fake.URL

	vn := &VietnamService{client: fake.Client(), kkphimBase: fake.URL, nguoncBase: fake.URL, vsmovBase: fake.URL}
	cat, err := vn.Catalog(t.Context(), "auto", "movies", "", 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Items) != 4 {
		t.Fatalf("expected 4 deduplicated merged movies across theater+movies+vsmov+nguonc, got %d: %+v", len(cat.Items), cat.Items)
	}
	if cat.Items[0].Slug != "tho-oi" || cat.Items[0].Source != "kkphim" {
		t.Fatalf("expected theater hit tho-oi first from kkphim, got %+v", cat.Items[0])
	}
	for i := 1; i < len(cat.Items); i++ {
		if cat.Items[i].Year > cat.Items[i-1].Year {
			t.Fatalf("expected descending year order, got %d before %d: %+v", cat.Items[i-1].Year, cat.Items[i].Year, cat.Items)
		}
	}

	det, err := vn.Detail(t.Context(), "kkphim", "tho-oi")
	if err != nil {
		t.Fatal(err)
	}
	if len(det.Servers) != 2 {
		t.Fatalf("expected merged servers from KKPhim + VSMOV, got %+v", det.Servers)
	}
}

func TestVietnamClassicsFilter(t *testing.T) {
	var srvURL string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/api/quoc-gia/viet-nam" && r.URL.Query().Get("page") == "1" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"APP_DOMAIN_CDN_IMAGE": srvURL,
					"items": []map[string]any{
						{"slug": "chung-mot-dong-song", "name": "Chung Một Dòng Sông", "type": "single", "year": 1959},
						{"slug": "chi-dau", "name": "Chị Dậu", "type": "single", "year": 1980},
						{"slug": "ao-lua-ha-dong", "name": "Áo Lụa Hà Đông", "type": "single", "year": 2006},
						{"slug": "tho-oi", "name": "Thỏ Ơi!!", "type": "single", "year": 2026},
					},
					"params": map[string]any{"pagination": map[string]any{"totalItems": 4, "totalItemsPerPage": 24, "currentPage": 1, "totalPages": 1}},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer fake.Close()
	srvURL = fake.URL

	vn := &VietnamService{client: fake.Client(), kkphimBase: fake.URL, nguoncBase: fake.URL, vsmovBase: fake.URL}

	cat2010, err := vn.Catalog(t.Context(), "auto", "classics", "", 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(cat2010.Items) != 3 || cat2010.Items[0].Year != 2006 || cat2010.Items[2].Year != 1959 {
		t.Fatalf("expected 3 classics < 2010 sorted desc, got %+v", cat2010.Items)
	}

	seedDet, err := vn.Detail(t.Context(), "classic", "thang-bom")
	if err != nil || seedDet.Name != "Thằng Bờm" || seedDet.Year != 1987 || len(seedDet.ExternalLinks) == 0 || !strings.HasPrefix(seedDet.Poster, "/api/v1/vietnam/image/") {
		t.Fatalf("expected classic seed fallback detail with links and poster, got err=%v det=%+v", err, seedDet)
	}
}
