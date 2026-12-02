package pipeline

import (
	"testing"
	"time"

	"fomo-radar/internal/model"
)

func TestCanonicalizeAndEnglishCleaning(t *testing.T) {
	cases := []struct {
		raw     string
		wantKey string
		wantURL string
	}{
		{
			raw:     "https://www.github.com/TursoDatabase/limbo/tree/main?utm_source=hn",
			wantKey: "repo:tursodatabase/limbo",
			wantURL: "https://github.com/tursodatabase/limbo",
		},
		{
			raw:     "https://arxiv.org/pdf/2511.19842v2",
			wantKey: "arxiv:2511.19842",
			wantURL: "https://arxiv.org/abs/2511.19842",
		},
		{
			raw:     "https://www.youtube.com/watch?v=YZGHp5j-UgY",
			wantKey: "yt:YZGHp5j-UgY",
			wantURL: "https://youtube.com/watch?v=YZGHp5j-UgY",
		},
		{
			raw:     "https://youtu.be/00KJ8h5QXcE",
			wantKey: "yt:00KJ8h5QXcE",
			wantURL: "https://youtube.com/watch?v=00KJ8h5QXcE",
		},
	}

	for _, tc := range cases {
		gotURL, gotKey := CanonicalizeURL(tc.raw)
		if gotKey != tc.wantKey || gotURL != tc.wantURL {
			t.Fatalf("CanonicalizeURL(%q) = (%q, %q), want (%q, %q)", tc.raw, gotURL, gotKey, tc.wantURL, tc.wantKey)
		}
	}

	bilingual := "AutoClip | The open-source OpusClip alternative — local-first AI clipping & MCP server. 一个链接，一键出片。开源 AI 视频剪辑工具"
	trimmed := CleanSummary(bilingual)
	if trimmed != "AutoClip | The open-source OpusClip alternative — local-first AI clipping & MCP server" {
		t.Fatalf("unexpected bilingual trim: %q", trimmed)
	}

	if IsMostlyEnglish("一个完全中文的项目介绍") {
		t.Fatalf("expected purely non-Latin string to fail IsMostlyEnglish")
	}
}

func TestReferencedEntityMergingAndTechGate(t *testing.T) {
	now := time.Now().UTC()
	raw := []model.RawSignal{
		{
			Source:        "hackernews",
			ExternalID:    "hn-ergo",
			Title:         "Amazon Ergo: A fast, cost-effective open-weights model",
			URL:           "https://www.aboutamazon.com/amazon-ergo",
			DiscussionURL: "https://news.ycombinator.com/item?id=50718402",
			Summary:       `<a href="https://huggingface.co/Amazon-FMR/Ergo">https://huggingface.co/Amazon-FMR/Ergo</a>`,
			Score:         1530,
			Comments:      603,
			PublishedAt:   now.Add(-4 * time.Hour),
		},
		{
			Source:        "huggingface",
			ExternalID:    "model:Amazon-FMR/Ergo",
			Title:         "Amazon-FMR/Ergo",
			URL:           "https://huggingface.co/Amazon-FMR/Ergo",
			DiscussionURL: "https://huggingface.co/Amazon-FMR/Ergo",
			Summary:       "Open-weights text generation model on HuggingFace (233 likes, 4.1k downloads).",
			Score:         233,
			DailyDelta:    233,
			PublishedAt:   now.Add(-5 * time.Hour),
		},
		{
			Source:      "hackernews",
			ExternalID:  "hn-obit",
			Title:       "Warren Buffett has died",
			URL:         "https://www.cnbc.com/2026/12/01/warren-buffett-dies-at-age-96.html",
			Score:       1896,
			Comments:    716,
			PublishedAt: now.Add(-2 * time.Hour),
		},
		{
			Source:      "github",
			ExternalID:  "non/en",
			Title:       "纯中文项目标题测试",
			URL:         "https://github.com/non/en",
			Score:       500,
			DailyDelta:  100,
			PublishedAt: now.Add(-2 * time.Hour),
		},
	}

	norm := NormalizeAndFilter(raw)
	if len(norm) != 2 {
		t.Fatalf("expected 2 clean English tech signals (HN + HF), got %d: %+v", len(norm), norm)
	}

	clusters := ClusterSignals(norm)
	if len(clusters) != 1 {
		t.Fatalf("expected HN + HF Amazon-FMR/Ergo to merge into 1 cluster via referenced entity URL, got %d", len(clusters))
	}
	if clusters[0].SourceCount != 2 || clusters[0].CanonicalKey != "hf:amazon-fmr/ergo" {
		t.Fatalf("unexpected merged cluster: count=%d key=%s", clusters[0].SourceCount, clusters[0].CanonicalKey)
	}
	if clusters[0].DisplayTitle != "Amazon Ergo: A fast, cost-effective open-weights model" {
		t.Fatalf("expected editorial HN title preferred, got %q", clusters[0].DisplayTitle)
	}
	if clusters[0].Summary != "Open-weights text generation model on HuggingFace (233 likes, 4.1k downloads)." {
		t.Fatalf("expected HF summary preserved after stripping HN URL summary, got %q", clusters[0].Summary)
	}
}
