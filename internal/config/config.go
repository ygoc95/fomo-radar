package config

import (
	"bufio"
	"os"
	"strings"
	"time"
)

// Config holds runtime settings for zero-API-key discovery, persistence, and SSG output.
type Config struct {
	DBPath             string
	SnapshotsDir       string
	OutDir             string
	BasePath           string
	SiteURL            string
	FixturePath        string
	EditionDate        string
	GitHubToken        string
	RedditClientID     string
	RedditClientSecret string
	GoatCounterSite    string
}

// DefaultConfig loads .env (if present) and constructs Config from environment variables.
func DefaultConfig() Config {
	_ = loadDotEnv(".env")

	siteURL := strings.TrimRight(strings.TrimSpace(os.Getenv("FOMO_SITE_URL")), "/")
	if siteURL == "" {
		siteURL = "http://localhost:8080"
	}

	goatSite := strings.TrimSpace(os.Getenv("GOATCOUNTER_SITE"))
	if goatSite == "" {
		goatSite = "ygoc95"
	}

	return Config{
		DBPath:             "fomo-radar.db",
		SnapshotsDir:       "data/editions",
		OutDir:             "dist",
		BasePath:           NormalizeBasePath(os.Getenv("FOMO_BASE_PATH")),
		SiteURL:            siteURL,
		EditionDate:        time.Now().UTC().Format("2006-01-02"),
		GitHubToken:        strings.TrimSpace(os.Getenv("GITHUB_TOKEN")),
		RedditClientID:     strings.TrimSpace(os.Getenv("REDDIT_CLIENT_ID")),
		RedditClientSecret: strings.TrimSpace(os.Getenv("REDDIT_CLIENT_SECRET")),
		GoatCounterSite:    goatSite,
	}
}

// NormalizeBasePath ensures a clean leading-slash-only prefix ("" or "/subpath").
func NormalizeBasePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" || p == "/" {
		return ""
	}
	return "/" + strings.Trim(p, "/")
}

func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}
	return scanner.Err()
}
