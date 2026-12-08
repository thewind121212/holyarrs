package discover

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	vnDownloadWorkers   = 4
	vnDownloadMaxJobs   = 120
	vnDownloadMaxActive = 2
	vnSegmentRetries    = 3
)

var vnEpisodeNumRe = regexp.MustCompile(`\d+`)

// VietnamFolder is a writable Library folder a Vietnam download can target.
type VietnamFolder struct {
	ID    int64  `json:"id"`
	Path  string `json:"path"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

// VietnamDownload tracks one server-side HLS download saved to disk.
type VietnamDownload struct {
	ID            string     `json:"id"`
	Source        string     `json:"source"`
	Slug          string     `json:"slug"`
	Title         string     `json:"title"`
	Episode       string     `json:"episode"`
	FolderPath    string     `json:"folder_path"`
	FilePath      string     `json:"file_path,omitempty"`
	Status        string     `json:"status"` // queued, downloading, finished, failed, cancelled
	Percent       int        `json:"percent"`
	SegmentsDone  int        `json:"segments_done"`
	SegmentsTotal int        `json:"segments_total"`
	Bytes         int64      `json:"bytes"`
	Error         string     `json:"error,omitempty"`
	StartedAt     time.Time  `json:"started_at"`
	FinishedAt    *time.Time `json:"finished_at,omitempty"`
}

type vnDownloadJob struct {
	VietnamDownload
	cancel context.CancelFunc
}

type vnDownloadManager struct {
	mu   sync.Mutex
	jobs map[string]*vnDownloadJob
	sem  chan struct{}
}

func (m *vnDownloadManager) acquire(ctx context.Context) error {
	m.mu.Lock()
	if m.sem == nil {
		m.sem = make(chan struct{}, vnDownloadMaxActive)
	}
	sem := m.sem
	m.mu.Unlock()
	select {
	case sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *vnDownloadManager) release() {
	m.mu.Lock()
	sem := m.sem
	m.mu.Unlock()
	if sem != nil {
		<-sem
	}
}

func (m *vnDownloadManager) list() []VietnamDownload {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]VietnamDownload, 0, len(m.jobs))
	for _, j := range m.jobs {
		out = append(out, j.VietnamDownload)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].StartedAt.After(out[j].StartedAt)
	})
	return out
}

func (m *vnDownloadManager) cancelOrRemove(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return false
	}
	if j.Status == "queued" || j.Status == "downloading" {
		if j.cancel != nil {
			j.cancel()
		}
		now := time.Now().UTC()
		j.Status = "cancelled"
		j.FinishedAt = &now
		return true
	}
	delete(m.jobs, id)
	return true
}

// vnDestPath builds Jellyfin and Plex friendly paths inside the chosen Library
// folder: movies sit in <Title (Year)>/<Title (Year)>.ts while shows place
// episodes under <Title (Year)>/Season 01/<Title (Year)> - S01E01.ts.
func vnDestPath(folder VietnamFolder, det VietnamDetail, ep VietnamEpisode) (string, string, error) {
	if strings.TrimSpace(folder.Path) == "" {
		return "", "", errors.New("no writable Library folder is configured")
	}
	showName := vnSanitizeName(det.Name)
	if showName == "" {
		showName = vnSanitizeName(det.Slug)
	}
	if showName == "" {
		showName = "vietnam-video"
	}
	titleDir := showName
	if det.Year > 0 {
		titleDir = fmt.Sprintf("%s (%d)", showName, det.Year)
	}

	isShow := det.Kind == "show" || folder.Kind == "show"
	destDir := filepath.Join(folder.Path, titleDir)
	var fileName string
	if isShow && !strings.EqualFold(strings.TrimSpace(ep.Name), "full") {
		destDir = filepath.Join(destDir, "Season 01")
		if num, ok := vnParseEpisodeNum(ep.Name); ok {
			fileName = fmt.Sprintf("%s - S01E%02d.ts", titleDir, num)
		} else {
			fileName = vnFilename(det.Name, det.Year, ep.Name)
		}
	} else {
		fileName = vnFilename(det.Name, det.Year, ep.Name)
	}

	destPath := filepath.Join(destDir, fileName)
	rel, err := filepath.Rel(filepath.Clean(folder.Path), filepath.Clean(destPath))
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", "", errors.New("invalid destination path")
	}
	return destDir, destPath, nil
}

func vnParseEpisodeNum(name string) (int, bool) {
	m := vnEpisodeNumRe.FindString(strings.TrimSpace(name))
	if m == "" {
		return 0, false
	}
	n, err := strconv.Atoi(m)
	if err != nil || n <= 0 || n > 9999 {
		return 0, false
	}
	return n, true
}

func (s *VietnamService) startServerDownload(folder VietnamFolder, det VietnamDetail, ep VietnamEpisode, onDone func(dir, kind string)) (VietnamDownload, error) {
	if ep.m3u8URL == "" {
		return VietnamDownload{}, errors.New("this episode has no direct HLS stream to download")
	}
	destDir, destPath, err := vnDestPath(folder, det, ep)
	if err != nil {
		return VietnamDownload{}, err
	}

	ctx, cancel := context.WithCancel(context.Background())
	id := vnRandID(10)
	job := &vnDownloadJob{
		VietnamDownload: VietnamDownload{
			ID:         id,
			Source:     det.Source,
			Slug:       det.Slug,
			Title:      det.Name,
			Episode:    ep.Name,
			FolderPath: folder.Path,
			FilePath:   destPath,
			Status:     "queued",
			StartedAt:  time.Now().UTC(),
		},
		cancel: cancel,
	}

	m := &s.downloads
	m.mu.Lock()
	if m.jobs == nil {
		m.jobs = map[string]*vnDownloadJob{}
	}
	if len(m.jobs) >= vnDownloadMaxJobs {
		m.trimFinishedLocked()
	}
	m.jobs[id] = job
	snap := job.VietnamDownload
	m.mu.Unlock()

	go s.runDownloadJob(ctx, id, destDir, destPath, det.Kind, ep.m3u8URL, onDone)
	return snap, nil
}

func (m *vnDownloadManager) trimFinishedLocked() {
	var done []*vnDownloadJob
	for _, j := range m.jobs {
		if j.Status != "queued" && j.Status != "downloading" {
			done = append(done, j)
		}
	}
	sort.Slice(done, func(i, j int) bool { return done[i].StartedAt.Before(done[j].StartedAt) })
	for _, j := range done {
		delete(m.jobs, j.ID)
		if len(m.jobs) < vnDownloadMaxJobs {
			break
		}
	}
}

func (s *VietnamService) updateJob(id string, fn func(*vnDownloadJob)) {
	m := &s.downloads
	m.mu.Lock()
	defer m.mu.Unlock()
	if j, ok := m.jobs[id]; ok {
		fn(j)
	}
}

func (s *VietnamService) runDownloadJob(ctx context.Context, id, destDir, destPath, kind, manifestURL string, onDone func(dir, kind string)) {
	fail := func(err error) {
		now := time.Now().UTC()
		s.updateJob(id, func(j *vnDownloadJob) {
			if j.Status == "cancelled" {
				return
			}
			if errors.Is(err, context.Canceled) {
				j.Status = "cancelled"
			} else {
				j.Status = "failed"
				j.Error = err.Error()
			}
			j.FinishedAt = &now
		})
	}

	if err := s.downloads.acquire(ctx); err != nil {
		fail(err)
		return
	}
	defer s.downloads.release()

	s.updateJob(id, func(j *vnDownloadJob) { j.Status = "downloading" })

	segs, err := s.resolveSegments(ctx, manifestURL)
	if err != nil {
		fail(err)
		return
	}
	s.updateJob(id, func(j *vnDownloadJob) { j.SegmentsTotal = len(segs) })

	if err := os.MkdirAll(destDir, 0o755); err != nil {
		fail(fmt.Errorf("could not create folder: %w", err))
		return
	}
	partPath := destPath + ".part"
	out, err := os.Create(partPath)
	if err != nil {
		fail(fmt.Errorf("could not create output file: %w", err))
		return
	}
	cleanup := true
	defer func() {
		_ = out.Close()
		if cleanup {
			_ = os.Remove(partPath)
		}
	}()

	// Fetch segments concurrently in bounded batches and write them in exact
	// playlist order so memory stays small even for long 1080p films.
	total := len(segs)
	var written int64
	done := 0
	for start := 0; start < total; start += vnDownloadWorkers {
		if ctx.Err() != nil {
			fail(ctx.Err())
			return
		}
		end := start + vnDownloadWorkers
		if end > total {
			end = total
		}
		batchLen := end - start
		chunks := make([][]byte, batchLen)
		errs := make([]error, batchLen)
		var wg sync.WaitGroup
		for i := 0; i < batchLen; i++ {
			wg.Add(1)
			go func(idx int, segURL string) {
				defer wg.Done()
				data, ferr := s.fetchSegmentWithRetry(ctx, segURL)
				chunks[idx] = data
				errs[idx] = ferr
			}(i, segs[start+i])
		}
		wg.Wait()
		for i := 0; i < batchLen; i++ {
			if errs[i] != nil {
				fail(fmt.Errorf("segment %d/%d failed: %w", start+i+1, total, errs[i]))
				return
			}
			n, werr := out.Write(chunks[i])
			if werr != nil {
				fail(fmt.Errorf("writing output file: %w", werr))
				return
			}
			written += int64(n)
			done++
		}
		pct := (done * 100) / total
		s.updateJob(id, func(j *vnDownloadJob) {
			j.SegmentsDone = done
			j.Bytes = written
			j.Percent = pct
		})
	}

	if err := out.Close(); err != nil {
		fail(err)
		return
	}
	if err := os.Rename(partPath, destPath); err != nil {
		fail(err)
		return
	}
	cleanup = false
	now := time.Now().UTC()
	s.updateJob(id, func(j *vnDownloadJob) {
		j.Status = "finished"
		j.Percent = 100
		j.SegmentsDone = total
		j.Bytes = written
		j.FinishedAt = &now
	})
	if onDone != nil {
		onDone(destDir, kind)
	}
}

func (s *VietnamService) fetchSegmentWithRetry(ctx context.Context, segURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < vnSegmentRetries; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, segURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0")
		resp, err := s.httpClient().Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		data, rerr := io.ReadAll(io.LimitReader(resp.Body, vnRelayMaxSeg))
		_ = resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 && rerr == nil {
			return data, nil
		}
		if rerr != nil {
			lastErr = rerr
		} else {
			lastErr = fmt.Errorf("status %d", resp.StatusCode)
		}
	}
	return nil, lastErr
}
