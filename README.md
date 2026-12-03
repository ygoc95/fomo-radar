# FOMO Radar — never miss a byte.

[![CI](https://github.com/ygoc95/fomo-radar/actions/workflows/ci.yml/badge.svg)](https://github.com/ygoc95/fomo-radar/actions/workflows/ci.yml)
[![Radar Publish](https://github.com/ygoc95/fomo-radar/actions/workflows/radar-publish.yml/badge.svg)](https://github.com/ygoc95/fomo-radar/actions/workflows/radar-publish.yml)
![Go](https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go&logoColor=white)
[![License: MIT](https://img.shields.io/badge/License-MIT-e5533d?style=flat-square)](LICENSE)

Zero-LLM, zero-JS-framework daily **Top 50 in Software & Technology**, written in Go and hosted for free on GitHub Pages.

## Architecture

- **Public Sources (Concurrent `errgroup`):** Hacker News (Algolia), GitHub Trending + Fast-Rising Search, Lobste.rs, HuggingFace (Daily Papers & Flagship Models), Bluesky Dev Feeds, plus optional free **Reddit OAuth**.
- **Deterministic Discovery Engine:** URL/YouTube/arXiv/repo canonicalization → English & strict software/tech gate → cross-source & referenced-entity clustering → per-source percentile ranking + 7-day lifecycle decay → diversity-capped Top 50 (`curator.CurateTop50`).
- **Persistence:** Local SQLite (`WAL` mode via `modernc.org/sqlite`) hydrated from Git-tracked daily snapshots (`data/editions/YYYY-MM-DD.json`).
- **Frontend & SEO:** Restrained Swiss Dark editorial layout, inline monochrome source icons, zero-JS Dark/Light toggle (`:has()`), `<link rel="canonical">`, Schema.org `ItemList` JSON-LD, pure-Go 1200×630 `og.png`, `/rss.xml`, `/api/today.json`, and cookieless GoatCounter analytics.

## Quick Start (Local)

```bash
# Run formatting check, vet & full test suite
go vet ./...
go test -count=1 ./...

# Live discovery & static build into ./dist (works with 0 API keys)
go run ./cmd/fomoradar run --out ./dist

# Preview locally
go run ./cmd/fomoradar serve --dir ./dist --addr :8080
```

## Optional: Enable Reddit (Free Official OAuth)

Reddit blocks unauthenticated automated `.json`/`.rss` requests (`403`/`429`). To include Reddit:
1. Create a free **"script"** app at `https://www.reddit.com/prefs/apps`.
2. Add `REDDIT_CLIENT_ID` and `REDDIT_CLIENT_SECRET` to `.env` locally (or to GitHub Repo **Settings → Secrets → Actions**).

## GitHub Pages Automation

1. Push this repo to GitHub (`main` branch).
2. In **Settings → Pages**, set **Source** to **GitHub Actions**.
3. In **Settings → Actions → General**, ensure **Workflow permissions** allow **Read and write permissions**.
4. Push to `main` or run **FOMO Radar Publish** from the **Actions** tab (and let the `37 0,4,8,12,16,20 * * *` 4-hour UTC cron run automatically).
