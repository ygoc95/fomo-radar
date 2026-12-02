package collectors

import (
	"context"
	"net/http"
	"strings"
	"time"

	"fomo-radar/internal/model"
)

// LobstersCollector fetches hottest stories from lobste.rs.
type LobstersCollector struct {
	client *http.Client
}

func NewLobstersCollector() *LobstersCollector {
	return &LobstersCollector{client: newHTTPClient()}
}

func (c *LobstersCollector) Name() string  { return "lobsters" }
func (c *LobstersCollector) Enabled() bool { return true }

type lobstersItem struct {
	ShortID      string   `json:"short_id"`
	Title        string   `json:"title"`
	URL          string   `json:"url"`
	CommentsURL  string   `json:"comments_url"`
	Score        int      `json:"score"`
	CommentCount int      `json:"comment_count"`
	CreatedAt    string   `json:"created_at"`
	Tags         []string `json:"tags"`
	Submitter    string   `json:"submitter_user"`
}

func (c *LobstersCollector) Fetch(ctx context.Context, since time.Time) ([]model.RawSignal, error) {
	var items []lobstersItem
	if err := fetchJSON(ctx, c.client, "https://lobste.rs/hottest.json", nil, &items); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	out := make([]model.RawSignal, 0, len(items))
	for _, it := range items {
		if strings.TrimSpace(it.Title) == "" || it.ShortID == "" {
			continue
		}
		targetURL := strings.TrimSpace(it.URL)
		if targetURL == "" {
			targetURL = it.CommentsURL
		}
		pub, err := time.Parse(time.RFC3339, it.CreatedAt)
		if err != nil {
			pub = now
		}
		out = append(out, model.RawSignal{
			Source:        "lobsters",
			ExternalID:    it.ShortID,
			Title:         strings.TrimSpace(it.Title),
			URL:           targetURL,
			DiscussionURL: it.CommentsURL,
			Author:        it.Submitter,
			Score:         it.Score,
			Comments:      it.CommentCount,
			Tags:          it.Tags,
			PublishedAt:   pub.UTC(),
			FetchedAt:     now,
		})
	}
	return out, nil
}
