package collectors

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"fomo-radar/internal/model"
)

// HackerNewsCollector queries Algolia's HN Search API for front-page and fast-rising stories.
type HackerNewsCollector struct {
	client *http.Client
}

func NewHackerNewsCollector() *HackerNewsCollector {
	return &HackerNewsCollector{client: newHTTPClient()}
}

func (c *HackerNewsCollector) Name() string  { return "hackernews" }
func (c *HackerNewsCollector) Enabled() bool { return true }

type algoliaHNResponse struct {
	Hits []struct {
		ObjectID    string   `json:"objectID"`
		Title       string   `json:"title"`
		URL         string   `json:"url"`
		Author      string   `json:"author"`
		Points      int      `json:"points"`
		NumComments int      `json:"num_comments"`
		CreatedAtI  int64    `json:"created_at_i"`
		StoryText   string   `json:"story_text"`
		Tags        []string `json:"_tags"`
	} `json:"hits"`
}

func (c *HackerNewsCollector) Fetch(ctx context.Context, since time.Time) ([]model.RawSignal, error) {
	now := time.Now().UTC()
	cutoff := since.Unix()
	if cutoff <= 0 {
		cutoff = now.Add(-36 * time.Hour).Unix()
	}

	endpoints := []string{
		"https://hn.algolia.com/api/v1/search?tags=front_page&hitsPerPage=60",
		fmt.Sprintf("https://hn.algolia.com/api/v1/search_by_date?tags=story&numericFilters=points%%3E35,created_at_i%%3E%d&hitsPerPage=60", cutoff),
	}

	seen := make(map[string]model.RawSignal)
	var lastErr error
	succeeded := 0

	for _, ep := range endpoints {
		var resp algoliaHNResponse
		if err := fetchJSON(ctx, c.client, ep, nil, &resp); err != nil {
			lastErr = err
			continue
		}
		succeeded++
		for _, h := range resp.Hits {
			if strings.TrimSpace(h.Title) == "" || h.ObjectID == "" {
				continue
			}
			discURL := "https://news.ycombinator.com/item?id=" + h.ObjectID
			targetURL := strings.TrimSpace(h.URL)
			if targetURL == "" {
				targetURL = discURL
			}
			pub := time.Unix(h.CreatedAtI, 0).UTC()
			if h.CreatedAtI == 0 {
				pub = now
			}
			sig := model.RawSignal{
				Source:        "hackernews",
				ExternalID:    h.ObjectID,
				Title:         strings.TrimSpace(h.Title),
				URL:           targetURL,
				DiscussionURL: discURL,
				Summary:       strings.TrimSpace(h.StoryText),
				Author:        h.Author,
				Score:         h.Points,
				Comments:      h.NumComments,
				Tags:          h.Tags,
				PublishedAt:   pub,
				FetchedAt:     now,
			}
			if prev, ok := seen[h.ObjectID]; !ok || sig.Score > prev.Score {
				seen[h.ObjectID] = sig
			}
		}
	}

	if succeeded == 0 && lastErr != nil {
		return nil, lastErr
	}

	out := make([]model.RawSignal, 0, len(seen))
	for _, s := range seen {
		out = append(out, s)
	}
	return out, nil
}
