package discover

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"
)

const vietnamMergeTimeout = 7 * time.Second

func (s *VietnamService) fetchMergedCatalog(ctx context.Context, category, query string, year, page int) (VietnamCatalog, error) {
	mctx, cancel := context.WithTimeout(ctx, vietnamMergeTimeout)
	defer cancel()

	type job struct {
		fn func(context.Context) (VietnamCatalog, error)
	}

	var jobs []job
	if query == "" && category == "movies" {
		// Merge Vietnamese theater releases and movies across all sources, prioritizing theater hits first.
		jobs = []job{
			{fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchKKPhimCatalog(c, "theater", "", year, page) }},
			{fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchKKPhimCatalog(c, "movies", "", year, page) }},
			{fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchVSMovCatalog(c, "movies", "", year, page) }},
			{fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchNguonCCatalog(c, "movies", "", year, page) }},
		}
	} else {
		jobs = []job{
			{fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchKKPhimCatalog(c, category, query, year, page) }},
			{fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchVSMovCatalog(c, category, query, year, page) }},
			{fn: func(c context.Context) (VietnamCatalog, error) { return s.fetchNguonCCatalog(c, category, query, year, page) }},
		}
	}

	type result struct {
		cat VietnamCatalog
		err error
	}
	results := make([]result, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		go func(idx int, fn func(context.Context) (VietnamCatalog, error)) {
			defer wg.Done()
			c, e := fn(mctx)
			results[idx] = result{cat: c, err: e}
		}(i, j.fn)
	}
	wg.Wait()

	var (
		okCount    int
		firstErr   error
		maxPages   = 1
		totalItems int
		merged     []VietnamItem
		bySlug     = map[string]int{}
		byNameYear = map[string]int{}
	)

	for _, r := range results {
		if r.err != nil {
			if firstErr == nil {
				firstErr = r.err
			}
			continue
		}
		okCount++
		if r.cat.TotalPages > maxPages {
			maxPages = r.cat.TotalPages
		}
		if r.cat.TotalItems > totalItems {
			totalItems = r.cat.TotalItems
		}
		for _, it := range r.cat.Items {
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
				vnBackfillItem(&merged[existing], it)
				continue
			}
			idx := len(merged)
			merged = append(merged, it)
			if sk != "" {
				bySlug[sk] = idx
			}
			if nk != "" {
				byNameYear[nk] = idx
			}
		}
	}

	if okCount == 0 {
		return VietnamCatalog{}, firstErr
	}
	if len(merged) > totalItems {
		totalItems = len(merged)
	}
	return VietnamCatalog{
		Source:     vietnamSourceAuto,
		Category:   category,
		Query:      query,
		Page:       page,
		TotalPages: maxPages,
		TotalItems: totalItems,
		Items:      merged,
	}, nil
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

	// Pick the primary detail: preferred source first, then KKPhim > VSMOV > NguonC.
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
		for i := range order {
			if out[i].err != nil {
				return VietnamDetail{}, out[i].err
			}
		}
		return VietnamDetail{}, nil
	}

	merged := out[primaryIdx].det
	// Backfill missing metadata from other sources.
	for i := range order {
		if i == primaryIdx || out[i].err != nil {
			continue
		}
		vnBackfillDetail(&merged, out[i].det)
	}

	// Count how many sources have playable servers so we only add source tags when merging multiple.
	playableSources := 0
	for i := range order {
		if out[i].err == nil && vnDetailHasPlayable(out[i].det) {
			playableSources++
		}
	}

	var servers []VietnamServer
	addFrom := func(idx int) {
		if out[idx].err != nil {
			return
		}
		label := order[idx].label
		for _, srv := range out[idx].det.Servers {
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

	// Always put KKPhim direct HLS servers first, then VSMOV, then NguonC.
	for i := range order {
		addFrom(i)
	}
	if len(servers) == 0 {
		servers = merged.Servers
	}
	merged.Servers = servers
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
