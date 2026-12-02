package store

import (
	"context"

	"fomo-radar/internal/model"
)

// Store abstracts persistence so SQLite can be swapped for PostgreSQL later without touching business logic.
type Store interface {
	SaveSignals(ctx context.Context, signals []model.RawSignal) error
	SaveEdition(ctx context.Context, edition *model.DailyEdition) error
	GetEdition(ctx context.Context, editionDate string) (*model.DailyEdition, error)
	ListEditions(ctx context.Context) ([]model.DailyEdition, error)
	GetRecentClusterHistory(ctx context.Context, beforeDate string, lookbackDays int) (map[string]model.ClusterHistory, error)
	NextEditionNumber(ctx context.Context, editionDate string) (int, error)
	Close() error
}
