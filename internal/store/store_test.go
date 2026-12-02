package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"fomo-radar/internal/model"
)

func TestSQLiteAndSnapshotRoundtrip(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "test.db")
	snapDir := filepath.Join(tmp, "editions")

	st, err := OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}

	ctx := context.Background()
	ed := &model.DailyEdition{
		EditionDate:    "2026-12-01",
		EditionNumber:  1,
		SignalsScanned: 120,
		SourcesCount:   5,
		GeneratedAt:    time.Now().UTC().Truncate(time.Second),
		Topics: []model.EditionTopic{
			{
				Rank:         1,
				CanonicalKey: "repo:org/test",
				Slug:         "org-test",
				StatusBadge:  "NEW",
				Title:        "org/test: Embedded database",
				PrimaryURL:   "https://github.com/org/test",
				Domain:       "github.com",
				Summary:      "Fast embedded SQLite-compatible storage.",
				SourceCount:  2,
				Evidence: []model.SourceEvidence{
					{Source: "github", DisplayName: "GitHub", URL: "https://github.com/org/test", DiscussionURL: "https://github.com/org/test", MetricLabel: "+500 ★"},
				},
			},
		},
	}

	if err := st.SaveEdition(ctx, ed); err != nil {
		t.Fatalf("SaveEdition: %v", err)
	}
	if err := st.SaveEdition(ctx, ed); err != nil {
		t.Fatalf("SaveEdition idempotent: %v", err)
	}
	if err := ExportEditionJSON(snapDir, ed); err != nil {
		t.Fatalf("ExportEditionJSON: %v", err)
	}
	_ = st.Close()

	st2, err := OpenSQLite(filepath.Join(tmp, "fresh.db"))
	if err != nil {
		t.Fatalf("OpenSQLite fresh: %v", err)
	}
	defer st2.Close()

	loaded, err := HydrateFromSnapshots(ctx, snapDir, st2)
	if err != nil || loaded != 1 {
		t.Fatalf("HydrateFromSnapshots = (%d, %v), want (1, nil)", loaded, err)
	}

	hist, err := st2.GetRecentClusterHistory(ctx, "2026-12-02", 7)
	if err != nil {
		t.Fatalf("GetRecentClusterHistory: %v", err)
	}
	if h, ok := hist["repo:org/test"]; !ok || h.DaysSeen != 1 || h.LastRank != 1 {
		t.Fatalf("unexpected history: %+v", hist)
	}
}
