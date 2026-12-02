package pipeline

import (
	"testing"
	"time"

	"fomo-radar/internal/model"
)

func TestScoreClustersFairnessAndLifecycle(t *testing.T) {
	now := time.Now().UTC()

	// Build two peer groups: GitHub top repo (0 comments) vs HN top story (high comments).
	clusters := []model.TopicCluster{
		{
			CanonicalKey: "repo:top/github",
			DisplayTitle: "top/github",
			Sources:      []string{"github"},
			SourceCount:  1,
			NewestAt:     now.Add(-2 * time.Hour),
			Signals: []model.RawSignal{
				{Source: "github", ExternalID: "top/github", Score: 12000, DailyDelta: 2400, PublishedAt: now.Add(-2 * time.Hour)},
			},
		},
		{
			CanonicalKey: "repo:low/github",
			DisplayTitle: "low/github",
			Sources:      []string{"github"},
			SourceCount:  1,
			NewestAt:     now.Add(-20 * time.Hour),
			Signals: []model.RawSignal{
				{Source: "github", ExternalID: "low/github", Score: 100, DailyDelta: 20, PublishedAt: now.Add(-20 * time.Hour)},
			},
		},
		{
			CanonicalKey: "url:top-hn",
			DisplayTitle: "Top HN Story",
			Sources:      []string{"hackernews"},
			SourceCount:  1,
			NewestAt:     now.Add(-2 * time.Hour),
			Signals: []model.RawSignal{
				{Source: "hackernews", ExternalID: "hn-top", Score: 900, Comments: 400, PublishedAt: now.Add(-2 * time.Hour)},
			},
		},
		{
			CanonicalKey: "url:low-hn",
			DisplayTitle: "Low HN Story",
			Sources:      []string{"hackernews"},
			SourceCount:  1,
			NewestAt:     now.Add(-20 * time.Hour),
			Signals: []model.RawSignal{
				{Source: "hackernews", ExternalID: "hn-low", Score: 25, Comments: 3, PublishedAt: now.Add(-20 * time.Hour)},
			},
		},
		{
			CanonicalKey: "repo:decayed/day3",
			DisplayTitle: "decayed/day3",
			Sources:      []string{"github"},
			SourceCount:  1,
			NewestAt:     now.Add(-2 * time.Hour),
			Signals: []model.RawSignal{
				{Source: "github", ExternalID: "decayed/day3", Score: 8000, DailyDelta: 1200, PublishedAt: now.Add(-2 * time.Hour)},
			},
		},
		{
			CanonicalKey: "url:rising-day2",
			DisplayTitle: "Rising Day 2 Story",
			Sources:      []string{"hackernews"},
			SourceCount:  1,
			NewestAt:     now.Add(-2 * time.Hour),
			Signals: []model.RawSignal{
				{Source: "hackernews", ExternalID: "hn-rising", Score: 600, Comments: 180, PublishedAt: now.Add(-2 * time.Hour)},
			},
		},
	}

	history := map[string]model.ClusterHistory{
		"repo:decayed/day3": {DaysSeen: 2, LastRank: 2, LastDate: "2026-12-01"},
		"url:rising-day2":   {DaysSeen: 1, LastRank: 18, LastDate: "2026-12-01"},
	}

	scored := ScoreClusters(clusters, history, now, 10)
	byKey := map[string]model.TopicCluster{}
	for _, c := range scored {
		byKey[c.CanonicalKey] = c
	}

	// Top GitHub and Top HN should both land on equal high percentile footing.
	if byKey["repo:top/github"].FOMOScore != byKey["url:top-hn"].FOMOScore {
		t.Fatalf("expected top GitHub (%d) and top HN (%d) to normalize equally",
			byKey["repo:top/github"].FOMOScore, byKey["url:top-hn"].FOMOScore)
	}
	if byKey["repo:decayed/day3"].StatusBadge != "DAY 3" {
		t.Fatalf("expected DAY 3 badge, got %q", byKey["repo:decayed/day3"].StatusBadge)
	}
	if byKey["repo:decayed/day3"].FOMOScore >= byKey["repo:top/github"].FOMOScore {
		t.Fatalf("expected DAY 3 decay penalty to rank below fresh NEW peer")
	}
	if byKey["url:rising-day2"].StatusBadge == "NEW" {
		t.Fatalf("expected returning topic not to be marked NEW, got %q", byKey["url:rising-day2"].StatusBadge)
	}

	// Distinct platform pair must outscore closely overlapping HN+Lobsters pair.
	if computeCrossSourceBonus([]string{"github", "hackernews"}) <= computeCrossSourceBonus([]string{"hackernews", "lobsters"}) {
		t.Fatalf("expected github+hackernews bonus > hackernews+lobsters bonus")
	}
}
