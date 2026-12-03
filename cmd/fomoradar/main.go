package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"fomo-radar/internal/config"
	"fomo-radar/internal/pipeline"
	"fomo-radar/internal/ssg"
	"fomo-radar/internal/store"
)

func main() {
	log.SetFlags(log.Ltime)
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}

	sub := os.Args[1]
	args := os.Args[2:]

	var err error
	switch sub {
	case "run":
		err = cmdRun(args, true, true)
	case "discover":
		err = cmdRun(args, true, false)
	case "build":
		err = cmdRun(args, false, true)
	case "serve":
		err = cmdServe(args)
	case "-h", "--help", "help":
		printUsage()
		return
	default:
		printUsage()
		os.Exit(2)
	}

	if err != nil {
		log.Fatalf("fomoradar %s failed: %v", sub, err)
	}
}

func printUsage() {
	fmt.Println(`FOMO Radar — Zero-API-Key Software & Tech Discovery + Static Site Generator

Usage:
  fomoradar run [flags]       Hydrate snapshots -> discover signals -> curate Top 50 -> build static site
  fomoradar discover [flags]  Hydrate snapshots -> discover signals -> curate Top 50 -> save snapshot
  fomoradar build [flags]     Hydrate snapshots -> build static site into --out
  fomoradar serve [flags]     Serve static output locally for preview`)
}

func bindCommonFlags(fs *flag.FlagSet, cfg *config.Config) {
	fs.StringVar(&cfg.DBPath, "db", cfg.DBPath, "SQLite WAL database path")
	fs.StringVar(&cfg.SnapshotsDir, "snapshots", cfg.SnapshotsDir, "Directory for daily JSON snapshots")
	fs.StringVar(&cfg.OutDir, "out", cfg.OutDir, "Static site output directory")
	fs.StringVar(&cfg.BasePath, "base-path", cfg.BasePath, "URL base path (e.g. /fomo-radar for GitHub Pages)")
	fs.StringVar(&cfg.SiteURL, "site-url", cfg.SiteURL, "Canonical public site URL")
	fs.StringVar(&cfg.EditionDate, "date", cfg.EditionDate, "Edition date (YYYY-MM-DD UTC)")
	fs.StringVar(&cfg.FixturePath, "fixture", cfg.FixturePath, "Optional JSON signals fixture file for offline runs")
	fs.StringVar(&cfg.GoatCounterSite, "goatcounter", cfg.GoatCounterSite, "GoatCounter site code (or 'off' to disable)")
}

func cmdRun(args []string, doDiscover, doBuild bool) error {
	cfg := config.DefaultConfig()
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	bindCommonFlags(fs, &cfg)
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg.BasePath = config.NormalizeBasePath(cfg.BasePath)
	cfg.SiteURL = strings.TrimRight(cfg.SiteURL, "/")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	st, err := store.OpenSQLite(cfg.DBPath)
	if err != nil {
		return err
	}
	defer st.Close()

	loaded, err := store.HydrateFromSnapshots(ctx, cfg.SnapshotsDir, st)
	if err != nil {
		return err
	}
	if loaded > 0 {
		log.Printf("[store] hydrated %d prior snapshot(s) from %s", loaded, cfg.SnapshotsDir)
	}

	if doDiscover {
		ed, err := pipeline.RunDiscovery(ctx, cfg, st)
		if err != nil {
			return err
		}
		log.Printf("[discover] edition %s (#%d) ready: %d topics",
			ed.EditionDate, ed.EditionNumber, len(ed.Topics))
	}

	if doBuild {
		editions, err := st.ListEditions(ctx)
		if err != nil {
			return err
		}
		if err := ssg.BuildSite(cfg, editions); err != nil {
			return err
		}
		log.Printf("[ssg] built static site (%d edition(s)) into %s", len(editions), cfg.OutDir)
	}
	return nil
}

func cmdServe(args []string) error {
	dir := "dist"
	addr := ":8080"
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	fs.StringVar(&dir, "dir", dir, "Static directory to serve")
	fs.StringVar(&addr, "addr", addr, "Listen address")
	if err := fs.Parse(args); err != nil {
		return err
	}

	log.Printf("[serve] serving %s at http://localhost%s", dir, addr)
	return http.ListenAndServe(addr, http.FileServer(http.Dir(dir)))
}
