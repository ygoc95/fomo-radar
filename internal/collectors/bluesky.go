package collectors

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"fomo-radar/internal/model"
)

// BlueskyCollector queries public AppView developer feeds and keeps only posts sharing external dev links.
type BlueskyCollector struct {
	client   *http.Client
	feedURIs []string
}

func NewBlueskyCollector() *BlueskyCollector {
	return &BlueskyCollector{
		client: newHTTPClient(),
		feedURIs: []string{
			"at://did:plc:vpkhqolt662uhesyj6nxm7ys/app.bsky.feed.generator/devfeed",
			"at://did:plc:fxipo3ogt5nrxjddervd4hxa/app.bsky.feed.generator/dev-trending",
			"at://did:plc:oajtgotfvqpq6mnja4q7bcd2/app.bsky.feed.generator/aidevtools",
		},
	}
}

func (c *BlueskyCollector) Name() string  { return "bluesky" }
func (c *BlueskyCollector) Enabled() bool { return true }

var urlInTextRe = regexp.MustCompile(`https?://[^\s\)\]]+`)

type bskyFeedResponse struct {
	Feed []struct {
		Post bskyPost `json:"post"`
	} `json:"feed"`
}

type bskyPost struct {
	URI    string `json:"uri"`
	Author struct {
		Handle string `json:"handle"`
	} `json:"author"`
	Record struct {
		Text      string `json:"text"`
		CreatedAt string `json:"createdAt"`
	} `json:"record"`
	Embed struct {
		External *struct {
			URI         string `json:"uri"`
			Title       string `json:"title"`
			Description string `json:"description"`
		} `json:"external"`
	} `json:"embed"`
	ReplyCount  int `json:"replyCount"`
	RepostCount int `json:"repostCount"`
	LikeCount   int `json:"likeCount"`
}

func (c *BlueskyCollector) Fetch(ctx context.Context, since time.Time) ([]model.RawSignal, error) {
	now := time.Now().UTC()
	seen := make(map[string]model.RawSignal)
	var lastErr error
	succeeded := 0

	for _, feedURI := range c.feedURIs {
		ep := "https://public.api.bsky.app/xrpc/app.bsky.feed.getFeed?feed=" + url.QueryEscape(feedURI) + "&limit=30"
		var resp bskyFeedResponse
		if err := fetchJSON(ctx, c.client, ep, nil, &resp); err != nil {
			lastErr = err
			continue
		}
		succeeded++

		for _, item := range resp.Feed {
			p := item.Post
			eng := p.LikeCount + p.RepostCount*2
			if eng < 12 {
				continue
			}

			extID := p.URI
			postURL := bskyPostWebURL(p.Author.Handle, p.URI)

			// Require a real external URL (not a self-link to bsky.app) to skip personal chatter.
			targetURL := ""
			title := ""
			summary := ""

			if p.Embed.External != nil && isExternalNonBskyURL(p.Embed.External.URI) {
				targetURL = strings.TrimSpace(p.Embed.External.URI)
				title = strings.TrimSpace(p.Embed.External.Title)
				summary = strings.TrimSpace(p.Embed.External.Description)
			}
			if targetURL == "" {
				for _, match := range urlInTextRe.FindAllString(p.Record.Text, -1) {
					cand := strings.TrimRight(match, ".,;:!?")
					if isExternalNonBskyURL(cand) {
						targetURL = cand
						break
					}
				}
			}
			if targetURL == "" {
				continue
			}

			if title == "" {
				title = summarizeFirstLine(p.Record.Text, 110)
			}
			if title == "" || strings.HasPrefix(strings.ToLower(title), "http") {
				continue
			}

			if summary == "" {
				postLine := summarizeFirstLine(p.Record.Text, 180)
				if !strings.EqualFold(postLine, title) && !strings.Contains(strings.ToLower(postLine), strings.ToLower(title)) {
					summary = postLine
				}
			}

			pub := now
			if p.Record.CreatedAt != "" {
				if parsed, err := time.Parse(time.RFC3339, p.Record.CreatedAt); err == nil {
					pub = parsed.UTC()
				}
			}
			seen[extID] = model.RawSignal{
				Source:        "bluesky",
				ExternalID:    extID,
				Title:         title,
				URL:           targetURL,
				DiscussionURL: postURL,
				Summary:       summary,
				Author:        p.Author.Handle,
				Score:         eng,
				Comments:      p.ReplyCount,
				PublishedAt:   pub,
				FetchedAt:     now,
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

func isExternalNonBskyURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return false
	}
	h := strings.ToLower(strings.TrimPrefix(u.Host, "www."))
	return h != "bsky.app" && h != "bsky.social"
}

func bskyPostWebURL(handle, uri string) string {
	parts := strings.Split(uri, "/")
	rkey := parts[len(parts)-1]
	if handle == "" || rkey == "" {
		return "https://bsky.app"
	}
	return "https://bsky.app/profile/" + handle + "/post/" + rkey
}

func summarizeFirstLine(s string, maxLen int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= maxLen {
		return s
	}
	return strings.TrimSpace(s[:maxLen]) + "..."
}
