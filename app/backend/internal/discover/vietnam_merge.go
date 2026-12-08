package discover

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	vietnamMergeTimeout = 7 * time.Second
	vietnamPageSize     = 24
	vietnamPoolPages    = 3
)

type vnMergedPool struct {
	items      []VietnamItem
	maxPages   int
	totalItems int
	at         time.Time
}

func (s *VietnamService) fetchMergedCatalog(ctx context.Context, category, query string, year, page int) (VietnamCatalog, error) {
	if query != "" {
		return s.fetchMergedPage(ctx, category, query, year, page)
	}
	pool, err := s.getMergedPool(ctx, category, year)
	if err != nil {
		return VietnamCatalog{}, err
	}
	totalPoolPages := (len(pool.items) + vietnamPageSize - 1) / vietnamPageSize
	if totalPoolPages < 1 {
		totalPoolPages = 1
	}
	// Serve clean 24-card pages sorted strictly by year descending from the merged pool.
	if page <= totalPoolPages {
		start := (page - 1) * vietnamPageSize
		end := start + vietnamPageSize
		if start > len(pool.items) {
			start = len(pool.items)
		}
		if end > len(pool.items) {
			end = len(pool.items)
		}
		slice := make([]VietnamItem, end-start)
		copy(slice, pool.items[start:end])
		totalPages := totalPoolPages
		if pool.maxPages > totalPages {
			totalPages = pool.maxPages
		}
		totalItems := pool.totalItems
		if len(pool.items) > totalItems {
			totalItems = len(pool.items)
		}
		return VietnamCatalog{
			Source:     vietnamSourceAuto,
			Category:   category,
			Page:       page,
			TotalPages: totalPages,
			TotalItems: totalItems,
			Items:      slice,
		}, nil
	}
	// Beyond the cached top pool, continue paging upstream cleanly sorted by year descending.
	return s.fetchMergedPage(ctx, category, "", year, page)
}

func (s *VietnamService) getMergedPool(ctx context.Context, category string, year int) (vnMergedPool, error) {
	key := fmt.Sprintf("pool|%s|%d", category, year)
	s.mu.Lock()
	if s.poolCache != nil {
		if hit, ok := s.poolCache[key]; ok && time.Since(hit.at) < vietnamCatalogTTL {
			s.mu.Unlock()
			return hit, nil
		}
	}
	s.mu.Unlock()

	mctx, cancel := context.WithTimeout(ctx, vietnamMergeTimeout)
	defer cancel()

	type job struct {
		priority int
		fn       func(context.Context) (VietnamCatalog, error)
	}

	var jobs []job
	if category == "movies" {
		// Fetch top pages of theater releases + movies across all sources so newest years are complete on page 1.
		for p := 1; p <= vietnamPoolPages; p++ {
			pg := p
			jobs = append(jobs,
				job{priority: 0, fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchKKPhimCatalog(c, "theater", "", year, pg) }},
				job{priority: 1, fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchKKPhimCatalog(c, "movies", "", year, pg) }},
				job{priority: 2, fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchVSMovCatalog(c, "movies", "", year, pg) }},
				job{priority: 3, fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchNguonCCatalog(c, "movies", "", year, pg) }},
			)
		}
	} else if category == "classics" {
		// KKPhim oldest-first pages 1..4 cover Vietnamese classics from 1959 through 2009.
		for p := 1; p <= 4; p++ {
			pg := p
			jobs = append(jobs,
				job{priority: 0, fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchKKPhimCatalog(c, "classics", "", year, pg) }},
			)
		}
		for p := 1; p <= 2; p++ {
			pg := p
			jobs = append(jobs,
				job{priority: 1, fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchVSMovCatalog(c, "all", "", year, pg) }},
				job{priority: 2, fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchNguonCCatalog(c, "all", "", year, pg) }},
			)
		}
		jobs = append(jobs, job{
			priority: 3,
			fn: func(c context.Context) (VietnamCatalog, error) {
				extra := s.fetchClassicSupplemental(c)
				return VietnamCatalog{Source: vietnamSourceClassic, Category: "classics", Page: 1, TotalPages: 1, TotalItems: len(extra), Items: extra}, nil
			},
		})
	} else {
		for p := 1; p <= vietnamPoolPages; p++ {
			pg := p
			jobs = append(jobs,
				job{priority: 0, fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchKKPhimCatalog(c, category, "", year, pg) }},
				job{priority: 1, fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchVSMovCatalog(c, category, "", year, pg) }},
				job{priority: 2, fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchNguonCCatalog(c, category, "", year, pg) }},
			)
		}
	}

	type rankedResult struct {
		priority int
		cat      VietnamCatalog
		err      error
	}
	results := make([]rankedResult, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		go func(idx int, jb job) {
			defer wg.Done()
			c, e := jb.fn(mctx)
			results[idx] = rankedResult{priority: jb.priority, cat: c, err: e}
		}(i, j)
	}
	wg.Wait()

	// Process higher-priority sources first so KKPhim Theater / Movies own deduplicated slugs.
	sort.SliceStable(results, func(i, j int) bool {
		return results[i].priority < results[j].priority
	})

	items, maxPages, totalItems, okCount, firstErr := vnMergeCatalogResults(func(yield func(VietnamCatalog, error, int)) {
		for _, r := range results {
			yield(r.cat, r.err, r.priority)
		}
	})
	if okCount == 0 {
		return vnMergedPool{}, firstErr
	}
	if maxYear := vnClassicCutoff(category); maxYear > 0 {
		filtered := make([]VietnamItem, 0, len(items))
		for _, it := range items {
			if it.Year > 0 && it.Year < maxYear {
				filtered = append(filtered, it)
			}
		}
		items = filtered
		totalItems = len(items)
		maxPages = (len(items) + vietnamPageSize - 1) / vietnamPageSize
		if maxPages < 1 {
			maxPages = 1
		}
	}

	pool := vnMergedPool{
		items:      items,
		maxPages:   maxPages,
		totalItems: totalItems,
		at:         time.Now(),
	}
	s.mu.Lock()
	if s.poolCache == nil {
		s.poolCache = map[string]vnMergedPool{}
	}
	if len(s.poolCache) > 32 {
		clear(s.poolCache)
	}
	s.poolCache[key] = pool
	s.mu.Unlock()
	return pool, nil
}

func (s *VietnamService) fetchMergedPage(ctx context.Context, category, query string, year, page int) (VietnamCatalog, error) {
	mctx, cancel := context.WithTimeout(ctx, vietnamMergeTimeout)
	defer cancel()

	type job struct {
		priority int
		fn       func(context.Context) (VietnamCatalog, error)
	}
	var jobs []job
	if query == "" && category == "movies" {
		jobs = []job{
			{priority: 0, fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchKKPhimCatalog(c, "theater", "", year, page) }},
			{priority: 1, fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchKKPhimCatalog(c, "movies", "", year, page) }},
			{priority: 2, fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchVSMovCatalog(c, "movies", "", year, page) }},
			{priority: 3, fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchNguonCCatalog(c, "movies", "", year, page) }},
		}
	} else {
		jobs = []job{
			{priority: 0, fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchKKPhimCatalog(c, category, query, year, page) }},
			{priority: 1, fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchVSMovCatalog(c, category, query, year, page) }},
			{priority: 2, fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchNguonCCatalog(c, category, query, year, page) }},
		}
	}

	type rankedResult struct {
		priority int
		cat      VietnamCatalog
		err      error
	}
	results := make([]rankedResult, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		go func(idx int, jb job) {
			defer wg.Done()
			c, e := jb.fn(mctx)
			results[idx] = rankedResult{priority: jb.priority, cat: c, err: e}
		}(i, j)
	}
	wg.Wait()

	items, maxPages, totalItems, okCount, firstErr := vnMergeCatalogResults(func(yield func(VietnamCatalog, error, int)) {
		for _, r := range results {
			yield(r.cat, r.err, r.priority)
		}
	})
	if okCount == 0 {
		return VietnamCatalog{}, firstErr
	}
	if len(items) > totalItems {
		totalItems = len(items)
	}
	return VietnamCatalog{
		Source:     vietnamSourceAuto,
		Category:   category,
		Query:      query,
		Page:       page,
		TotalPages: maxPages,
		TotalItems: totalItems,
		Items:      items,
	}, nil
}

type vnScoredItem struct {
	item     VietnamItem
	priority int
}

func vnMergeCatalogResults(iter func(yield func(VietnamCatalog, error, int))) ([]VietnamItem, int, int, int, error) {
	var (
		okCount    int
		firstErr   error
		maxPages   = 1
		totalItems int
		merged     []vnScoredItem
		bySlug     = map[string]int{}
		byNameYear = map[string]int{}
	)

	iter(func(cat VietnamCatalog, err error, priority int) {
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return
		}
		okCount++
		if cat.TotalPages > maxPages {
			maxPages = cat.TotalPages
		}
		if cat.TotalItems > totalItems {
			totalItems = cat.TotalItems
		}
		for _, it := range cat.Items {
			sk := strings.ToLower(strings.TrimSpace(it.Slug))
			nk := vnNormTitleKey(it.Name, it.Year)
			existing := -1
			if idx, ok := bySlug[sk]; ok {
				existing = idx
			} else if nk != "" {
				if idx, ok := byNameYear[nk]; ok {
					existing = idx
				}
			}
			if existing >= 0 {
				vnBackfillItem(&merged[existing].item, it)
				if priority < merged[existing].priority {
					merged[existing].priority = priority
				}
				continue
			}
			idx := len(merged)
			merged = append(merged, vnScoredItem{item: it, priority: priority})
			if sk != "" {
				bySlug[sk] = idx
			}
			if nk != "" {
				byNameYear[nk] = idx
			}
		}
	})

	// Sort strictly by release year descending; within the same year prefer theater/KKPhim hits and TMDB-linked titles.
	sort.SliceStable(merged, func(i, j int) bool {
		yi, yj := merged[i].item.Year, merged[j].item.Year
		if yi != yj {
			return yi > yj
		}
		if merged[i].priority != merged[j].priority {
			return merged[i].priority < merged[j].priority
		}
		ti := merged[i].item.TMDBID != ""
		tj := merged[j].item.TMDBID != ""
		if ti != tj {
			return ti
		}
		return false
	})

	out := make([]VietnamItem, len(merged))
	for i := range merged {
		out[i] = merged[i].item
	}
	return out, maxPages, totalItems, okCount, firstErr
}

func (s *VietnamService) fetchMergedDetail(ctx context.Context, preferredSource, slug string) (VietnamDetail, error) {
	mctx, cancel := context.WithTimeout(ctx, vietnamMergeTimeout)
	defer cancel()

	type srcJob struct {
		name  string
		label string
		fn    func(context.Context) (VietnamDetail, error)
	}
	order := []srcJob{
		{name: vietnamSourceKKPhim, label: "KKPhim", fn: func(c context.Context) (VietnamDetail, error) { return s.fetchKKPhimDetail(c, slug) }},
		{name: vietnamSourceVSMov, label: "VSMOV", fn: func(c context.Context) (VietnamDetail, error) { return s.fetchVSMovDetail(c, slug) }},
		{name: vietnamSourceNguonC, label: "NguonC", fn: func(c context.Context) (VietnamDetail, error) { return s.fetchNguonCDetail(c, slug) }},
	}

	type res struct {
		det VietnamDetail
		err error
	}
	out := make([]res, len(order))
	var wg sync.WaitGroup
	for i, j := range order {
		wg.Add(1)
		go func(idx int, fn func(context.Context) (VietnamDetail, error)) {
			defer wg.Done()
			d, e := fn(mctx)
			out[idx] = res{det: d, err: e}
		}(i, j.fn)
	}
	wg.Wait()

	primaryIdx := -1
	for i, j := range order {
		if j.name == preferredSource && out[i].err == nil {
			primaryIdx = i
			break
		}
	}
	if primaryIdx < 0 {
		for i := range order {
			if out[i].err == nil {
				primaryIdx = i
				break
			}
		}
	}
	if primaryIdx < 0 {
		if seedDet, ok := s.vnLookupClassicSeedDetail(slug); ok {
			return seedDet, nil
		}
		for i := range order {
			if out[i].err != nil {
				return VietnamDetail{}, out[i].err
			}
		}
		return VietnamDetail{}, nil
	}

	merged := out[primaryIdx].det
	for i := range order {
		if i == primaryIdx || out[i].err != nil {
			continue
		}
		vnBackfillDetail(&merged, out[i].det)
	}

	playableSources := 0
	for i := range order {
		if out[i].err == nil && vnDetailHasPlayable(out[i].det) {
			playableSources++
		}
	}

	var servers []VietnamServer
	for i := range order {
		if out[i].err != nil {
			continue
		}
		label := order[i].label
		for _, srv := range out[i].det.Servers {
			if !vnServerHasPlayable(srv) {
				continue
			}
			cp := srv
			if playableSources > 1 {
				cp.Name = vnLabelServer(srv.Name, label)
			}
			servers = append(servers, cp)
		}
	}
	if len(servers) == 0 {
		servers = merged.Servers
	}
	merged.Servers = servers
	if len(merged.ExternalLinks) == 0 {
		merged.ExternalLinks = vnLookupClassicSeedLinks(slug)
	}
	return merged, nil
}

func vnDetailHasPlayable(d VietnamDetail) bool {
	for _, srv := range d.Servers {
		if vnServerHasPlayable(srv) {
			return true
		}
	}
	return false
}

func vnServerHasPlayable(srv VietnamServer) bool {
	for _, ep := range srv.Episodes {
		if ep.HasStream && (ep.m3u8URL != "" || ep.embedURL != "") {
			return true
		}
	}
	return false
}

func vnLabelServer(name, sourceLabel string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return sourceLabel
	}
	if strings.Contains(strings.ToLower(name), strings.ToLower(sourceLabel)) {
		return name
	}
	return name + " · " + sourceLabel
}

func vnClassicCutoff(category string) int {
	switch category {
	case "classics":
		return 2010
	case "classics2000":
		return 2000
	default:
		return 0
	}
}

func vnNormTitleKey(name string, year int) string {
	n := strings.ToLower(strings.TrimSpace(vietnamSpaceRe.ReplaceAllString(name, " ")))
	if n == "" {
		return ""
	}
	if year > 0 {
		return n + "|" + strconv.Itoa(year)
	}
	return n
}

func vnBackfillItem(dst *VietnamItem, src VietnamItem) {
	if dst.TMDBID == "" {
		dst.TMDBID = src.TMDBID
	}
	if dst.Poster == "" {
		dst.Poster = src.Poster
	}
	if dst.Backdrop == "" {
		dst.Backdrop = src.Backdrop
	}
	if dst.Year == 0 {
		dst.Year = src.Year
	}
	if dst.Quality == "" {
		dst.Quality = src.Quality
	}
	if dst.Language == "" {
		dst.Language = src.Language
	}
	if dst.Duration == "" {
		dst.Duration = src.Duration
	}
	if dst.Rating == 0 {
		dst.Rating = src.Rating
	}
}

func vnBackfillDetail(dst *VietnamDetail, src VietnamDetail) {
	vnBackfillItem(&dst.VietnamItem, src.VietnamItem)
	if dst.Description == "" {
		dst.Description = src.Description
	}
	if len(dst.Genres) == 0 {
		dst.Genres = src.Genres
	}
	if len(dst.Countries) == 0 {
		dst.Countries = src.Countries
	}
	if len(dst.Actors) == 0 {
		dst.Actors = src.Actors
	}
	if len(dst.Directors) == 0 {
		dst.Directors = src.Directors
	}
}
