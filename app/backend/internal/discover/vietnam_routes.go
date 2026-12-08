package discover

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// vietnamRoutes registers the Vietnam catalog, streaming relay, and download
// routes on the shared API mux.
func (h *Handlers) vietnamRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/vietnam/catalog", h.vietnamCatalog)
	m.HandleFunc("GET /api/v1/vietnam/title/{source}/{slug}", h.vietnamTitle)
	m.HandleFunc("GET /api/v1/vietnam/image/{id}", h.vietnamImage)
	m.HandleFunc("POST /api/v1/vietnam/stream", h.vietnamStartStream)
	m.HandleFunc("GET /api/v1/vietnam/stream/{id}/manifest.m3u8", h.vietnamStreamManifest)
	m.HandleFunc("GET /api/v1/vietnam/stream/{id}/seg/{n}", h.vietnamStreamSegment)
	m.HandleFunc("GET /api/v1/vietnam/stream/{id}/download", h.vietnamStreamDownload)
	m.HandleFunc("GET /api/v1/vietnam/downloads", h.vietnamListDownloads)
	m.HandleFunc("POST /api/v1/vietnam/downloads", h.vietnamStartDownload)
	m.HandleFunc("POST /api/v1/vietnam/downloads/batch", h.vietnamStartBatchDownload)
	m.HandleFunc("DELETE /api/v1/vietnam/downloads/{id}", h.vietnamDeleteDownload)
}

func (h *Handlers) vietnam() *VietnamService {
	if h.Vietnam != nil {
		return h.Vietnam
	}
	return &h.vietnamDefault
}

func (h *Handlers) vietnamUserID(r *http.Request) int64 {
	if h.UserID == nil {
		return 0
	}
	return h.UserID(r)
}

func (h *Handlers) vietnamCatalog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	year, _ := strconv.Atoi(q.Get("year"))
	cat, err := h.vietnam().Catalog(r.Context(), q.Get("source"), q.Get("category"), q.Get("q"), year, page)
	if err != nil {
		webserver.Fail(w, http.StatusBadGateway, "Vietnamese movie source is temporarily unavailable.")
		return
	}
	webserver.WriteJSON(w, http.StatusOK, cat)
}

func (h *Handlers) vietnamTitle(w http.ResponseWriter, r *http.Request) {
	det, err := h.vietnam().Detail(r.Context(), r.PathValue("source"), r.PathValue("slug"))
	if err != nil {
		webserver.Fail(w, http.StatusBadGateway, "Could not load movie details from the Vietnamese source.")
		return
	}
	webserver.WriteJSON(w, http.StatusOK, det)
}

func (h *Handlers) vietnamImage(w http.ResponseWriter, r *http.Request) {
	target, ok := h.vietnam().lookupImage(r.PathValue("id"))
	if !ok {
		webserver.Fail(w, http.StatusNotFound, "Image not found.")
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target, nil)
	if err != nil {
		webserver.Fail(w, http.StatusBadGateway, "Could not load image.")
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := h.vietnam().httpClient().Do(req)
	if err != nil {
		webserver.Fail(w, http.StatusBadGateway, "Could not load image.")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		webserver.Fail(w, http.StatusBadGateway, "Could not load image.")
		return
	}
	ct := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(strings.ToLower(ct), "image/") {
		ct = "image/jpeg"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = io.Copy(w, io.LimitReader(resp.Body, vietnamMaxImgBody))
}

type vnStreamReq struct {
	Source  string `json:"source"`
	Slug    string `json:"slug"`
	Server  int    `json:"server"`
	Episode int    `json:"episode"`
}

func decodeVNJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(out); err != nil {
		webserver.Fail(w, http.StatusBadRequest, "Invalid JSON request body.")
		return false
	}
	return true
}

func (h *Handlers) vietnamStartStream(w http.ResponseWriter, r *http.Request) {
	var body vnStreamReq
	if !decodeVNJSON(w, r, &body) {
		return
	}
	det, ep, ok := h.resolveVietnamEpisode(w, r, body.Source, body.Slug, body.Server, body.Episode)
	if !ok {
		return
	}
	if ep.m3u8URL == "" {
		webserver.Fail(w, http.StatusUnprocessableEntity, "No direct HD stream is available for this episode.")
		return
	}
	id := h.vietnam().relay.register(h.vietnamUserID(r), det.Name, ep.Name, det.Year, ep.m3u8URL)
	webserver.WriteJSON(w, http.StatusOK, map[string]any{
		"id":           id,
		"title":        det.Name,
		"episode":      ep.Name,
		"manifest_url": "/api/v1/vietnam/stream/" + id + "/manifest.m3u8",
		"download_url": "/api/v1/vietnam/stream/" + id + "/download",
		"filename":     vnFilename(det.Name, det.Year, ep.Name),
	})
}

func (h *Handlers) vietnamStreamManifest(w http.ResponseWriter, r *http.Request) {
	st, ok := h.vietnam().relay.lookup(r.PathValue("id"), h.vietnamUserID(r))
	if !ok {
		webserver.Fail(w, http.StatusNotFound, "Stream session expired. Press Watch again.")
		return
	}
	h.serveVietnamPlaylist(w, r, st, st.manifest)
}

func (h *Handlers) vietnamStreamSegment(w http.ResponseWriter, r *http.Request) {
	st, ok := h.vietnam().relay.lookup(r.PathValue("id"), h.vietnamUserID(r))
	if !ok {
		webserver.Fail(w, http.StatusNotFound, "Stream session expired.")
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 1 {
		webserver.Fail(w, http.StatusBadRequest, "Invalid segment index.")
		return
	}
	target, ok := st.getURL(n)
	if !ok {
		webserver.Fail(w, http.StatusNotFound, "Segment not found.")
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target, nil)
	if err != nil {
		webserver.Fail(w, http.StatusBadGateway, "Could not fetch stream segment.")
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := h.vietnam().streamClient().Do(req)
	if err != nil {
		webserver.Fail(w, http.StatusBadGateway, "Could not fetch stream segment.")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		webserver.Fail(w, http.StatusBadGateway, "Upstream stream segment failed.")
		return
	}
	ct := resp.Header.Get("Content-Type")
	if strings.Contains(strings.ToLower(ct), "mpegurl") || strings.HasSuffix(strings.ToLower(strings.Split(target, "?")[0]), ".m3u8") {
		body, err := io.ReadAll(io.LimitReader(resp.Body, vnRelayMaxList))
		if err != nil {
			webserver.Fail(w, http.StatusBadGateway, "Could not read playlist.")
			return
		}
		finalURL := target
		if resp.Request != nil && resp.Request.URL != nil {
			finalURL = resp.Request.URL.String()
		}
		h.writeRewrittenPlaylist(w, st, finalURL, body)
		return
	}
	if ct == "" {
		ct = "video/mp2t"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, max-age=300")
	_, _ = io.Copy(w, io.LimitReader(resp.Body, vnRelayMaxSeg))
}

func (h *Handlers) serveVietnamPlaylist(w http.ResponseWriter, r *http.Request, st *vnRelayStream, target string) {
	body, finalURL, err := h.vietnam().fetchPlaylist(r.Context(), target)
	if err != nil {
		webserver.Fail(w, http.StatusBadGateway, "Could not load HLS playlist.")
		return
	}
	if !vnIsPlaylist("", finalURL, body) {
		webserver.Fail(w, http.StatusBadGateway, "Upstream did not return an HLS playlist.")
		return
	}
	h.writeRewrittenPlaylist(w, st, finalURL, body)
}

func (h *Handlers) writeRewrittenPlaylist(w http.ResponseWriter, st *vnRelayStream, finalURL string, body []byte) {
	rewritten := vnRewritePlaylist(finalURL, body, func(abs string) string {
		n := st.addURL(abs)
		return fmt.Sprintf("/api/v1/vietnam/stream/%s/seg/%d", st.id, n)
	})
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(rewritten)
}

func (h *Handlers) vietnamStreamDownload(w http.ResponseWriter, r *http.Request) {
	st, ok := h.vietnam().relay.lookup(r.PathValue("id"), h.vietnamUserID(r))
	if !ok {
		webserver.Fail(w, http.StatusNotFound, "Download link expired. Open the title again.")
		return
	}
	segs, err := h.vietnam().resolveSegments(r.Context(), st.manifest)
	if err != nil {
		webserver.Fail(w, http.StatusBadGateway, "Could not prepare video download.")
		return
	}
	name := vnFilename(st.title, st.year, st.episode)
	w.Header().Set("Content-Type", "video/mp2t")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, strings.ReplaceAll(name, `"`, "")))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	for _, segURL := range segs {
		if r.Context().Err() != nil {
			return
		}
		data, err := h.vietnam().fetchSegmentWithRetry(r.Context(), segURL)
		if err != nil {
			return
		}
		if _, err := w.Write(data); err != nil {
			return
		}
		if flusher != nil {
			flusher.Flush()
		}
	}
}

func (h *Handlers) vietnamListDownloads(w http.ResponseWriter, r *http.Request) {
	folders := []VietnamFolder{}
	if h.VietnamFolders != nil {
		if fs, err := h.VietnamFolders(r.Context()); err == nil && fs != nil {
			folders = fs
		}
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{
		"downloads": h.vietnam().downloads.list(),
		"folders":   folders,
	})
}

type vnDownloadReq struct {
	Source   string `json:"source"`
	Slug     string `json:"slug"`
	Server   int    `json:"server"`
	Episode  int    `json:"episode"`
	FolderID int64  `json:"folder_id"`
}

func (h *Handlers) vietnamStartDownload(w http.ResponseWriter, r *http.Request) {
	var body vnDownloadReq
	if !decodeVNJSON(w, r, &body) {
		return
	}
	det, ep, ok := h.resolveVietnamEpisode(w, r, body.Source, body.Slug, body.Server, body.Episode)
	if !ok {
		return
	}
	var folders []VietnamFolder
	if h.VietnamFolders != nil {
		var err error
		folders, err = h.VietnamFolders(r.Context())
		if err != nil {
			webserver.Internal(w, "api", err)
			return
		}
	}
	chosen, ok := pickVietnamFolder(folders, body.FolderID, det.Kind)
	if !ok {
		webserver.Fail(w, http.StatusBadRequest, "Add a writable Movies or TV shows Library folder in Settings first.")
		return
	}
	job, err := h.vietnam().startServerDownload(chosen, det, ep, h.vietnamNotify)
	if err != nil {
		webserver.Fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	webserver.WriteJSON(w, http.StatusAccepted, job)
}

type vnBatchDownloadReq struct {
	Source   string `json:"source"`
	Slug     string `json:"slug"`
	Server   int    `json:"server"`
	Episodes []int  `json:"episodes"`
	All      bool   `json:"all"`
	FolderID int64  `json:"folder_id"`
}

func (h *Handlers) vietnamStartBatchDownload(w http.ResponseWriter, r *http.Request) {
	var body vnBatchDownloadReq
	if !decodeVNJSON(w, r, &body) {
		return
	}
	det, err := h.vietnam().Detail(r.Context(), body.Source, body.Slug)
	if err != nil {
		webserver.Fail(w, http.StatusBadGateway, "Could not load movie details.")
		return
	}
	if body.Server < 0 || body.Server >= len(det.Servers) {
		webserver.Fail(w, http.StatusBadRequest, "Invalid server selection.")
		return
	}
	allEps := det.Servers[body.Server].Episodes
	var picked []VietnamEpisode
	if body.All {
		for _, ep := range allEps {
			if ep.HasStream && ep.m3u8URL != "" {
				picked = append(picked, ep)
			}
		}
	} else {
		seen := map[int]bool{}
		for _, idx := range body.Episodes {
			if idx < 0 || idx >= len(allEps) || seen[idx] {
				continue
			}
			seen[idx] = true
			if allEps[idx].HasStream && allEps[idx].m3u8URL != "" {
				picked = append(picked, allEps[idx])
			}
		}
	}
	if len(picked) == 0 {
		webserver.Fail(w, http.StatusUnprocessableEntity, "No direct HD stream is available for the selected episodes.")
		return
	}
	var folders []VietnamFolder
	if h.VietnamFolders != nil {
		folders, err = h.VietnamFolders(r.Context())
		if err != nil {
			webserver.Internal(w, "api", err)
			return
		}
	}
	chosen, ok := pickVietnamFolder(folders, body.FolderID, det.Kind)
	if !ok {
		webserver.Fail(w, http.StatusBadRequest, "Add a writable Movies or TV shows Library folder in Settings first.")
		return
	}
	started := make([]VietnamDownload, 0, len(picked))
	for _, ep := range picked {
		job, err := h.vietnam().startServerDownload(chosen, det, ep, h.vietnamNotify)
		if err == nil {
			started = append(started, job)
		}
	}
	if len(started) == 0 {
		webserver.Fail(w, http.StatusUnprocessableEntity, "Could not start downloads for the selected episodes.")
		return
	}
	webserver.WriteJSON(w, http.StatusAccepted, map[string]any{
		"downloads": started,
		"count":     len(started),
	})
}

func (h *Handlers) vietnamNotify(dir, kind string) {
	if h.VietnamOnDownloaded == nil {
		return
	}
	h.VietnamOnDownloaded(dir, kind)
}

func (h *Handlers) vietnamDeleteDownload(w http.ResponseWriter, r *http.Request) {
	if !h.vietnam().downloads.cancelOrRemove(r.PathValue("id")) {
		webserver.Fail(w, http.StatusNotFound, "Download not found.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) resolveVietnamEpisode(w http.ResponseWriter, r *http.Request, source, slug string, serverIdx, epIdx int) (VietnamDetail, VietnamEpisode, bool) {
	det, err := h.vietnam().Detail(r.Context(), source, slug)
	if err != nil {
		webserver.Fail(w, http.StatusBadGateway, "Could not load movie details.")
		return VietnamDetail{}, VietnamEpisode{}, false
	}
	if serverIdx < 0 || serverIdx >= len(det.Servers) {
		webserver.Fail(w, http.StatusBadRequest, "Invalid server selection.")
		return VietnamDetail{}, VietnamEpisode{}, false
	}
	eps := det.Servers[serverIdx].Episodes
	if epIdx < 0 || epIdx >= len(eps) {
		webserver.Fail(w, http.StatusBadRequest, "Invalid episode selection.")
		return VietnamDetail{}, VietnamEpisode{}, false
	}
	return det, eps[epIdx], true
}

func pickVietnamFolder(folders []VietnamFolder, wantID int64, kind string) (VietnamFolder, bool) {
	if len(folders) == 0 {
		return VietnamFolder{}, false
	}
	if wantID > 0 {
		for _, f := range folders {
			if f.ID == wantID {
				return f, true
			}
		}
		return VietnamFolder{}, false
	}
	for _, f := range folders {
		if f.Kind == kind {
			return f, true
		}
	}
	return folders[0], true
}
