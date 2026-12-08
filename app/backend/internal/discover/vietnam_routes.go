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

// vietnamRoutes registers the Vietnam catalog and Watch Now HLS relay routes.
func (h *Handlers) vietnamRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/vietnam/catalog", h.vietnamCatalog)
	m.HandleFunc("GET /api/v1/vietnam/title/{source}/{slug}", h.vietnamTitle)
	m.HandleFunc("GET /api/v1/vietnam/image/{id}", h.vietnamImage)
	m.HandleFunc("POST /api/v1/vietnam/stream", h.vietnamStartStream)
	m.HandleFunc("GET /api/v1/vietnam/stream/{id}/manifest.m3u8", h.vietnamStreamManifest)
	m.HandleFunc("GET /api/v1/vietnam/stream/{id}/seg/{n}", h.vietnamStreamSegment)
	m.HandleFunc("GET /api/v1/vietnam/history", h.vietnamListHistory)
	m.HandleFunc("PUT /api/v1/vietnam/history", h.vietnamSaveHistory)
	m.HandleFunc("DELETE /api/v1/vietnam/history/{source}/{slug}", h.vietnamDeleteHistory)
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
	m3u8 := ep.m3u8URL
	referer := ""
	if m3u8 == "" && ep.embedURL != "" {
		resolved, ref, err := h.vietnam().resolveEmbedM3U8(r.Context(), ep.embedURL)
		if err == nil && resolved != "" {
			m3u8 = resolved
			referer = ref
		}
	}
	if m3u8 == "" {
		webserver.Fail(w, http.StatusUnprocessableEntity, "No direct HD stream is available for this episode.")
		return
	}
	id := h.vietnam().relay.register(h.vietnamUserID(r), det.Name, ep.Name, det.Year, m3u8, referer)
	webserver.WriteJSON(w, http.StatusOK, map[string]any{
		"id":           id,
		"title":        det.Name,
		"episode":      ep.Name,
		"manifest_url": "/api/v1/vietnam/stream/" + id + "/manifest.m3u8",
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
	if st.referer != "" {
		req.Header.Set("Referer", st.referer)
	}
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
	body, finalURL, err := h.vietnam().fetchPlaylist(r.Context(), target, st.referer)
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

func (h *Handlers) vietnamRawPoster(poster string) string {
	const prefix = "/api/v1/vietnam/image/"
	poster = strings.TrimSpace(poster)
	if id, ok := strings.CutPrefix(poster, prefix); ok {
		if raw, found := h.vietnam().lookupImage(id); found {
			return raw
		}
		return ""
	}
	if strings.HasPrefix(poster, "http://") || strings.HasPrefix(poster, "https://") {
		return poster
	}
	return ""
}

func (h *Handlers) vietnamProxyPosters(rows []VietnamHistoryRow) {
	vn := h.vietnam()
	for i := range rows {
		if rows[i].Poster != "" && !strings.HasPrefix(rows[i].Poster, "/api/v1/vietnam/image/") {
			rows[i].Poster = vn.registerImage(rows[i].Poster)
		}
	}
}

func (h *Handlers) vietnamListHistory(w http.ResponseWriter, r *http.Request) {
	if h.Store == nil {
		webserver.WriteJSON(w, http.StatusOK, map[string]any{"items": []VietnamHistoryRow{}})
		return
	}
	uid := h.vietnamUserID(r)
	q := r.URL.Query()
	source := strings.TrimSpace(q.Get("source"))
	slug := strings.TrimSpace(q.Get("slug"))
	var (
		rows []VietnamHistoryRow
		err  error
	)
	if source != "" && slug != "" {
		rows, err = readVietnamTitleProgress(r.Context(), h.Store.Read(), uid, source, slug)
	} else {
		rows, err = readVietnamHistory(r.Context(), h.Store.Read(), uid, 24)
	}
	if err != nil {
		webserver.Fail(w, http.StatusInternalServerError, "Could not load watch progress.")
		return
	}
	h.vietnamProxyPosters(rows)
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"items": rows})
}

func (h *Handlers) vietnamSaveHistory(w http.ResponseWriter, r *http.Request) {
	var body VietnamHistoryRow
	if !decodeVNJSON(w, r, &body) {
		return
	}
	body.Source = strings.TrimSpace(body.Source)
	body.Slug = strings.TrimSpace(body.Slug)
	body.Name = strings.TrimSpace(body.Name)
	body.EpisodeName = strings.TrimSpace(body.EpisodeName)
	if body.Source == "" || body.Slug == "" {
		webserver.Fail(w, http.StatusBadRequest, "Source and slug are required.")
		return
	}
	if body.ServerIdx < 0 || body.EpisodeIdx < 0 {
		webserver.Fail(w, http.StatusBadRequest, "Invalid episode selection.")
		return
	}
	if h.Store == nil {
		webserver.WriteJSON(w, http.StatusOK, body)
		return
	}
	body.Poster = h.vietnamRawPoster(body.Poster)
	saved, err := upsertVietnamHistory(r.Context(), h.Store, h.vietnamUserID(r), body)
	if err != nil {
		webserver.Fail(w, http.StatusInternalServerError, "Could not save watch progress.")
		return
	}
	if saved.Poster != "" {
		saved.Poster = h.vietnam().registerImage(saved.Poster)
	}
	webserver.WriteJSON(w, http.StatusOK, saved)
}

func (h *Handlers) vietnamDeleteHistory(w http.ResponseWriter, r *http.Request) {
	source := strings.TrimSpace(r.PathValue("source"))
	slug := strings.TrimSpace(r.PathValue("slug"))
	if source == "" || slug == "" {
		webserver.Fail(w, http.StatusBadRequest, "Source and slug are required.")
		return
	}
	if h.Store != nil {
		if err := deleteVietnamHistory(r.Context(), h.Store, h.vietnamUserID(r), source, slug); err != nil {
			webserver.Fail(w, http.StatusInternalServerError, "Could not remove watch progress.")
			return
		}
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}
