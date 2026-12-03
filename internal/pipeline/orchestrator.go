package pipeline

import (
	"context"
	"fmt"
	"log"
	"time"

	"fomo-radar/internal/collectors"
	"fomo-radar/internal/config"
	"fomo-radar/internal/curator"
	"fomo-radar/internal/model"
	"fomo-radar/internal/store"
)

// RunDiscovery collects signals (or loads fixture), normalizes, clusters, scores,
// curates the Top 50 deterministically, and persists both SQLite + JSON snapshot.
func RunDiscovery(ctx context.Context, cfg config.Config, st store.Store) (*model.DailyEdition, error) {
	now := time.Now().UTC()
	since := now.Add(-36 * time.Hour)

	var rawSignals []model.RawSignal
	var activeSources int

	if cfg.FixturePath != "" {
		sigs, err := collectors.LoadFixtureSignals(cfg.FixturePath)
		if err != nil {
			return nil, fmt.Errorf("load fixture: %w", err)
		}
		rawSignals = sigs
		srcSet := map[string]bool{}
		for _, s := range sigs {
			srcSet[s.Source] = true
		}
		activeSources = len(srcSet)
		log.Printf("[discover] loaded %d fixture signals across %d sources", len(rawSignals), activeSources)
	} else {
		cols := []collectors.Collector{
			collectors.NewHackerNewsCollector(),
			collectors.NewGitHubCollector(cfg.GitHubToken),
			collectors.NewRedditCollector(cfg.RedditClientID, cfg.RedditClientSecret),
			collectors.NewLobstersCollector(),
			collectors.NewHuggingFaceCollector(),
			collectors.NewBlueskyCollector(),
		}
		var stats []collectors.FetchStat
		rawSignals, stats = collectors.FetchAll(ctx, cols, since)
		for _, stStat := range stats {
			if stStat.Skipped {
				if stStat.Source == "reddit" {
					log.Printf("[collect] %-12s skipped (set REDDIT_CLIENT_ID & REDDIT_CLIENT_SECRET for official free OAuth)", stStat.Source)
				} else {
					log.Printf("[collect] %-12s skipped", stStat.Source)
				}
				continue
			}
			if stStat.Err != nil {
				log.Printf("[collect] %-12s WARN: %v", stStat.Source, stStat.Err)
				continue
			}
			activeSources++
			log.Printf("[collect] %-12s ok (%d signals)", stStat.Source, stStat.Count)
		}
	}

	if len(rawSignals) == 0 {
		return nil, fmt.Errorf("no signals collected from any source")
	}

	normalized := NormalizeAndFilter(rawSignals)
	if len(normalized) == 0 {
		return nil, fmt.Errorf("all %d raw signals were filtered out", len(rawSignals))
	}
	if err := st.SaveSignals(ctx, normalized); err != nil {
		return nil, fmt.Errorf("save signals: %w", err)
	}

	clusters := ClusterSignals(normalized)
	histMap, err := st.GetRecentClusterHistory(ctx, cfg.EditionDate, 7)
	if err != nil {
		return nil, fmt.Errorf("load cluster history: %w", err)
	}

	candidates := ScoreClusters(clusters, histMap, now, 100)
	log.Printf("[pipeline] %d raw -> %d normalized -> %d clusters -> %d top candidates",
		len(rawSignals), len(normalized), len(clusters), len(candidates))

	edition := curator.CurateTop50(cfg.EditionDate, candidates, len(normalized), activeSources)

	edNum, err := st.NextEditionNumber(ctx, cfg.EditionDate)
	if err != nil {
		return nil, fmt.Errorf("next edition number: %w", err)
	}
	edition.EditionNumber = edNum

	if err := st.SaveEdition(ctx, edition); err != nil {
		return nil, fmt.Errorf("save edition: %w", err)
	}
	if err := store.ExportEditionJSON(cfg.SnapshotsDir, edition); err != nil {
		return nil, fmt.Errorf("export snapshot: %w", err)
	}
	return edition, nil
}
