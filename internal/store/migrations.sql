CREATE TABLE IF NOT EXISTS raw_signals (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    source TEXT NOT NULL,
    external_id TEXT NOT NULL,
    canonical_key TEXT NOT NULL,
    title TEXT NOT NULL,
    url TEXT NOT NULL,
    discussion_url TEXT,
    score INTEGER NOT NULL DEFAULT 0,
    daily_delta INTEGER NOT NULL DEFAULT 0,
    comments INTEGER NOT NULL DEFAULT 0,
    published_at DATETIME NOT NULL,
    fetched_at DATETIME NOT NULL,
    raw_json TEXT NOT NULL,
    UNIQUE(source, external_id)
);

CREATE INDEX IF NOT EXISTS idx_raw_signals_canon ON raw_signals(canonical_key);

CREATE TABLE IF NOT EXISTS topic_clusters (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    canonical_key TEXT NOT NULL UNIQUE,
    display_title TEXT NOT NULL,
    first_seen_date TEXT NOT NULL,
    last_seen_date TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS daily_editions (
    edition_date TEXT PRIMARY KEY,
    edition_number INTEGER NOT NULL,
    signals_scanned INTEGER NOT NULL,
    sources_count INTEGER NOT NULL,
    generated_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS edition_topics (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    edition_date TEXT NOT NULL REFERENCES daily_editions(edition_date) ON DELETE CASCADE,
    cluster_id INTEGER NOT NULL REFERENCES topic_clusters(id),
    rank INTEGER NOT NULL,
    status_badge TEXT NOT NULL,
    slug TEXT NOT NULL,
    title TEXT NOT NULL,
    primary_url TEXT NOT NULL,
    domain TEXT NOT NULL,
    summary TEXT NOT NULL DEFAULT '',
    source_count INTEGER NOT NULL,
    sources_json TEXT NOT NULL,
    UNIQUE(edition_date, rank),
    UNIQUE(edition_date, slug)
);

CREATE INDEX IF NOT EXISTS idx_edition_topics_date ON edition_topics(edition_date, rank);
