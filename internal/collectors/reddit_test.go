package collectors

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRedditCollectorOAuthAndEnabled(t *testing.T) {
	disabled := NewRedditCollector("", "")
	if disabled.Enabled() {
		t.Fatalf("expected RedditCollector to be disabled when credentials are empty")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/access_token", func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "cid" || pass != "csec" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"access_token": "tok-123",
			"token_type":   "bearer",
		})
	})
	mux.HandleFunc("/r/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok-123" {
			http.Error(w, "missing bearer", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"children": []map[string]any{
					{
						"data": map[string]any{
							"id":           "abc1",
							"subreddit":    "programming",
							"title":        "Fast Go SQLite WAL benchmarks",
							"url":          "https://example.dev/sqlite-go",
							"permalink":    "/r/programming/comments/abc1/fast_go/",
							"score":        210,
							"num_comments": 45,
							"created_utc":  float64(time.Now().UTC().Unix()),
						},
					},
				},
			},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	col := NewRedditCollector("cid", "csec")
	col.tokenURL = srv.URL + "/api/v1/access_token"
	col.apiBaseURL = srv.URL
	col.subreddits = []string{"programming"}

	if !col.Enabled() {
		t.Fatalf("expected RedditCollector to be enabled when credentials are set")
	}

	sigs, err := col.Fetch(context.Background(), time.Now().Add(-24*time.Hour))
	if err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}
	if len(sigs) != 1 || sigs[0].Source != "reddit" || sigs[0].Score != 210 {
		t.Fatalf("unexpected reddit signals: %+v", sigs)
	}
}
