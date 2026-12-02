package collectors

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"fomo-radar/internal/model"
)

const redditUserAgent = "fomo-radar/1.0 (by /u/fomoradar)"

// RedditCollector fetches daily top posts via Reddit's official free OAuth API (oauth.reddit.com).
type RedditCollector struct {
	client       *http.Client
	clientID     string
	clientSecret string
	tokenURL     string
	apiBaseURL   string
	subreddits   []string
}

func NewRedditCollector(clientID, clientSecret string) *RedditCollector {
	return &RedditCollector{
		client:       newHTTPClient(),
		clientID:     strings.TrimSpace(clientID),
		clientSecret: strings.TrimSpace(clientSecret),
		tokenURL:     "https://www.reddit.com/api/v1/access_token",
		apiBaseURL:   "https://oauth.reddit.com",
		subreddits: []string{
			"LocalLLaMA",
			"programming",
			"ExperiencedDevs",
			"MachineLearning",
			"golang",
			"webdev",
		},
	}
}

func (c *RedditCollector) Name() string { return "reddit" }

// Enabled returns true only when free Reddit OAuth credentials are provided,
// avoiding noisy 403/429 blocks on unauthenticated datacenter/local requests.
func (c *RedditCollector) Enabled() bool {
	return c.clientID != "" && c.clientSecret != ""
}

type redditListing struct {
	Data struct {
		Children []struct {
			Data struct {
				ID          string  `json:"id"`
				Subreddit   string  `json:"subreddit"`
				Title       string  `json:"title"`
				URL         string  `json:"url"`
				Permalink   string  `json:"permalink"`
				Selftext    string  `json:"selftext"`
				Author      string  `json:"author"`
				Score       int     `json:"score"`
				NumComments int     `json:"num_comments"`
				CreatedUTC  float64 `json:"created_utc"`
				Stickied    bool    `json:"stickied"`
			} `json:"data"`
		} `json:"children"`
	} `json:"data"`
}

func (c *RedditCollector) Fetch(ctx context.Context, since time.Time) ([]model.RawSignal, error) {
	token, err := c.fetchAppToken(ctx)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	var out []model.RawSignal
	var lastErr error
	succeeded := 0

	headers := map[string]string{
		"User-Agent":    redditUserAgent,
		"Authorization": "Bearer " + token,
	}

	for i, sub := range c.subreddits {
		if i > 0 {
			select {
			case <-ctx.Done():
				return out, ctx.Err()
			case <-time.After(250 * time.Millisecond):
			}
		}

		u := fmt.Sprintf("%s/r/%s/top?t=day&limit=25&raw_json=1", strings.TrimRight(c.apiBaseURL, "/"), sub)
		var resp redditListing
		if err := fetchJSON(ctx, c.client, u, headers, &resp); err != nil {
			lastErr = err
			continue
		}
		succeeded++

		for _, child := range resp.Data.Children {
			p := child.Data
			if p.Stickied || strings.TrimSpace(p.Title) == "" {
				continue
			}
			discURL := "https://www.reddit.com" + p.Permalink
			targetURL := strings.TrimSpace(p.URL)
			if targetURL == "" || strings.HasPrefix(targetURL, "/") {
				targetURL = discURL
			}
			pub := now
			if p.CreatedUTC > 0 {
				pub = time.Unix(int64(p.CreatedUTC), 0).UTC()
			}
			summary := strings.TrimSpace(p.Selftext)
			if len(summary) > 360 {
				summary = summary[:360]
			}
			out = append(out, model.RawSignal{
				Source:        "reddit",
				ExternalID:    p.ID,
				Title:         strings.TrimSpace(p.Title),
				URL:           targetURL,
				DiscussionURL: discURL,
				Summary:       summary,
				Author:        p.Author,
				Score:         p.Score,
				Comments:      p.NumComments,
				Tags:          []string{"r/" + p.Subreddit},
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

func (c *RedditCollector) fetchAppToken(ctx context.Context) (string, error) {
	form := url.Values{}
	form.Set("grant_type", "client_credentials")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(c.clientID, c.clientSecret)
	req.Header.Set("User-Agent", redditUserAgent)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("reddit oauth HTTP %d: %s", resp.StatusCode, truncateErrSnippet(body))
	}

	var tok struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := json.Unmarshal(body, &tok); err != nil {
		return "", err
	}
	if tok.AccessToken == "" {
		return "", fmt.Errorf("reddit oauth empty access_token (%s)", tok.Error)
	}
	return tok.AccessToken, nil
}
