package pipeline

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"fomo-radar/internal/config"
	"fomo-radar/internal/ssg"
	"fomo-radar/internal/store"
)

func TestEndToEndMultiDayFixturePipeline(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "radar.db")
	snapDir := filepath.Join(tmp, "editions")
	outDir := filepath.Join(tmp, "dist")
	fixturePath := filepath.Join("..", "..", "testdata", "fixtures_signals.json")

	st, err := store.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	ctx := context.Background()

	// Day 1 discovery
	cfgDay1 := config.Config{
		DBPath:          dbPath,
		SnapshotsDir:    snapDir,
		OutDir:          outDir,
		SiteURL:         "https://example.github.io/fomo-radar",
		BasePath:        "/fomo-radar",
		FixturePath:     fixturePath,
		EditionDate:     "2026-12-01",
		GoatCounterSite: "ygoc95",
	}
	ed1, err := RunDiscovery(ctx, cfgDay1, st)
	if err != nil {
		t.Fatalf("RunDiscovery day 1: %v", err)
	}
	if ed1.EditionNumber != 1 || len(ed1.Topics) < 20 || len(ed1.Topics) > 50 {
		t.Fatalf("unexpected day 1 edition: num=%d topics=%d", ed1.EditionNumber, len(ed1.Topics))
	}
	_ = st.Close()

	// Simulate stateless CI run on Day 2: fresh SQLite hydrated solely from JSON snapshots.
	db2Path := filepath.Join(tmp, "radar-ci-day2.db")
	st2, err := store.OpenSQLite(db2Path)
	if err != nil {
		t.Fatalf("OpenSQLite day 2: %v", err)
	}
	defer st2.Close()

	loaded, err := store.HydrateFromSnapshots(ctx, snapDir, st2)
	if err != nil || loaded != 1 {
		t.Fatalf("HydrateFromSnapshots = (%d, %v), want (1, nil)", loaded, err)
	}

	cfgDay2 := cfgDay1
	cfgDay2.DBPath = db2Path
	cfgDay2.EditionDate = "2026-12-02"

	ed2, err := RunDiscovery(ctx, cfgDay2, st2)
	if err != nil {
		t.Fatalf("RunDiscovery day 2: %v", err)
	}
	if ed2.EditionNumber != 2 || len(ed2.Topics) != len(ed1.Topics) {
		t.Fatalf("unexpected day 2 edition: num=%d topics=%d", ed2.EditionNumber, len(ed2.Topics))
	}

	returningCount := 0
	for _, tp := range ed2.Topics {
		if tp.StatusBadge != "NEW" {
			returningCount++
		}
	}
	if returningCount == 0 {
		t.Fatalf("expected returning badges (DAY 2 / rising) on day 2 fixture re-run")
	}

	editions, err := st2.ListEditions(ctx)
	if err != nil || len(editions) != 2 {
		t.Fatalf("ListEditions = (%d, %v), want 2", len(editions), err)
	}

	if err := ssg.BuildSite(cfgDay2, editions); err != nil {
		t.Fatalf("BuildSite: %v", err)
	}

	for _, rel := range []string{
		"index.html",
		"og.png",
		"favicon.svg",
		"rss.xml",
		filepath.Join("day", "2026-12-01", "index.html"),
		filepath.Join("day", "2026-12-02", "index.html"),
		filepath.Join("archive", "index.html"),
		filepath.Join("api", "today.json"),
	} {
		if _, err := os.Stat(filepath.Join(outDir, rel)); err != nil {
			t.Fatalf("missing multi-day output %s: %v", rel, err)
		}
	}
}
