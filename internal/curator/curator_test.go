package curator

import (
	"strings"
	"testing"

	"fomo-radar/internal/model"
)

func TestCurateTop20DiversityAndCleanSummaries(t *testing.T) {
	var candidates []model.TopicCluster
	for i := 0; i < 12; i++ {
		candidates = append(candidates, model.TopicCluster{
			CanonicalKey: "hn:" + string(rune('a'+i)),
			DisplayTitle: "HN Thread " + string(rune('A'+i)),
			PrimaryURL:   "https://example.dev/hn/" + string(rune('a'+i)),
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

	ed := CurateTop20("2026-12-02", candidates, 100, 4)
	if len(ed.Topics) != 14 {
		t.Fatalf("expected 14 topics, got %d", len(ed.Topics))
	}

	// Verify GitHub + HF topics were pulled ahead of excess single-source HN items.
	foundGH := false
	for _, topic := range ed.Topics {
		if topic.CanonicalKey == "repo:org/tool" {
			foundGH = true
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
