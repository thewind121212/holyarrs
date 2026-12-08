-- Per-user streaming watch progress for the Vietnam tab, persisted across devices and restarts.
CREATE TABLE vietnam_watch_progress (
    user_id      INTEGER NOT NULL DEFAULT 0,
    source       TEXT NOT NULL,
    slug         TEXT NOT NULL,
    server_idx   INTEGER NOT NULL DEFAULT 0,
    episode_idx  INTEGER NOT NULL DEFAULT 0,
    episode_name TEXT NOT NULL DEFAULT '',
    name         TEXT NOT NULL DEFAULT '',
    kind         TEXT NOT NULL DEFAULT 'movie',
    tmdb_id      TEXT NOT NULL DEFAULT '',
    year         INTEGER NOT NULL DEFAULT 0,
    poster       TEXT NOT NULL DEFAULT '',
    position_sec REAL NOT NULL DEFAULT 0,
    duration_sec REAL NOT NULL DEFAULT 0,
    updated_at   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, source, slug, server_idx, episode_idx)
);

CREATE INDEX idx_vietnam_watch_progress_user_updated
    ON vietnam_watch_progress (user_id, updated_at DESC);
