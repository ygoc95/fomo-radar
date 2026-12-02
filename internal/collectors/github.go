package collectors

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"fomo-radar/internal/model"
)

// GitHubCollector combines GitHub Daily Trending HTML with newly created fast-rising repos
// from GitHub Search API so GitHub is strongly represented every day.
type GitHubCollector struct {
	client *http.Client
	token  string
}

func NewGitHubCollector(token string) *GitHubCollector {
	return &GitHubCollector{
		client: newHTTPClient(),
		token:  strings.TrimSpace(token),
	}
}

func (c *GitHubCollector) Name() string  { return "github" }
func (c *GitHubCollector) Enabled() bool { return true }

var nonDigitsRe = regexp.MustCompile(`[^\d]`)

func (c *GitHubCollector) Fetch(ctx context.Context, since time.Time) ([]model.RawSignal, error) {
	byRepo := make(map[string]model.RawSignal)
	var order []string
	var lastErr error
	succeeded := 0

	if body, err := fetchText(ctx, c.client, "https://github.com/trending?since=daily", map[string]string{
		"Accept": "text/html,application/xhtml+xml",
	}); err != nil {
		lastErr = err
	} else {
		parsed := parseGitHubTrendingHTML(body, time.Now().UTC())
		if len(parsed) > 0 {
			succeeded++
			for _, sig := range parsed {
				key := strings.ToLower(sig.ExternalID)
				if _, ok := byRepo[key]; !ok {
					order = append(order, key)
					byRepo[key] = sig
				}
			}
		}
	}

	if searchSigs, err := c.fetchSearchFastRising(ctx); err != nil {
		lastErr = err
	} else if len(searchSigs) > 0 {
		succeeded++
		for _, sig := range searchSigs {
			key := strings.ToLower(sig.ExternalID)
			if existing, ok := byRepo[key]; ok {
				// Keep trending's exact DailyDelta and enrich any missing summary/tags.
				if existing.Summary == "" && sig.Summary != "" {
					existing.Summary = sig.Summary
				}
				if len(existing.Tags) == 0 && len(sig.Tags) > 0 {
					existing.Tags = sig.Tags
				}
				byRepo[key] = existing
			} else {
				order = append(order, key)
				byRepo[key] = sig
			}
		}
	}

	if succeeded == 0 && lastErr != nil {
		return nil, lastErr
	}

	out := make([]model.RawSignal, 0, len(order))
	for _, k := range order {
		out = append(out, byRepo[k])
	}
	return out, nil
}

func parseGitHubTrendingHTML(rawHTML string, now time.Time) []model.RawSignal {
	doc, err := html.Parse(strings.NewReader(rawHTML))
	if err != nil {
		return nil
	}

	var out []model.RawSignal
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "article" && hasClass(n, "Box-row") {
			if sig, ok := extractTrendingArticle(n, now); ok {
				out = append(out, sig)
			}
			return
		}
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			walk(ch)
		}
	}
	walk(doc)
	return out
}

func extractTrendingArticle(article *html.Node, now time.Time) (model.RawSignal, bool) {
	var repoPath, desc, lang string
	var totalStars, todayStars int

	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "h2":
				if a := findFirstTag(n, "a"); a != nil {
					href := strings.TrimSpace(getAttr(a, "href"))
					href = strings.Trim(href, "/")
					parts := strings.Split(href, "/")
					if len(parts) == 2 && parts[0] != "" && parts[1] != "" {
						repoPath = parts[0] + "/" + parts[1]
					}
				}
			case "p":
				if desc == "" {
					desc = cleanWhitespace(nodeText(n))
				}
			case "span":
				if getAttr(n, "itemprop") == "programmingLanguage" {
					lang = cleanWhitespace(nodeText(n))
				} else if hasClass(n, "d-inline-block") && strings.Contains(strings.ToLower(nodeText(n)), "stars today") {
					todayStars = parseIntLoose(nodeText(n))
				}
			case "a":
				href := getAttr(n, "href")
				if strings.HasSuffix(href, "/stargazers") {
					totalStars = parseIntLoose(nodeText(n))
				}
			}
		}
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			walk(ch)
		}
	}
	walk(article)

	if repoPath == "" {
		return model.RawSignal{}, false
	}

	var tags []string
	if lang != "" {
		tags = append(tags, lang)
	}

	return model.RawSignal{
		Source:        "github",
		ExternalID:    repoPath,
		Title:         repoPath,
		URL:           "https://github.com/" + repoPath,
		DiscussionURL: "https://github.com/" + repoPath,
		Summary:       desc,
		Score:         totalStars,
		DailyDelta:    todayStars,
		Tags:          tags,
		PublishedAt:   now,
		FetchedAt:     now,
	}, true
}

func (c *GitHubCollector) fetchSearchFastRising(ctx context.Context) ([]model.RawSignal, error) {
	now := time.Now().UTC()
	createdAfter := now.AddDate(0, 0, -7).Format("2006-01-02")
	u := fmt.Sprintf("https://api.github.com/search/repositories?q=created:>%s&sort=stars&order=desc&per_page=20", createdAfter)

	headers := map[string]string{
		"Accept": "application/vnd.github+json",
	}
	if c.token != "" {
		headers["Authorization"] = "Bearer " + c.token
	}

	var resp struct {
		Items []struct {
			FullName        string   `json:"full_name"`
			HTMLURL         string   `json:"html_url"`
			Description     string   `json:"description"`
			Language        string   `json:"language"`
			StargazersCount int      `json:"stargazers_count"`
			OpenIssuesCount int      `json:"open_issues_count"`
			Topics          []string `json:"topics"`
			CreatedAt       string   `json:"created_at"`
		} `json:"items"`
	}
	if err := fetchJSON(ctx, c.client, u, headers, &resp); err != nil {
		return nil, err
	}

	out := make([]model.RawSignal, 0, len(resp.Items))
	for _, item := range resp.Items {
		pub, err := time.Parse(time.RFC3339, item.CreatedAt)
		if err != nil {
			pub = now
		}
		ageDays := int(now.Sub(pub).Hours()/24) + 1
		if ageDays < 1 {
			ageDays = 1
		}
		tags := append([]string{}, item.Topics...)
		if item.Language != "" {
			tags = append(tags, item.Language)
		}
		out = append(out, model.RawSignal{
			Source:        "github",
			ExternalID:    item.FullName,
			Title:         item.FullName,
			URL:           item.HTMLURL,
			DiscussionURL: item.HTMLURL,
			Summary:       item.Description,
			Score:         item.StargazersCount,
			DailyDelta:    item.StargazersCount / ageDays,
			Comments:      item.OpenIssuesCount,
			Tags:          tags,
			PublishedAt:   pub,
			FetchedAt:     now,
		})
	}
	return out, nil
}

func hasClass(n *html.Node, target string) bool {
	for _, a := range n.Attr {
		if a.Key == "class" {
			for _, cls := range strings.Fields(a.Val) {
				if cls == target {
					return true
				}
			}
		}
	}
	return false
}

func getAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func findFirstTag(n *html.Node, tag string) *html.Node {
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		if ch.Type == html.ElementNode && ch.Data == tag {
			return ch
		}
		if res := findFirstTag(ch, tag); res != nil {
			return res
		}
	}
	return nil
}

func nodeText(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var sb strings.Builder
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		sb.WriteString(nodeText(ch))
	}
	return sb.String()
}

func cleanWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func parseIntLoose(s string) int {
	digits := nonDigitsRe.ReplaceAllString(s, "")
	if digits == "" {
		return 0
	}
	v, _ := strconv.Atoi(digits)
	return v
}
