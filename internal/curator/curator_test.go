package curator

import (
	"fmt"
	"strings"
	"testing"

	"fomo-radar/internal/model"
)

func TestCurateTop50DiversityAndCleanSummaries(t *testing.T) {
	var candidates []model.TopicCluster
	for i := 0; i < 20; i++ {
		candidates = append(candidates, model.TopicCluster{
			CanonicalKey: fmt.Sprintf("hn:%02d", i),
			DisplayTitle: fmt.Sprintf("HN Thread %02d", i),
			PrimaryURL:   fmt.Sprintf("https://example.dev/hn/%02d", i),
			StatusBadge:  "NEW",
			Sources:      []string{"hackernews"},
			SourceCount:  1,
			Evidence: []model.SourceEvidence{
				{Source: "hackernews", DisplayName: "HN", URL: "https://example.dev", DiscussionURL: "https://news.ycombinator.com", MetricLabel: "200p · 40c"},
			},
		})
	}
	candidates = append(candidates,
		model.TopicCluster{
			CanonicalKey: "repo:org/tool",
			DisplayTitle: "org/tool",
			PrimaryURL:   "https://github.com/org/tool",
			Summary:      "Fast embedded vector search engine in Rust with zero external dependencies.",
			StatusBadge:  "NEW",
			Sources:      []string{"github"},
			SourceCount:  1,
			Evidence: []model.SourceEvidence{
				{Source: "github", DisplayName: "GitHub", URL: "https://github.com/org/tool", DiscussionURL: "https://github.com/org/tool", MetricLabel: "+1.2k ★"},
			},
		},
		model.TopicCluster{
			CanonicalKey: "hf:qwen/qwen3-coder",
			DisplayTitle: "Qwen/Qwen3-Coder",
			PrimaryURL:   "https://huggingface.co/Qwen/Qwen3-Coder",
			Summary:      "Open-weights text generation model on HuggingFace (920 likes, 12.4k downloads).",
			StatusBadge:  "NEW",
			Sources:      []string{"huggingface"},
			SourceCount:  1,
			Evidence: []model.SourceEvidence{
				{Source: "huggingface", DisplayName: "HF", URL: "https://huggingface.co/Qwen/Qwen3-Coder", DiscussionURL: "https://huggingface.co/Qwen/Qwen3-Coder", MetricLabel: "920 likes"},
			},
		},
	)

	ed := CurateTop50("2026-12-02", candidates, 100, 4)
	if len(ed.Topics) != 22 {
		t.Fatalf("expected 22 topics, got %d", len(ed.Topics))
	}

	// Verify GitHub + HF topics were pulled ahead of excess single-source HN items (after cap of 15).
	foundGH := false
	for _, topic := range ed.Topics {
		if topic.CanonicalKey == "repo:org/tool" {
			foundGH = true
			if topic.Rank > DefaultMaxPerSingleSource+2 {
				t.Fatalf("expected repo:org/tool to be pulled ahead of deferred HN items, got rank %d", topic.Rank)
			}
			if topic.Domain != "github.com" {
				t.Fatalf("expected domain github.com, got %q", topic.Domain)
			}
			if !strings.Contains(topic.Summary, "Fast embedded vector search engine") {
				t.Fatalf("expected clean summary, got %q", topic.Summary)
			}
		}
	}
	if !foundGH {
		t.Fatalf("expected repo:org/tool in curated list")
	}
}

func TestCurateTop50CapsAtFifty(t *testing.T) {
	sources := []string{"hackernews", "github", "lobsters", "huggingface", "bluesky"}
	var candidates []model.TopicCluster
	for i := 0; i < 65; i++ {
		src := sources[i%len(sources)]
		candidates = append(candidates, model.TopicCluster{
			CanonicalKey: fmt.Sprintf("%s:%02d", src, i),
			DisplayTitle: fmt.Sprintf("Topic %02d", i),
			PrimaryURL:   fmt.Sprintf("https://example.dev/topic/%02d", i),
			StatusBadge:  "NEW",
			Sources:      []string{src},
			SourceCount:  1,
		})
	}

	ed := CurateTop50("2026-12-03", candidates, 200, 5)
	if len(ed.Topics) != 50 {
		t.Fatalf("expected 50 curated topics, got %d", len(ed.Topics))
	}
	if ed.Topics[0].Rank != 1 || ed.Topics[49].Rank != 50 {
		t.Fatalf("unexpected rank bounds: first=%d last=%d", ed.Topics[0].Rank, ed.Topics[49].Rank)
	}
}
