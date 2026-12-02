package pipeline

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"fomo-radar/internal/model"
)

var stopWords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "that": true, "this": true,
	"from": true, "into": true, "your": true, "about": true, "how": true, "why": true,
	"what": true, "when": true, "now": true, "new": true, "open": true, "source": true,
	"release": true, "released": true, "show": true, "ask": true, "using": true, "via": true,
	"announcing": true, "introducing": true, "are": true, "you": true, "can": true,
}

// ClusterSignals groups signals in 2 stages:
// Stage A: Deterministic canonical_key match + referenced entity link match (ref:repo:/hf:/arxiv:).
// Stage B: Token Jaccard similarity >= 0.55 with >= 3 overlapping content words across title+summary.
func ClusterSignals(signals []model.RawSignal) []model.TopicCluster {
	byKey := make(map[string][]model.RawSignal)
	var keys []string

	for _, s := range signals {
		if _, exists := byKey[s.CanonicalKey]; !exists {
			keys = append(keys, s.CanonicalKey)
		}
		byKey[s.CanonicalKey] = append(byKey[s.CanonicalKey], s)
	}
	sort.Strings(keys)

	type pendingCluster struct {
		key     string
		signals []model.RawSignal
		tokens  map[string]bool
		refs    map[string]bool
	}

	var clusters []pendingCluster
	for _, k := range keys {
		sigs := byKey[k]
		toks := tokenSetFromSignals(sigs)
		refs := refSetFromSignals(sigs)

		mergedIdx := -1
		for i := range clusters {
			// Check referenced entity links (e.g. HN launch thread linking to a HuggingFace model or GitHub repo).
			if refs[clusters[i].key] || clusters[i].refs[k] {
				mergedIdx = i
				break
			}
			// Never merge two distinct GitHub repos, HF models, or arXiv papers by title alone.
			if isHardEntityKey(k) && isHardEntityKey(clusters[i].key) && k != clusters[i].key {
				continue
			}
			overlap, jaccard := jaccardSimilarity(toks, clusters[i].tokens)
			if overlap >= 3 && jaccard >= 0.55 {
				mergedIdx = i
				break
			}
		}

		if mergedIdx >= 0 {
			clusters[mergedIdx].signals = append(clusters[mergedIdx].signals, sigs...)
			for t := range toks {
				clusters[mergedIdx].tokens[t] = true
			}
			for r := range refs {
				clusters[mergedIdx].refs[r] = true
			}
			if isHardEntityKey(k) && !isHardEntityKey(clusters[mergedIdx].key) {
				clusters[mergedIdx].key = k
			}
		} else {
			clusters = append(clusters, pendingCluster{
				key:     k,
				signals: sigs,
				tokens:  toks,
				refs:    refs,
			})
		}
	}

	out := make([]model.TopicCluster, 0, len(clusters))
	for _, pc := range clusters {
		out = append(out, buildCluster(pc.key, pc.signals))
	}
	return out
}

func isHardEntityKey(k string) bool {
	return strings.HasPrefix(k, "repo:") || strings.HasPrefix(k, "arxiv:") || strings.HasPrefix(k, "hf:")
}

func refSetFromSignals(sigs []model.RawSignal) map[string]bool {
	refs := make(map[string]bool)
	for _, s := range sigs {
		for _, tg := range s.Tags {
			if strings.HasPrefix(tg, "ref:") {
				refs[strings.TrimPrefix(tg, "ref:")] = true
			}
		}
	}
	return refs
}

func buildCluster(key string, sigs []model.RawSignal) model.TopicCluster {
	sort.Slice(sigs, func(i, j int) bool {
		if sigs[i].Score != sigs[j].Score {
			return sigs[i].Score > sigs[j].Score
		}
		return sigs[i].Source < sigs[j].Source
	})

	sourceSeen := make(map[string]bool)
	var sources []string
	var evidence []model.SourceEvidence
	tagSeen := make(map[string]bool)
	var tags []string

	bestTitle := ""
	bestTitleRank := -1
	primaryURL := ""
	summary := ""
	newest := sigs[0].PublishedAt

	bestBySource := make(map[string]model.RawSignal)
	for _, s := range sigs {
		if !sourceSeen[s.Source] {
			sourceSeen[s.Source] = true
			sources = append(sources, s.Source)
		}
		if prev, ok := bestBySource[s.Source]; !ok || (s.Score+s.DailyDelta*2+s.Comments) > (prev.Score+prev.DailyDelta*2+prev.Comments) {
			bestBySource[s.Source] = s
		}
		if s.PublishedAt.After(newest) {
			newest = s.PublishedAt
		}
		if primaryURL == "" && s.CanonicalURL != "" {
			primaryURL = s.CanonicalURL
		}
		if summary == "" && s.Summary != "" {
			summary = s.Summary
		}
		for _, tg := range s.Tags {
			if strings.HasPrefix(tg, "ref:") {
				continue
			}
			lt := strings.ToLower(strings.TrimSpace(tg))
			if lt != "" && !tagSeen[lt] {
				tagSeen[lt] = true
				tags = append(tags, tg)
			}
		}

		rank := titleQualityRank(s)
		if rank > bestTitleRank {
			bestTitleRank = rank
			bestTitle = s.Title
		}
	}

	sort.Strings(sources)
	for _, src := range sources {
		s := bestBySource[src]
		link := s.DiscussionURL
		if link == "" {
			link = s.URL
		}
		evidence = append(evidence, model.SourceEvidence{
			Source:        src,
			DisplayName:   displaySourceName(src),
			URL:           s.URL,
			DiscussionURL: link,
			MetricLabel:   formatMetricLabel(s),
			Score:         s.Score,
			DailyDelta:    s.DailyDelta,
			Comments:      s.Comments,
		})
	}

	return model.TopicCluster{
		CanonicalKey: key,
		DisplayTitle: bestTitle,
		PrimaryURL:   primaryURL,
		Summary:      summary,
		Tags:         tags,
		Signals:      sigs,
		Sources:      sources,
		Evidence:     evidence,
		SourceCount:  len(sources),
		NewestAt:     newest,
	}
}

func titleQualityRank(s model.RawSignal) int {
	base := s.Score
	switch s.Source {
	case "hackernews", "lobsters":
		base += 5000
	case "reddit":
		base += 2500
	case "bluesky":
		base += 1500
	}
	return base
}

func displaySourceName(src string) string {
	switch src {
	case "hackernews":
		return "HN"
	case "github":
		return "GitHub"
	case "reddit":
		return "Reddit"
	case "lobsters":
		return "Lobste.rs"
	case "huggingface":
		return "HF"
	case "bluesky":
		return "Bluesky"
	default:
		return src
	}
}

func formatMetricLabel(s model.RawSignal) string {
	switch s.Source {
	case "github":
		if s.DailyDelta > 0 {
			return fmt.Sprintf("+%s ★", formatCompactNum(s.DailyDelta))
		}
		return fmt.Sprintf("%s ★", formatCompactNum(s.Score))
	case "hackernews", "lobsters":
		return fmt.Sprintf("%dp · %dc", s.Score, s.Comments)
	case "reddit":
		return fmt.Sprintf("%d↑ · %dc", s.Score, s.Comments)
	case "huggingface":
		if s.Score > 0 {
			return fmt.Sprintf("%s likes", formatCompactNum(s.Score))
		}
		return "Trending"
	case "bluesky":
		return fmt.Sprintf("%d eng", s.Score)
	default:
		return fmt.Sprintf("%d", s.Score)
	}
}

func formatCompactNum(n int) string {
	if n >= 1000 {
		return fmt.Sprintf("%.1fk", float64(n)/1000.0)
	}
	return fmt.Sprintf("%d", n)
}

func tokenSetFromSignals(sigs []model.RawSignal) map[string]bool {
	set := make(map[string]bool)
	for _, s := range sigs {
		for _, tok := range tokenizeTitle(s.Title + " " + s.Summary) {
			set[tok] = true
		}
	}
	return set
}

func tokenizeTitle(title string) []string {
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return ' '
	}, title)
	fields := strings.Fields(cleaned)
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if len(f) < 3 || stopWords[f] {
			continue
		}
		out = append(out, f)
	}
	return out
}

func jaccardSimilarity(a, b map[string]bool) (overlap int, jaccard float64) {
	if len(a) == 0 || len(b) == 0 {
		return 0, 0
	}
	for k := range a {
		if b[k] {
			overlap++
		}
	}
	union := len(a) + len(b) - overlap
	if union == 0 {
		return 0, 0
	}
	return overlap, float64(overlap) / float64(union)
}
