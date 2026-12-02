package collectors

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"fomo-radar/internal/model"
)

// HuggingFaceCollector fetches daily trending papers and flagship trending models from HuggingFace.
type HuggingFaceCollector struct {
	client *http.Client
}

func NewHuggingFaceCollector() *HuggingFaceCollector {
	return &HuggingFaceCollector{client: newHTTPClient()}
}

func (c *HuggingFaceCollector) Name() string  { return "huggingface" }
func (c *HuggingFaceCollector) Enabled() bool { return true }

type hfDailyPaper struct {
	PublishedAt string `json:"publishedAt"`
	Title       string `json:"title"`
	NumComments int    `json:"numComments"`
	Paper       struct {
		ID      string `json:"id"`
		Title   string `json:"title"`
		Summary string `json:"summary"`
		Upvotes int    `json:"upvotes"`
	} `json:"paper"`
}

type hfModel struct {
	ID            string   `json:"id"`
	Likes         int      `json:"likes"`
	Downloads     int      `json:"downloads"`
	TrendingScore float64  `json:"trendingScore"`
	PipelineTag   string   `json:"pipeline_tag"`
	Tags          []string `json:"tags"`
	CreatedAt     string   `json:"createdAt"`
}

func (c *HuggingFaceCollector) Fetch(ctx context.Context, since time.Time) ([]model.RawSignal, error) {
	now := time.Now().UTC()
	var out []model.RawSignal
	var lastErr error
	succeeded := 0

	var papers []hfDailyPaper
	if err := fetchJSON(ctx, c.client, "https://huggingface.co/api/daily_papers", nil, &papers); err != nil {
		lastErr = err
	} else {
		succeeded++
		for i, p := range papers {
			if i >= 20 {
				break
			}
			id := strings.TrimSpace(p.Paper.ID)
			title := strings.TrimSpace(p.Paper.Title)
			if title == "" {
				title = strings.TrimSpace(p.Title)
			}
			if id == "" || title == "" {
				continue
			}
			pub := now
			if p.PublishedAt != "" {
				if parsed, err := time.Parse(time.RFC3339, p.PublishedAt); err == nil {
					pub = parsed.UTC()
				}
			}
			summary := strings.TrimSpace(p.Paper.Summary)
			if len(summary) > 320 {
				summary = summary[:320]
			}
			out = append(out, model.RawSignal{
				Source:        "huggingface",
				ExternalID:    "paper:" + id,
				Title:         title,
				URL:           "https://arxiv.org/abs/" + id,
				DiscussionURL: "https://huggingface.co/papers/" + id,
				Summary:       summary,
				Score:         p.Paper.Upvotes,
				DailyDelta:    p.Paper.Upvotes,
				Comments:      p.NumComments,
				Tags:          []string{"paper", "ai"},
				PublishedAt:   pub,
				FetchedAt:     now,
			})
		}
	}

	var models []hfModel
	if err := fetchJSON(ctx, c.client, "https://huggingface.co/api/models?sort=trendingScore&direction=-1&limit=30", nil, &models); err != nil {
		lastErr = err
	} else {
		succeeded++
		for _, m := range models {
			id := strings.TrimSpace(m.ID)
			if id == "" {
				continue
			}
			if isDerivativeQuant(id) && m.Likes < 300 {
				continue
			}
			pub := now
			if m.CreatedAt != "" {
				if parsed, err := time.Parse(time.RFC3339, m.CreatedAt); err == nil {
					pub = parsed.UTC()
				}
			}
			tags := []string{"model", "ai"}
			if m.PipelineTag != "" {
				tags = append(tags, m.PipelineTag)
			}
			score := m.Likes
			if int(m.TrendingScore) > score {
				score = int(m.TrendingScore)
			}
			kind := strings.ReplaceAll(nonEmptyOr(m.PipelineTag, "open-weights"), "-", " ")
			summary := fmt.Sprintf("Open-weights %s model on HuggingFace (%s likes, %s downloads).",
				kind, formatCompactCount(m.Likes), formatCompactCount(m.Downloads))

			out = append(out, model.RawSignal{
				Source:        "huggingface",
				ExternalID:    "model:" + id,
				Title:         id,
				URL:           "https://huggingface.co/" + id,
				DiscussionURL: "https://huggingface.co/" + id,
				Summary:       summary,
				Score:         score,
				DailyDelta:    int(m.TrendingScore),
				Tags:          tags,
				PublishedAt:   pub,
				FetchedAt:     now,
			})
		}
	}

	if succeeded == 0 && lastErr != nil {
		return nil, lastErr
	}
	return out, nil
}

func isDerivativeQuant(id string) bool {
	upper := strings.ToUpper(id)
	for _, suf := range []string{"-GGUF", "-AWQ", "-EXL2", "-MLX", "-FP8", "-GPTQ"} {
		if strings.Contains(upper, suf) {
			return true
		}
	}
	return false
}

func formatCompactCount(n int) string {
	switch {
	case n >= 1000000:
		return fmt.Sprintf("%.1fM", float64(n)/1000000.0)
	case n >= 1000:
		return fmt.Sprintf("%.1fk", float64(n)/1000.0)
	default:
		return fmt.Sprintf("%d", n)
	}
}

func nonEmptyOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}
