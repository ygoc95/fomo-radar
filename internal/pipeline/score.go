package pipeline

import (
	"fmt"
	"math"
	"sort"
	"time"

	"fomo-radar/internal/model"
)

// ScoreClusters ranks clusters fairly across heterogeneous platforms by normalizing
// engagement within each source first, applying cross-platform resonance and lifecycle decay,
// and returning up to maxCandidates diverse candidates.
func ScoreClusters(clusters []model.TopicCluster, history map[string]model.ClusterHistory, now time.Time, maxCandidates int) []model.TopicCluster {
	scored := make([]model.TopicCluster, len(clusters))
	copy(scored, clusters)

	// Step 1: Within-source rank normalization [20..95] so GitHub, HuggingFace, Bluesky,
	// HN, Lobste.rs, and Reddit compete on equal footing regardless of comment/star scale.
	perSourceSignalScore := computePerSourcePercentiles(scored, now)

	for i := range scored {
		c := &scored[i]

		bestNorm := 0.0
		var sumNorm float64
		for _, s := range c.Signals {
			val := perSourceSignalScore[s.Source+":"+s.ExternalID]
			if val > bestNorm {
				bestNorm = val
			}
			sumNorm += val
		}
		avgNorm := bestNorm
		if len(c.Signals) > 1 {
			avgNorm = 0.65*bestNorm + 0.35*(sumNorm/float64(len(c.Signals)))
		}

		freshScore := computeFreshnessScore(c.NewestAt, now)
		crossBonus := computeCrossSourceBonus(c.Sources)

		raw := 0.72*avgNorm + 0.14*freshScore + crossBonus

		// Lifecycle decay & badge vs prior 7 days.
		hist, seenBefore := history[c.CanonicalKey]
		if !seenBefore || hist.DaysSeen == 0 {
			c.StatusBadge = "NEW"
			c.DaysSeen = 1
		} else {
			c.DaysSeen = hist.DaysSeen + 1
			c.PrevRank = hist.LastRank
			switch {
			case hist.DaysSeen == 1:
				c.StatusBadge = "DAY 2"
				raw -= 10
			default:
				c.StatusBadge = fmt.Sprintf("DAY %d", c.DaysSeen)
				raw -= 22
			}
		}

		if raw < 1 {
			raw = 1
		}
		if raw > 100 {
			raw = 100
		}
		c.RawScore = raw
		c.FOMOScore = int(math.Round(raw))
	}

	sort.Slice(scored, func(i, j int) bool {
		if scored[i].FOMOScore != scored[j].FOMOScore {
			return scored[i].FOMOScore > scored[j].FOMOScore
		}
		if scored[i].SourceCount != scored[j].SourceCount {
			return scored[i].SourceCount > scored[j].SourceCount
		}
		return scored[i].CanonicalKey < scored[j].CanonicalKey
	})

	// Update rising badges if a returning topic climbed significantly vs yesterday's rank.
	for idx := range scored {
		if scored[idx].PrevRank > 0 && idx+1 < scored[idx].PrevRank-1 && scored[idx].DaysSeen == 2 {
			diff := scored[idx].PrevRank - (idx + 1)
			scored[idx].StatusBadge = fmt.Sprintf("↑ +%d", diff)
		}
	}

	if maxCandidates > 0 {
		maxPerSource := maxCandidates / 4
		if maxPerSource < 10 {
			maxPerSource = 10
		}
		return SelectDiverseTop(scored, maxCandidates, maxPerSource)
	}
	return scored
}

// SelectDiverseTop picks up to limit clusters while capping single-source clusters from any
// one platform at maxPerSingleSource. Multi-source clusters (SourceCount >= 2) are never capped.
func SelectDiverseTop(scored []model.TopicCluster, limit int, maxPerSingleSource int) []model.TopicCluster {
	if limit <= 0 || len(scored) == 0 {
		return nil
	}
	if maxPerSingleSource <= 0 {
		if len(scored) > limit {
			return scored[:limit]
		}
		return scored
	}

	singleCounts := make(map[string]int)
	picked := make([]model.TopicCluster, 0, limit)
	deferred := make([]model.TopicCluster, 0)

	for _, c := range scored {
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

	// If fewer than limit total topics exist after diversity capping, backfill from deferred.
	for _, c := range deferred {
		if len(picked) >= limit {
			break
		}
		picked = append(picked, c)
	}
	return picked
}

func computePerSourcePercentiles(clusters []model.TopicCluster, now time.Time) map[string]float64 {
	type entry struct {
		id  string
		raw float64
	}
	bySource := make(map[string][]entry)

	for _, c := range clusters {
		for _, s := range c.Signals {
			id := s.Source + ":" + s.ExternalID
			bySource[s.Source] = append(bySource[s.Source], entry{
				id:  id,
				raw: rawSourceEngagement(s, now),
			})
		}
	}

	out := make(map[string]float64)
	for _, list := range bySource {
		sort.Slice(list, func(i, j int) bool {
			return list[i].raw > list[j].raw
		})
		n := len(list)
		for idx, e := range list {
			if n == 1 {
				out[e.id] = 85.0
				continue
			}
			// Rank 0 -> 95.0, last rank -> 25.0
			pct := 1.0 - float64(idx)/float64(n-1)
			out[e.id] = 25.0 + pct*70.0
		}
	}
	return out
}

func rawSourceEngagement(s model.RawSignal, now time.Time) float64 {
	ageHours := now.Sub(s.PublishedAt).Hours()
	if ageHours < 1 {
		ageHours = 1
	}
	switch s.Source {
	case "github":
		return float64(s.DailyDelta)*3.0 + math.Log10(float64(s.Score)+1)*12.0
	case "hackernews":
		return float64(s.Score)/math.Pow(ageHours+2, 0.45) + float64(s.Comments)*0.4
	case "lobsters":
		return float64(s.Score)*2.0 + float64(s.Comments)
	case "huggingface":
		return float64(s.DailyDelta)*2.0 + float64(s.Score)
	case "bluesky":
		return float64(s.Score) + float64(s.Comments)*2.0
	case "reddit":
		return float64(s.Score) + float64(s.Comments)*0.5
	default:
		return float64(s.Score) + float64(s.Comments)
	}
}

func computeCrossSourceBonus(sources []string) float64 {
	n := len(sources)
	if n <= 1 {
		return 0
	}
	if n >= 3 {
		return 26
	}
	// n == 2: HN + Lobste.rs overlap closely, so give a modest +8; distinct source types get +18.
	if (sources[0] == "hackernews" && sources[1] == "lobsters") ||
		(sources[0] == "lobsters" && sources[1] == "hackernews") {
		return 8
	}
	return 18
}

func computeFreshnessScore(newest time.Time, now time.Time) float64 {
	if newest.IsZero() {
		return 50
	}
	ageH := now.Sub(newest).Hours()
	switch {
	case ageH <= 8:
		return 100
	case ageH <= 18:
		return 85
	case ageH <= 30:
		return 65
	case ageH <= 48:
		return 40
	default:
		return 20
	}
}
