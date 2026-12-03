package curator

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"fomo-radar/internal/model"
)

var nonSlugRe = regexp.MustCompile(`[^a-z0-9]+`)

const (
	// DefaultTopicLimit is the target number of topics per daily edition.
	DefaultTopicLimit = 50
	// DefaultMaxPerSingleSource prevents any single platform from dominating the curated list.
	DefaultMaxPerSingleSource = 15
)

// CurateTop50 deterministically selects a diverse, clean Top 50 DailyEdition with zero LLM/API calls.
func CurateTop50(editionDate string, candidates []model.TopicCluster, scannedCount, sourcesCount int) *model.DailyEdition {
	selected := selectDiverseCandidates(candidates, DefaultTopicLimit, DefaultMaxPerSingleSource)
	usedSlugs := make(map[string]bool)

	topics := make([]model.EditionTopic, 0, len(selected))
	for i, c := range selected {
		summary := cleanSummaryExcerpt(c.Summary, 150)
		// Never repeat the exact same text if DisplayTitle already includes the summary.
		if summary != "" {
			prefix := strings.TrimSuffix(summary, "...")
			if len(prefix) >= 20 && strings.Contains(strings.ToLower(c.DisplayTitle), strings.ToLower(prefix)) {
				summary = ""
			}
		}

		topics = append(topics, model.EditionTopic{
			Rank:         i + 1,
			CanonicalKey: c.CanonicalKey,
			Slug:         uniqueSlug(c.DisplayTitle, usedSlugs),
			StatusBadge:  c.StatusBadge,
			Title:        c.DisplayTitle,
			PrimaryURL:   c.PrimaryURL,
			Domain:       extractHost(c.PrimaryURL),
			Summary:      summary,
			SourceCount:  c.SourceCount,
			Evidence:     c.Evidence,
		})
	}

	return &model.DailyEdition{
		EditionDate:    editionDate,
		SignalsScanned: scannedCount,
		SourcesCount:   sourcesCount,
		GeneratedAt:    time.Now().UTC(),
		Topics:         topics,
	}
}

func selectDiverseCandidates(candidates []model.TopicCluster, limit int, maxPerSingleSource int) []model.TopicCluster {
	singleCounts := make(map[string]int)
	picked := make([]model.TopicCluster, 0, limit)
	var deferred []model.TopicCluster

	for _, c := range candidates {
		if len(picked) >= limit {
			break
		}
		if c.SourceCount >= 2 {
			picked = append(picked, c)
			continue
		}
		src := ""
		if len(c.Sources) > 0 {
			src = c.Sources[0]
		}
		if singleCounts[src] < maxPerSingleSource {
			singleCounts[src]++
			picked = append(picked, c)
		} else {
			deferred = append(deferred, c)
		}
	}

	for _, c := range deferred {
		if len(picked) >= limit {
			break
		}
		picked = append(picked, c)
	}
	return picked
}

func cleanSummaryExcerpt(raw string, maxLen int) string {
	s := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	if len(s) < 15 {
		return ""
	}
	if len(s) <= maxLen {
		return s
	}
	// Prefer ending cleanly at a sentence boundary if one appears in the second half.
	if idx := strings.LastIndex(s[:maxLen], ". "); idx >= maxLen/2 {
		return strings.TrimSpace(s[:idx+1])
	}
	cut := s[:maxLen]
	if idx := strings.LastIndex(cut, " "); idx > maxLen/2 {
		cut = cut[:idx]
	}
	return strings.TrimRight(cut, ",;:- ") + "..."
}

func uniqueSlug(title string, used map[string]bool) string {
	base := strings.ToLower(title)
	base = nonSlugRe.ReplaceAllString(base, "-")
	base = strings.Trim(base, "-")
	if len(base) > 54 {
		base = strings.TrimRight(base[:54], "-")
	}
	if base == "" {
		base = "topic"
	}
	slug := base
	n := 2
	for used[slug] {
		slug = fmt.Sprintf("%s-%d", base, n)
		n++
	}
	used[slug] = true
	return slug
}

func extractHost(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(u.Host, "www."))
}
