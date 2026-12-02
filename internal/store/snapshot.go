package store

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"fomo-radar/internal/model"
)

// ExportEditionJSON writes an immutable daily edition snapshot to <dir>/<YYYY-MM-DD>.json.
func ExportEditionJSON(dir string, edition *model.DailyEdition) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, edition.EditionDate+".json")
	data, err := json.MarshalIndent(edition, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// HydrateFromSnapshots loads existing YYYY-MM-DD.json snapshots in chronological order
// into SQLite so stateless CI runs retain full archive and lifecycle history.
func HydrateFromSnapshots(ctx context.Context, dir string, st Store) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}

	var files []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		files = append(files, e.Name())
	}
	sort.Strings(files)

	loaded := 0
	for _, name := range files {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return loaded, err
		}
		var ed model.DailyEdition
		if err := json.Unmarshal(raw, &ed); err != nil {
			return loaded, fmt.Errorf("parse snapshot %s: %w", name, err)
		}
		if ed.EditionDate == "" {
			continue
		}
		if err := st.SaveEdition(ctx, &ed); err != nil {
			return loaded, fmt.Errorf("hydrate snapshot %s: %w", name, err)
		}
		loaded++
	}
	return loaded, nil
}
