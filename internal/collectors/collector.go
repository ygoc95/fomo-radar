package collectors

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"fomo-radar/internal/model"
)

const DefaultUserAgent = "FOMORadar/1.0 (+https://github.com/fomo-radar)"

// Collector defines a pluggable signal source.
type Collector interface {
	Name() string
	Enabled() bool
	Fetch(ctx context.Context, since time.Time) ([]model.RawSignal, error)
}

// FetchStat summarizes what a collector produced during a run.
type FetchStat struct {
	Source  string
	Count   int
	Err     error
	Skipped bool
}

// FetchAll runs all enabled collectors concurrently with per-source timeouts.
// A failing collector logs an error in its FetchStat without aborting other sources.
func FetchAll(ctx context.Context, list []Collector, since time.Time) ([]model.RawSignal, []FetchStat) {
	var (
		mu      sync.Mutex
		signals []model.RawSignal
		stats   = make([]FetchStat, len(list))
		g, gctx = errgroup.WithContext(ctx)
	)

	for i, c := range list {
		idx := i
		col := c
		if !col.Enabled() {
			stats[idx] = FetchStat{Source: col.Name(), Skipped: true}
			continue
		}
		g.Go(func() error {
			cctx, cancel := context.WithTimeout(gctx, 18*time.Second)
			defer cancel()

			res, err := col.Fetch(cctx, since)
			mu.Lock()
			defer mu.Unlock()
			stats[idx] = FetchStat{
				Source: col.Name(),
				Count:  len(res),
				Err:    err,
			}
			if err == nil && len(res) > 0 {
				signals = append(signals, res...)
			}
			return nil
		})
	}

	_ = g.Wait()
	return signals, stats
}

func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 15 * time.Second,
	}
}

func truncateErrSnippet(raw []byte) string {
	s := strings.Join(strings.Fields(string(raw)), " ")
	if len(s) > 100 {
		return s[:100] + "..."
	}
	return s
}

func fetchJSON(ctx context.Context, client *http.Client, url string, headers map[string]string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("HTTP %d from %s: %s", resp.StatusCode, url, truncateErrSnippet(body))
	}

	return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(dst)
}

func fetchText(ctx context.Context, client *http.Client, url string, headers map[string]string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("HTTP %d from %s: %s", resp.StatusCode, url, truncateErrSnippet(body))
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	return string(raw), nil
}
