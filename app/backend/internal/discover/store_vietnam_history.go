package discover

import (
	"context"
	"database/sql"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// VietnamHistoryRow is one saved watch position for a Vietnam streaming title/episode.
type VietnamHistoryRow struct {
	Source      string  `json:"source"`
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	Kind        string  `json:"kind"`
	TMDBID      string  `json:"tmdb_id,omitempty"`
	Year        int     `json:"year,omitempty"`
	Poster      string  `json:"poster,omitempty"`
	ServerIdx   int     `json:"server_idx"`
	EpisodeIdx  int     `json:"episode_idx"`
	EpisodeName string  `json:"episode_name"`
	Time        float64 `json:"time"`
	Duration    float64 `json:"duration"`
	UpdatedAt   int64   `json:"updated_at"`
}

// readVietnamHistory returns the most recently watched episode per title for a user.
func readVietnamHistory(ctx context.Context, db database.Lister, userID int64, limit int) ([]VietnamHistoryRow, error) {
	if limit <= 0 || limit > 60 {
		limit = 24
	}
	rows, err := db.QueryContext(ctx, `
		WITH ranked AS (
			SELECT source, slug, name, kind, tmdb_id, year, poster,
			       server_idx, episode_idx, episode_name, position_sec, duration_sec, updated_at,
			       row_number() OVER (PARTITION BY source, slug ORDER BY updated_at DESC) AS rn
			FROM vietnam_watch_progress
			WHERE user_id = ?
		)
		SELECT source, slug, name, kind, tmdb_id, year, poster,
		       server_idx, episode_idx, episode_name, position_sec, duration_sec, updated_at
		FROM ranked
		WHERE rn = 1
		ORDER BY updated_at DESC
		LIMIT ?`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VietnamHistoryRow{}
	for rows.Next() {
		var r VietnamHistoryRow
		if err := rows.Scan(
			&r.Source, &r.Slug, &r.Name, &r.Kind, &r.TMDBID, &r.Year, &r.Poster,
			&r.ServerIdx, &r.EpisodeIdx, &r.EpisodeName, &r.Time, &r.Duration, &r.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// readVietnamTitleProgress returns every saved episode progress row for one title.
func readVietnamTitleProgress(ctx context.Context, db database.Lister, userID int64, source, slug string) ([]VietnamHistoryRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT source, slug, name, kind, tmdb_id, year, poster,
		       server_idx, episode_idx, episode_name, position_sec, duration_sec, updated_at
		FROM vietnam_watch_progress
		WHERE user_id = ? AND source = ? AND slug = ?
		ORDER BY updated_at DESC`, userID, source, slug)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VietnamHistoryRow{}
	for rows.Next() {
		var r VietnamHistoryRow
		if err := rows.Scan(
			&r.Source, &r.Slug, &r.Name, &r.Kind, &r.TMDBID, &r.Year, &r.Poster,
			&r.ServerIdx, &r.EpisodeIdx, &r.EpisodeName, &r.Time, &r.Duration, &r.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// upsertVietnamHistory saves or updates a user's watch progress for one episode.
func upsertVietnamHistory(ctx context.Context, s *database.Store, userID int64, r VietnamHistoryRow) (VietnamHistoryRow, error) {
	if r.UpdatedAt <= 0 {
		r.UpdatedAt = time.Now().UnixMilli()
	}
	if r.Kind == "" {
		r.Kind = "movie"
	}
	if r.Time < 0 {
		r.Time = 0
	}
	if r.Duration < 0 {
		r.Duration = 0
	}
	err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO vietnam_watch_progress (
				user_id, source, slug, server_idx, episode_idx, episode_name,
				name, kind, tmdb_id, year, poster, position_sec, duration_sec, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (user_id, source, slug, server_idx, episode_idx) DO UPDATE SET
				episode_name = excluded.episode_name,
				name         = CASE WHEN excluded.name != '' THEN excluded.name ELSE vietnam_watch_progress.name END,
				kind         = CASE WHEN excluded.kind != '' THEN excluded.kind ELSE vietnam_watch_progress.kind END,
				tmdb_id      = CASE WHEN excluded.tmdb_id != '' THEN excluded.tmdb_id ELSE vietnam_watch_progress.tmdb_id END,
				year         = CASE WHEN excluded.year > 0 THEN excluded.year ELSE vietnam_watch_progress.year END,
				poster       = CASE WHEN excluded.poster != '' THEN excluded.poster ELSE vietnam_watch_progress.poster END,
				position_sec = excluded.position_sec,
				duration_sec = CASE WHEN excluded.duration_sec > 0 THEN excluded.duration_sec ELSE vietnam_watch_progress.duration_sec END,
				updated_at   = excluded.updated_at`,
			userID, r.Source, r.Slug, r.ServerIdx, r.EpisodeIdx, r.EpisodeName,
			r.Name, r.Kind, r.TMDBID, r.Year, r.Poster, r.Time, r.Duration, r.UpdatedAt)
		return err
	})
	return r, err
}

// deleteVietnamHistory removes all watch progress for one title for a user.
func deleteVietnamHistory(ctx context.Context, s *database.Store, userID int64, source, slug string) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			DELETE FROM vietnam_watch_progress
			WHERE user_id = ? AND source = ? AND slug = ?`, userID, source, slug)
		return err
	})
}
