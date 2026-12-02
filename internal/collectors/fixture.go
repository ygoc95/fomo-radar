package collectors

import (
	"encoding/json"
	"os"
	"time"

	"fomo-radar/internal/model"
)

// LoadFixtureSignals reads RawSignals from a local JSON file for offline/E2E runs.
func LoadFixtureSignals(path string) ([]model.RawSignal, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var signals []model.RawSignal
	if err := json.Unmarshal(raw, &signals); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	for i := range signals {
		if signals[i].PublishedAt.IsZero() {
			signals[i].PublishedAt = now.Add(-6 * time.Hour)
		}
		if signals[i].FetchedAt.IsZero() {
			signals[i].FetchedAt = now
		}
	}
	return signals, nil
}
