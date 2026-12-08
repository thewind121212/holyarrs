package discover

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVietnamCatalogStreamAndDownload(t *testing.T) {
	var srvURL string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/api/quoc-gia/viet-nam", "/v1/api/danh-sach/phim-chieu-rap":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"APP_DOMAIN_CDN_IMAGE": srvURL,
					"items": []map[string]any{{
						"slug":            "mai-2024",
						"name":            "Mai",
						"origin_name":     "Mai",
						"type":            "single",
						"poster_url":      "img/mai.jpg",
						"thumb_url":       "img/mai-bg.jpg",
						"year":            2024,
						"quality":         "FHD",
						"lang":            "Vietsub",
						"episode_current": "Full",
						"time":            "131 phút",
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
		case "/phim/mai-2024":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"movie": map[string]any{
					"slug":            "mai-2024",
					"name":            "Mai",
					"origin_name":     "Mai",
					"content":         "<p>A story set in Saigon.</p>",
					"type":            "single",
					"poster_url":      srvURL + "/img/mai.jpg",
					"thumb_url":       srvURL + "/img/mai-bg.jpg",
					"year":            2024,
					"quality":         "FHD",
					"lang":            "Vietsub",
					"episode_current": "Full",
					"time":            "131 phút",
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
		case "/img/mai.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("fakejpg"))
		case "/hls/master.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			_, _ = w.Write([]byte("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=2000000,RESOLUTION=1920x1080\n1080/index.m3u8\n"))
		case "/hls/1080/index.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			_, _ = w.Write([]byte("#EXTM3U\n#EXT-X-VERSION:3\n#EXTINF:4.0,\nseg1.ts\n#EXTINF:4.0,\nseg2.ts\n#EXT-X-ENDLIST\n"))
		case "/hls/1080/seg1.ts":
			_, _ = w.Write([]byte("SEG1"))
		case "/hls/1080/seg2.ts":
			_, _ = w.Write([]byte("SEG2"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer fake.Close()
	srvURL = fake.URL

	tmpDir := t.TempDir()
	vn := &VietnamService{
		client:     fake.Client(),
		kkphimBase: fake.URL,
		nguoncBase: fake.URL,
	}
	h := &Handlers{Deps: Deps{
		UserID:  func(*http.Request) int64 { return 7 },
		Vietnam: vn,
		VietnamFolders: func(context.Context) ([]VietnamFolder, error) {
			return []VietnamFolder{{ID: 1, Path: tmpDir, Kind: "movie", Label: "Movies"}}, nil
		},
	}}
	mux := http.NewServeMux()
	h.vietnamRoutes(mux)

	// 1. Catalog (Movie Theater default) + proxied poster
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/vietnam/catalog?source=kkphim&category=theater&page=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("catalog status %d: %s", rec.Code, rec.Body.String())
	}
	var cat VietnamCatalog
	if err := json.Unmarshal(rec.Body.Bytes(), &cat); err != nil {
		t.Fatal(err)
	}
	if len(cat.Items) != 1 || cat.Items[0].Slug != "mai-2024" || !strings.HasPrefix(cat.Items[0].Poster, "/api/v1/vietnam/image/") {
		t.Fatalf("unexpected catalog: %+v", cat)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, cat.Items[0].Poster, nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "fakejpg" {
		t.Fatalf("image proxy status=%d body=%q", rec.Code, rec.Body.String())
	}

	// 2. Detail
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/vietnam/title/kkphim/mai-2024", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("detail status %d: %s", rec.Code, rec.Body.String())
	}
	var det VietnamDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &det); err != nil {
		t.Fatal(err)
	}
	if det.Description != "A story set in Saigon." || len(det.Servers) != 1 || !det.Servers[0].Episodes[0].HasStream {
		t.Fatalf("unexpected detail: %+v", det)
	}

	// 3. Start HLS stream relay and read rewritten master + media playlist + segment
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/vietnam/stream", bytes.NewBufferString(`{"source":"kkphim","slug":"mai-2024","server":0,"episode":0}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("stream start status %d: %s", rec.Code, rec.Body.String())
	}
	var st struct {
		ID          string `json:"id"`
		ManifestURL string `json:"manifest_url"`
		DownloadURL string `json:"download_url"`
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

	// 4. Direct browser download streams concatenated TS segments
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, st.DownloadURL, nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "SEG1SEG2" {
		t.Fatalf("browser download status=%d body=%q", rec.Code, rec.Body.String())
	}

	// 5. Server folder download writes the assembled file to disk
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/vietnam/downloads", bytes.NewBufferString(`{"source":"kkphim","slug":"mai-2024","server":0,"episode":0,"folder_id":1}`)))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("server download status %d: %s", rec.Code, rec.Body.String())
	}
	var job VietnamDownload
	if err := json.Unmarshal(rec.Body.Bytes(), &job); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/vietnam/downloads", nil))
		var list struct {
			Downloads []VietnamDownload `json:"downloads"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &list)
		if len(list.Downloads) == 1 && list.Downloads[0].Status == "finished" {
			job = list.Downloads[0]
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if job.Status != "finished" || job.Percent != 100 {
		t.Fatalf("server download did not finish: %+v", job)
	}
	wantPath := filepath.Join(tmpDir, "Mai (2024)", "Mai (2024).ts")
	got, err := os.ReadFile(wantPath)
	if err != nil || string(got) != "SEG1SEG2" {
		t.Fatalf("downloaded file err=%v data=%q", err, string(got))
	}

	// 6. Remove finished download from list
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/vietnam/downloads/"+job.ID, nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete download status %d", rec.Code)
	}
}

func TestVietnamBatchShowNamingAndNotify(t *testing.T) {
	var srvURL string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/phim/lua-trang":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"movie": map[string]any{
					"slug": "lua-trang",
					"name": "Lửa Trắng",
					"type": "series",
					"year": 2026,
				},
				"episodes": []map[string]any{{
					"server_name": "Vietsub",
					"server_data": []map[string]any{
						{"name": "Tập 01", "slug": "tap-01", "link_m3u8": srvURL + "/hls/ep1.m3u8"},
						{"name": "Tập 02", "slug": "tap-02", "link_m3u8": srvURL + "/hls/ep2.m3u8"},
					},
				}},
			})
		case "/hls/ep1.m3u8", "/hls/ep2.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			_, _ = w.Write([]byte("#EXTM3U\n#EXTINF:4.0,\nseg.ts\n#EXT-X-ENDLIST\n"))
		case "/hls/seg.ts":
			_, _ = w.Write([]byte("OK"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer fake.Close()
	srvURL = fake.URL

	tmpDir := t.TempDir()
	notified := make(chan string, 4)
	vn := &VietnamService{client: fake.Client(), kkphimBase: fake.URL, nguoncBase: fake.URL}
	h := &Handlers{Deps: Deps{
		UserID:  func(*http.Request) int64 { return 1 },
		Vietnam: vn,
		VietnamFolders: func(context.Context) ([]VietnamFolder, error) {
			return []VietnamFolder{{ID: 2, Path: tmpDir, Kind: "show", Label: "Shows"}}, nil
		},
		VietnamOnDownloaded: func(dir, _ string) { notified <- dir },
	}}
	mux := http.NewServeMux()
	h.vietnamRoutes(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/vietnam/downloads/batch", bytes.NewBufferString(`{"source":"kkphim","slug":"lua-trang","server":0,"all":true,"folder_id":2}`)))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("batch status %d: %s", rec.Code, rec.Body.String())
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		ep1 := filepath.Join(tmpDir, "Lửa Trắng (2026)", "Season 01", "Lửa Trắng (2026) - S01E01.ts")
		ep2 := filepath.Join(tmpDir, "Lửa Trắng (2026)", "Season 01", "Lửa Trắng (2026) - S01E02.ts")
		if _, err1 := os.Stat(ep1); err1 == nil {
			if _, err2 := os.Stat(ep2); err2 == nil {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, want := range []string{
		filepath.Join(tmpDir, "Lửa Trắng (2026)", "Season 01", "Lửa Trắng (2026) - S01E01.ts"),
		filepath.Join(tmpDir, "Lửa Trắng (2026)", "Season 01", "Lửa Trắng (2026) - S01E02.ts"),
	} {
		if b, err := os.ReadFile(want); err != nil || string(b) != "OK" {
			t.Fatalf("expected %s to be written, err=%v data=%q", want, err, string(b))
		}
	}
	select {
	case dir := <-notified:
		if !strings.HasSuffix(dir, filepath.Join("Lửa Trắng (2026)", "Season 01")) {
			t.Fatalf("unexpected notified dir: %s", dir)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expected media server notification on download finish")
	}
}
