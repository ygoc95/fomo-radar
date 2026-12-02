package collectors

import (
	"context"
	"errors"
	"testing"
	"time"

	"fomo-radar/internal/model"
)

func TestParseGitHubTrendingHTML(t *testing.T) {
	sampleHTML := `
	<html><body>
	<article class="Box-row">
		<h2 class="h3 lh-condensed">
			<a href="/tursodatabase/limbo">tursodatabase / limbo</a>
		</h2>
		<p class="col-9 color-fg-muted my-1 pr-4">
			Limbo is a work-in-progress, in-process OLTP database management system, compatible with SQLite.
		</p>
		<div class="f6 color-fg-muted mt-2">
			<span itemprop="programmingLanguage">Rust</span>
			<a href="/tursodatabase/limbo/stargazers">9,842</a>
			<span class="d-inline-block float-sm-right">2,410 stars today</span>
		</div>
	</article>
	</body></html>`

	now := time.Now().UTC()
	sigs := parseGitHubTrendingHTML(sampleHTML, now)
	if len(sigs) != 1 {
		t.Fatalf("expected 1 parsed repo, got %d", len(sigs))
	}
	s := sigs[0]
	if s.ExternalID != "tursodatabase/limbo" || s.Title != "tursodatabase/limbo" {
		t.Fatalf("unexpected repo identity: %+v", s)
	}
	if s.Score != 9842 || s.DailyDelta != 2410 {
		t.Fatalf("unexpected stars: score=%d delta=%d", s.Score, s.DailyDelta)
	}
	if len(s.Tags) != 1 || s.Tags[0] != "Rust" {
		t.Fatalf("unexpected tags: %+v", s.Tags)
	}
	if s.Summary == "" {
		t.Fatalf("expected non-empty summary")
	}
}

func TestBlueskyExternalLinkFilter(t *testing.T) {
	cases := []struct {
		raw  string
		want bool
	}{
		{"https://github.com/obra/superpowers", true},
		{"https://astral.sh/blog/ty-1.0", true},
		{"https://bsky.app/profile/dev.bsky.social/post/123", false},
		{"https://www.bsky.social/about", false},
		{"not-a-url", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := isExternalNonBskyURL(tc.raw); got != tc.want {
			t.Fatalf("isExternalNonBskyURL(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}

func TestHuggingFaceHelpers(t *testing.T) {
	if !isDerivativeQuant("user/Qwen3-Coder-14B-GGUF") || !isDerivativeQuant("org/model-AWQ") || !isDerivativeQuant("org/model-MLX") {
		t.Fatalf("expected derivative quant models to be detected")
	}
	if isDerivativeQuant("Qwen/Qwen3.8-27B") {
		t.Fatalf("flagship model incorrectly flagged as derivative quant")
	}
	if got := formatCompactCount(1530); got != "1.5k" {
		t.Fatalf("formatCompactCount(1530) = %q, want 1.5k", got)
	}
	if got := formatCompactCount(2400000); got != "2.4M" {
		t.Fatalf("formatCompactCount(2400000) = %q, want 2.4M", got)
	}
}

type mockCollector struct {
	name    string
	enabled bool
	sigs    []model.RawSignal
	err     error
}

func (m mockCollector) Name() string  { return m.name }
func (m mockCollector) Enabled() bool { return m.enabled }
func (m mockCollector) Fetch(ctx context.Context, since time.Time) ([]model.RawSignal, error) {
	return m.sigs, m.err
}

func TestFetchAllGracefulDegradation(t *testing.T) {
	cols := []Collector{
		mockCollector{
			name:    "healthy",
			enabled: true,
			sigs:    []model.RawSignal{{Source: "healthy", ExternalID: "1", Title: "Valid Go release"}},
		},
		mockCollector{
			name:    "broken",
			enabled: true,
			err:     errors.New("timeout"),
		},
		mockCollector{
			name:    "disabled",
			enabled: false,
		},
	}

	sigs, stats := FetchAll(context.Background(), cols, time.Now().Add(-24*time.Hour))
	if len(sigs) != 1 || sigs[0].Source != "healthy" {
		t.Fatalf("expected 1 signal from healthy collector, got %+v", sigs)
	}
	if len(stats) != 3 || stats[0].Count != 1 || stats[1].Err == nil || !stats[2].Skipped {
		t.Fatalf("unexpected collector stats: %+v", stats)
	}
}
