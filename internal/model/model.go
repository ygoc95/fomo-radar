package model

import "time"

// RawSignal represents a single normalized or collected item from any platform.
type RawSignal struct {
	Source        string    `json:"source"`
	ExternalID    string    `json:"external_id"`
	CanonicalKey  string    `json:"canonical_key,omitempty"`
	CanonicalURL  string    `json:"canonical_url,omitempty"`
	Title         string    `json:"title"`
	URL           string    `json:"url"`
	DiscussionURL string    `json:"discussion_url,omitempty"`
	Summary       string    `json:"summary,omitempty"`
	Author        string    `json:"author,omitempty"`
	Score         int       `json:"score"`
	DailyDelta    int       `json:"daily_delta"`
	Comments      int       `json:"comments"`
	Tags          []string  `json:"tags,omitempty"`
	PublishedAt   time.Time `json:"published_at"`
	FetchedAt     time.Time `json:"fetched_at"`
}

// SourceEvidence records how a specific platform contributed to a topic.
type SourceEvidence struct {
	Source        string `json:"source"`
	DisplayName   string `json:"display_name"`
	URL           string `json:"url"`
	DiscussionURL string `json:"discussion_url,omitempty"`
	MetricLabel   string `json:"metric_label"`
	Score         int    `json:"score"`
	DailyDelta    int    `json:"daily_delta"`
	Comments      int    `json:"comments"`
}

// TopicCluster groups deduplicated signals pointing to the same release, repo, paper, or thread.
type TopicCluster struct {
	CanonicalKey string           `json:"canonical_key"`
	DisplayTitle string           `json:"display_title"`
	PrimaryURL   string           `json:"primary_url"`
	Summary      string           `json:"summary,omitempty"`
	Tags         []string         `json:"tags,omitempty"`
	Signals      []RawSignal      `json:"signals"`
	Sources      []string         `json:"sources"`
	Evidence     []SourceEvidence `json:"evidence"`
	SourceCount  int              `json:"source_count"`
	RawScore     float64          `json:"raw_score"`
	FOMOScore    int              `json:"fomo_score"`
	StatusBadge  string           `json:"status_badge"` // NEW, ↑ +N, DAY 2, DAY 3+
	DaysSeen     int              `json:"days_seen"`
	PrevRank     int              `json:"prev_rank,omitempty"`
	NewestAt     time.Time        `json:"newest_at"`
}

// EditionTopic is a finalized Top 50 topic within a daily edition (no public score, no category).
type EditionTopic struct {
	Rank         int              `json:"rank"`
	CanonicalKey string           `json:"canonical_key"`
	Slug         string           `json:"slug"`
	StatusBadge  string           `json:"status_badge"`
	Title        string           `json:"title"`
	PrimaryURL   string           `json:"primary_url"`
	Domain       string           `json:"domain"`
	Summary      string           `json:"summary,omitempty"`
	SourceCount  int              `json:"source_count"`
	Evidence     []SourceEvidence `json:"evidence"`
}

// ClusterHistory tracks whether a canonical topic appeared in prior recent editions.
type ClusterHistory struct {
	DaysSeen int    `json:"days_seen"`
	LastRank int    `json:"last_rank"`
	LastDate string `json:"last_date"`
}

// DailyEdition is the immutable snapshot for a single day's Top 50 software & tech radar.
type DailyEdition struct {
	EditionDate    string         `json:"edition_date"`
	EditionNumber  int            `json:"edition_number"`
	SignalsScanned int            `json:"signals_scanned"`
	SourcesCount   int            `json:"sources_count"`
	GeneratedAt    time.Time      `json:"generated_at"`
	Topics         []EditionTopic `json:"topics"`
}
