package discover

import (
	"bufio"
	"bytes"
	"container/list"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	vnRelayTTL       = 4 * time.Hour
	vnRelayMaxActive = 32
	vnRelayMaxURLs   = 8000
	vnRelayMaxList   = 4 << 20
	vnRelayMaxSeg    = 64 << 20
)

var vnURIAttrRe = regexp.MustCompile(`URI="([^"]+)"`)

type vnRelayAddr struct {
	n   int
	url string
}

type vnRelayStream struct {
	id       string
	user     int64
	title    string
	episode  string
	year     int
	manifest string
	referer  string
	expires  time.Time
	last     time.Time
	mu       sync.Mutex
	addrs    map[int]*list.Element
	index    map[string]int
	recent   list.List
	next     int
}

type vnRelay struct {
	mu      sync.Mutex
	streams map[string]*vnRelayStream
	byKey   map[string]string
}

func (r *vnRelay) register(user int64, title, episode string, year int, manifest, referer string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.streams == nil {
		r.streams = map[string]*vnRelayStream{}
		r.byKey = map[string]string{}
	}
	now := time.Now()
	for id, st := range r.streams {
		if now.After(st.expires) {
			delete(r.streams, id)
		}
	}
	key := fmt.Sprintf("%d|%s|%s", user, manifest, referer)
	if id, ok := r.byKey[key]; ok {
		if st, ok2 := r.streams[id]; ok2 && now.Before(st.expires) {
			st.last = now
			st.expires = now.Add(vnRelayTTL)
			return id
		}
	}
	if len(r.streams) >= vnRelayMaxActive {
		var oldestID string
		var oldestTime time.Time
		for id, st := range r.streams {
			if oldestID == "" || st.last.Before(oldestTime) {
				oldestID, oldestTime = id, st.last
			}
		}
		if oldestID != "" {
			delete(r.streams, oldestID)
		}
	}
	id := vnRandID(12)
	r.streams[id] = &vnRelayStream{
		id:       id,
		user:     user,
		title:    title,
		episode:  episode,
		year:     year,
		manifest: manifest,
		referer:  referer,
		expires:  now.Add(vnRelayTTL),
		last:     now,
		addrs:    map[int]*list.Element{},
		index:    map[string]int{},
	}
	r.byKey[key] = id
	return id
}

func (r *vnRelay) lookup(id string, user int64) (*vnRelayStream, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	st, ok := r.streams[id]
	if !ok || time.Now().After(st.expires) {
		return nil, false
	}
	if st.user != 0 && user != 0 && st.user != user {
		return nil, false
	}
	st.last = time.Now()
	return st, true
}

func (st *vnRelayStream) addURL(target string) int {
	st.mu.Lock()
	defer st.mu.Unlock()
	if n, ok := st.index[target]; ok {
		if el, ok2 := st.addrs[n]; ok2 {
			st.recent.MoveToFront(el)
		}
		return n
	}
	for st.recent.Len() >= vnRelayMaxURLs {
		back := st.recent.Back()
		if back == nil {
			break
		}
		ev := back.Value.(vnRelayAddr)
		st.recent.Remove(back)
		delete(st.addrs, ev.n)
		delete(st.index, ev.url)
	}
	st.next++
	n := st.next
	el := st.recent.PushFront(vnRelayAddr{n: n, url: target})
	st.addrs[n] = el
	st.index[target] = n
	return n
}

func (st *vnRelayStream) getURL(n int) (string, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	el, ok := st.addrs[n]
	if !ok {
		return "", false
	}
	st.recent.MoveToFront(el)
	return el.Value.(vnRelayAddr).url, true
}

func vnResolveRef(baseURL, ref string) (string, error) {
	b, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}
	r, err := url.Parse(strings.TrimSpace(ref))
	if err != nil {
		return "", err
	}
	u := b.ResolveReference(r)
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("unsupported playlist URL scheme")
	}
	return u.String(), nil
}

func vnIsPlaylist(contentType, targetURL string, body []byte) bool {
	ct := strings.ToLower(contentType)
	if strings.Contains(ct, "mpegurl") || strings.HasSuffix(strings.ToLower(strings.Split(targetURL, "?")[0]), ".m3u8") {
		return true
	}
	return bytes.HasPrefix(bytes.TrimSpace(body), []byte("#EXTM3U"))
}

// vnRewritePlaylist rewrites every playlist, segment, and key URI in an HLS
// manifest so the browser fetches everything through HolyArrs's same-origin
// relay endpoint.
func vnRewritePlaylist(baseURL string, body []byte, segURL func(abs string) string) []byte {
	var out bytes.Buffer
	sc := bufio.NewScanner(bytes.NewReader(body))
	sc.Buffer(make([]byte, 0, 64*1024), vnRelayMaxList)
	for sc.Scan() {
		line := sc.Text()
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			out.WriteString("\n")
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			if strings.Contains(trimmed, `URI="`) {
				line = vnURIAttrRe.ReplaceAllStringFunc(line, func(m string) string {
					sub := vnURIAttrRe.FindStringSubmatch(m)
					if len(sub) < 2 {
						return m
					}
					abs, err := vnResolveRef(baseURL, sub[1])
					if err != nil {
						return m
					}
					return `URI="` + segURL(abs) + `"`
				})
			}
			out.WriteString(line)
			out.WriteString("\n")
			continue
		}
		abs, err := vnResolveRef(baseURL, trimmed)
		if err != nil {
			out.WriteString(line)
			out.WriteString("\n")
			continue
		}
		out.WriteString(segURL(abs))
		out.WriteString("\n")
	}
	return out.Bytes()
}

func (s *VietnamService) fetchPlaylist(ctx context.Context, targetURL, referer string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	resp, err := s.httpClient().Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("playlist returned status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, vnRelayMaxList))
	if err != nil {
		return nil, "", err
	}
	finalURL := targetURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return body, finalURL, nil
}
