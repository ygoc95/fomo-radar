package ssg

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fomo-radar/internal/config"
	"fomo-radar/internal/model"
)

func TestBuildSiteSEOOGAndGoatCounter(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "dist")
	cfg := config.Config{
		OutDir:          outDir,
		BasePath:        "/fomo-radar",
		SiteURL:         "https://example.github.io/fomo-radar",
		GoatCounterSite: "ygoc95",
	}

	ed := model.DailyEdition{
		EditionDate:    "2026-12-02",
		EditionNumber:  7,
		SignalsScanned: 240,
		SourcesCount:   5,
		GeneratedAt:    time.Now().UTC(),
		Topics: []model.EditionTopic{
			{
				Rank:         1,
				CanonicalKey: "repo:org/one",
				Slug:         "org-one",
				StatusBadge:  "NEW",
				Title:        "One: Fast Local Engine",
				PrimaryURL:   "https://github.com/org/one",
				Domain:       "github.com",
				Summary:      "Native vector search inside SQLite.",
				SourceCount:  3,
				Evidence: []model.SourceEvidence{
					{Source: "github", DisplayName: "GitHub", URL: "https://github.com/org/one", DiscussionURL: "https://github.com/org/one", MetricLabel: "+2.0k ★"},
					{Source: "reddit", DisplayName: "Reddit", URL: "https://github.com/org/one", DiscussionURL: "https://reddit.com/r/programming/1", MetricLabel: "410↑ · 80c"},
				},
			},
			{
				Rank:         2,
				CanonicalKey: "url:two.dev",
				Slug:         "two-dev",
				StatusBadge:  "DAY 2",
				Title:        "Two: Zero-JS CSS Patterns",
				PrimaryURL:   "https://two.dev",
				Domain:       "two.dev",
				SourceCount:  1,
				Evidence: []model.SourceEvidence{
					{Source: "hackernews", DisplayName: "HN", URL: "https://two.dev", DiscussionURL: "https://news.ycombinator.com/item?id=9", MetricLabel: "220p · 40c"},
				},
			},
		},
	}

	if err := BuildSite(cfg, []model.DailyEdition{ed}); err != nil {
		t.Fatalf("BuildSite failed: %v", err)
	}

	mustExist := []string{
		"index.html",
		"styles.css",
		"favicon.svg",
		"og.png",
		".nojekyll",
		"rss.xml",
		"sitemap.xml",
		"robots.txt",
		filepath.Join("api", "today.json"),
		filepath.Join("day", "2026-12-02", "index.html"),
		filepath.Join("archive", "index.html"),
	}
	for _, rel := range mustExist {
		if _, err := os.Stat(filepath.Join(outDir, rel)); err != nil {
			t.Fatalf("missing generated artifact %s: %v", rel, err)
		}
	}

	ogBytes, err := os.ReadFile(filepath.Join(outDir, "og.png"))
	if err != nil || !bytes.HasPrefix(ogBytes, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("expected valid PNG signature in og.png, err=%v", err)
	}

	if _, err := os.Stat(filepath.Join(outDir, "topic")); !os.IsNotExist(err) {
		t.Fatalf("expected no /topic/ directory to be generated")
	}

	indexBytes, err := os.ReadFile(filepath.Join(outDir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(indexBytes)
	checks := []string{
		`<link rel="canonical" href="https://example.github.io/fomo-radar/" />`,
		`<meta property="og:image" content="https://example.github.io/fomo-radar/og.png" />`,
		`<meta name="twitter:card" content="summary_large_image" />`,
		`<script type="application/ld+json">`,
		`"@type":"ItemList"`,
		`href="https://github.com/org/one"`,
		`href="https://reddit.com/r/programming/1"`,
		`<svg class="src-svg"`,
		`href="/fomo-radar/favicon.svg"`,
		`class="brand-logo"`,
		`href="https://github.com/ygoc95"`,
		`href="https://x.com/not_yigit"`,
		`Software &amp; Tech &middot; Edition #7`,
		`data-goatcounter="https://ygoc95.goatcounter.com/count"`,
		`Cookieless analytics`,
	}
	for _, want := range checks {
		if !strings.Contains(html, want) {
			t.Fatalf("index.html missing %q", want)
		}
	}
	if strings.Contains(html, "Top 20") {
		t.Fatalf("index.html should not contain legacy Top 20 copy")
	}

	dayBytes, err := os.ReadFile(filepath.Join(outDir, "day", "2026-12-02", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dayBytes), `<link rel="canonical" href="https://example.github.io/fomo-radar/" />`) {
		t.Fatalf("expected latest day page canonical to point to root /")
	}

	// Verify GOATCOUNTER_SITE=off disables tracking cleanly (only ld+json script remains).
	offDir := filepath.Join(t.TempDir(), "dist-off")
	cfgOff := cfg
	cfgOff.OutDir = offDir
	cfgOff.GoatCounterSite = "off"
	if err := BuildSite(cfgOff, []model.DailyEdition{ed}); err != nil {
		t.Fatalf("BuildSite off failed: %v", err)
	}
	offBytes, _ := os.ReadFile(filepath.Join(offDir, "index.html"))
	if strings.Contains(string(offBytes), "goatcounter") {
		t.Fatalf("expected no goatcounter references when GoatCounterSite=off")
	}
}
