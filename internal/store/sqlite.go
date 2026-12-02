package store

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"fomo-radar/internal/model"
)

//go:embed migrations.sql
var migrationsSQL string

// SQLiteStore implements Store backed by modernc.org/sqlite in WAL mode.
type SQLiteStore struct {
	db *sql.DB
}

func OpenSQLite(dbPath string) (*SQLiteStore, error) {
	if dir := filepath.Dir(dbPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("mkdir db dir: %w", err)
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA foreign_keys=ON;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA synchronous=NORMAL;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("exec %s: %w", p, err)
		}
	}

	if _, err := db.Exec(migrationsSQL); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("apply migrations: %w", err)
	}

	return &SQLiteStore{db: db}, nil
}

func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

func (s *SQLiteStore) SaveSignals(ctx context.Context, signals []model.RawSignal) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO raw_signals (
			source, external_id, canonical_key, title, url, discussion_url,
			score, daily_delta, comments, published_at, fetched_at, raw_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(source, external_id) DO UPDATE SET
			canonical_key = excluded.canonical_key,
			title = excluded.title,
			url = excluded.url,
			score = MAX(raw_signals.score, excluded.score),
			daily_delta = MAX(raw_signals.daily_delta, excluded.daily_delta),
			comments = MAX(raw_signals.comments, excluded.comments),
			fetched_at = excluded.fetched_at,
			raw_json = excluded.raw_json
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, sig := range signals {
		raw, _ := json.Marshal(sig)
		if _, err := stmt.ExecContext(ctx,
			sig.Source, sig.ExternalID, sig.CanonicalKey, sig.Title, sig.URL, sig.DiscussionURL,
			sig.Score, sig.DailyDelta, sig.Comments,
			sig.PublishedAt.UTC().Format(time.RFC3339),
			sig.FetchedAt.UTC().Format(time.RFC3339),
			string(raw),
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *SQLiteStore) SaveEdition(ctx context.Context, edition *model.DailyEdition) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM daily_editions WHERE edition_date = ?`, edition.EditionDate); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO daily_editions (
			edition_date, edition_number, signals_scanned, sources_count, generated_at
		) VALUES (?, ?, ?, ?, ?)
	`, edition.EditionDate, edition.EditionNumber,
		edition.SignalsScanned, edition.SourcesCount, edition.GeneratedAt.UTC().Format(time.RFC3339),
	); err != nil {
		return err
	}

	for _, t := range edition.Topics {
		clusterID, err := upsertClusterTx(ctx, tx, t.CanonicalKey, t.Title, edition.EditionDate)
		if err != nil {
			return err
		}
		evJSON, err := json.Marshal(t.Evidence)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO edition_topics (
				edition_date, cluster_id, rank, status_badge, slug, title, primary_url,
				domain, summary, source_count, sources_json
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, edition.EditionDate, clusterID, t.Rank, t.StatusBadge, t.Slug, t.Title, t.PrimaryURL,
			t.Domain, t.Summary, t.SourceCount, string(evJSON),
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func upsertClusterTx(ctx context.Context, tx *sql.Tx, canonKey, title, dateStr string) (int64, error) {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO topic_clusters (canonical_key, display_title, first_seen_date, last_seen_date)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(canonical_key) DO UPDATE SET
			last_seen_date = CASE WHEN excluded.last_seen_date > topic_clusters.last_seen_date THEN excluded.last_seen_date ELSE topic_clusters.last_seen_date END,
			first_seen_date = CASE WHEN excluded.first_seen_date < topic_clusters.first_seen_date THEN excluded.first_seen_date ELSE topic_clusters.first_seen_date END
	`, canonKey, title, dateStr, dateStr); err != nil {
		return 0, err
	}

	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM topic_clusters WHERE canonical_key = ?`, canonKey).Scan(&id)
	return id, err
}

func (s *SQLiteStore) GetEdition(ctx context.Context, editionDate string) (*model.DailyEdition, error) {
	var ed model.DailyEdition
	var genStr string
	err := s.db.QueryRowContext(ctx, `
		SELECT edition_date, edition_number, signals_scanned, sources_count, generated_at
		FROM daily_editions WHERE edition_date = ?
	`, editionDate).Scan(&ed.EditionDate, &ed.EditionNumber, &ed.SignalsScanned, &ed.SourcesCount, &genStr)
	if err != nil {
		return nil, err
	}
	ed.GeneratedAt, _ = time.Parse(time.RFC3339, genStr)

	rows, err := s.db.QueryContext(ctx, `
		SELECT tc.canonical_key, et.rank, et.status_badge, et.slug, et.title, et.primary_url,
		       et.domain, et.summary, et.source_count, et.sources_json
		FROM edition_topics et
		JOIN topic_clusters tc ON tc.id = et.cluster_id
		WHERE et.edition_date = ?
		ORDER BY et.rank ASC
	`, editionDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var t model.EditionTopic
		var evJSON string
		if err := rows.Scan(
			&t.CanonicalKey, &t.Rank, &t.StatusBadge, &t.Slug, &t.Title, &t.PrimaryURL,
			&t.Domain, &t.Summary, &t.SourceCount, &evJSON,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(evJSON), &t.Evidence)
		ed.Topics = append(ed.Topics, t)
	}
	return &ed, rows.Err()
}

func (s *SQLiteStore) ListEditions(ctx context.Context) ([]model.DailyEdition, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT edition_date FROM daily_editions ORDER BY edition_date DESC`)
	if err != nil {
		return nil, err
	}
	var dates []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			rows.Close()
			return nil, err
		}
		dates = append(dates, d)
	}
	rows.Close()

	out := make([]model.DailyEdition, 0, len(dates))
	for _, d := range dates {
		ed, err := s.GetEdition(ctx, d)
		if err != nil {
			return nil, err
		}
		out = append(out, *ed)
	}
	return out, nil
}

func (s *SQLiteStore) GetRecentClusterHistory(ctx context.Context, beforeDate string, lookbackDays int) (map[string]model.ClusterHistory, error) {
	baseDate, err := time.Parse("2006-01-02", beforeDate)
	if err != nil {
		baseDate = time.Now().UTC()
	}
	minDate := baseDate.AddDate(0, 0, -lookbackDays).Format("2006-01-02")

	rows, err := s.db.QueryContext(ctx, `
		SELECT tc.canonical_key, et.edition_date, et.rank
		FROM edition_topics et
		JOIN topic_clusters tc ON tc.id = et.cluster_id
		WHERE et.edition_date < ? AND et.edition_date >= ?
		ORDER BY et.edition_date DESC
	`, beforeDate, minDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	res := make(map[string]model.ClusterHistory)
	for rows.Next() {
		var key, d string
		var rank int
		if err := rows.Scan(&key, &d, &rank); err != nil {
			return nil, err
		}
		h := res[key]
		h.DaysSeen++
		if h.LastDate == "" {
			h.LastDate = d
			h.LastRank = rank
		}
		res[key] = h
	}
	return res, rows.Err()
}

func (s *SQLiteStore) NextEditionNumber(ctx context.Context, editionDate string) (int, error) {
	var existing int
	err := s.db.QueryRowContext(ctx, `SELECT edition_number FROM daily_editions WHERE edition_date = ?`, editionDate).Scan(&existing)
	if err == nil && existing > 0 {
		return existing, nil
	}
	var maxNum sql.NullInt64
	if err := s.db.QueryRowContext(ctx, `SELECT MAX(edition_number) FROM daily_editions WHERE edition_date < ?`, editionDate).Scan(&maxNum); err != nil {
		return 1, err
	}
	if !maxNum.Valid {
		return 1, nil
	}
	return int(maxNum.Int64) + 1, nil
}
