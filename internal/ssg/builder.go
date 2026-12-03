package ssg

import (
	"bytes"
	"embed"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fomo-radar/internal/config"
	"fomo-radar/internal/model"
)

//go:embed templates/*.html static/styles.css static/favicon.svg
var assetsFS embed.FS

type editionView struct {
	PageTitle       string
	MetaDescription string
	CanonicalURL    string
	OGImageURL      string
	PagePath        string
	GoatCounterSite string
	JSONLD          template.HTML
	BasePath        string
	EditionDate     string
	EditionNumber   int
	PrevDate        string
	NextDate        string
	Edition         model.DailyEdition
	Spotlight       []model.EditionTopic
	Feed            []model.EditionTopic
}

type archiveView struct {
	PageTitle       string
	MetaDescription string
	CanonicalURL    string
	OGImageURL      string
	PagePath        string
	GoatCounterSite string
	JSONLD          template.HTML
	BasePath        string
	EditionDate     string
	EditionNumber   int
	PrevDate        string
	NextDate        string
	Editions        []model.DailyEdition
}

// BuildSite renders static HTML, CSS, SVG favicon, PNG OG card, RSS, JSON, sitemap, and .nojekyll files into OutDir.
func BuildSite(cfg config.Config, editions []model.DailyEdition) error {
	if len(editions) == 0 {
		return fmt.Errorf("cannot build site with 0 editions")
	}

	basePath := config.NormalizeBasePath(cfg.BasePath)
	siteURL := strings.TrimRight(cfg.SiteURL, "/")
	ogImageURL := siteURL + "/og.png"

	goatSite := strings.TrimSpace(cfg.GoatCounterSite)
	if strings.EqualFold(goatSite, "off") || strings.EqualFold(goatSite, "none") {
		goatSite = ""
	}

	if err := os.MkdirAll(cfg.OutDir, 0o755); err != nil {
		return err
	}
	_ = os.RemoveAll(filepath.Join(cfg.OutDir, "topic"))

	cssBytes, err := assetsFS.ReadFile("static/styles.css")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(cfg.OutDir, "styles.css"), cssBytes, 0o644); err != nil {
		return err
	}
	favBytes, err := assetsFS.ReadFile("static/favicon.svg")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(cfg.OutDir, "favicon.svg"), favBytes, 0o644); err != nil {
		return err
	}
	if err := writeOGImage(filepath.Join(cfg.OutDir, "og.png")); err != nil {
		return fmt.Errorf("write og.png: %w", err)
	}
	if err := os.WriteFile(filepath.Join(cfg.OutDir, ".nojekyll"), []byte(""), 0o644); err != nil {
		return err
	}

	editionTmpl, err := template.ParseFS(assetsFS, "templates/layout.html", "templates/edition.html")
	if err != nil {
		return fmt.Errorf("parse edition template: %w", err)
	}
	archiveTmpl, err := template.ParseFS(assetsFS, "templates/layout.html", "templates/archive.html")
	if err != nil {
		return fmt.Errorf("parse archive template: %w", err)
	}

	latest := editions[0]
	var sitemapURLs []string
	sitemapURLs = append(sitemapURLs, siteURL+"/")

	for i, ed := range editions {
		var prevDate, nextDate string
		if i+1 < len(editions) {
			prevDate = editions[i+1].EditionDate
		}
		if i-1 >= 0 {
			nextDate = editions[i-1].EditionDate
		}

		spotlight, feed := splitSpotlight(ed.Topics)
		dayCanon := fmt.Sprintf("%s/day/%s/", siteURL, ed.EditionDate)
		if i == 0 {
			// Latest /day/YYYY-MM-DD/ shares exact content with /, so point canonical to / to avoid duplicate content.
			dayCanon = siteURL + "/"
		}

		vm := editionView{
			PageTitle:       fmt.Sprintf("FOMO Radar — %s Software & Tech", ed.EditionDate),
			MetaDescription: fmt.Sprintf("Top %d trending software and technology topics on %s.", len(ed.Topics), ed.EditionDate),
			CanonicalURL:    dayCanon,
			OGImageURL:      ogImageURL,
			PagePath:        fmt.Sprintf("%s/day/%s/", basePath, ed.EditionDate),
			GoatCounterSite: goatSite,
			JSONLD:          buildEditionJSONLD(dayCanon, ed),
			BasePath:        basePath,
			EditionDate:     ed.EditionDate,
			EditionNumber:   ed.EditionNumber,
			PrevDate:        prevDate,
			NextDate:        nextDate,
			Edition:         ed,
			Spotlight:       spotlight,
			Feed:            feed,
		}

		dayPath := filepath.Join(cfg.OutDir, "day", ed.EditionDate, "index.html")
		if err := renderToFile(editionTmpl, "layout", vm, dayPath); err != nil {
			return err
		}
		if i > 0 {
			sitemapURLs = append(sitemapURLs, dayCanon)
		}

		if i == 0 {
			vmHome := vm
			vmHome.CanonicalURL = siteURL + "/"
			vmHome.PagePath = basePath + "/"
			vmHome.JSONLD = buildEditionJSONLD(siteURL+"/", ed)
			if err := renderToFile(editionTmpl, "layout", vmHome, filepath.Join(cfg.OutDir, "index.html")); err != nil {
				return err
			}
			if err := writeJSONFile(filepath.Join(cfg.OutDir, "api", "today.json"), ed); err != nil {
				return err
			}
		}

		if err := writeJSONFile(filepath.Join(cfg.OutDir, "api", "day", ed.EditionDate+".json"), ed); err != nil {
			return err
		}
	}

	avm := archiveView{
		PageTitle:       "Archive — FOMO Radar",
		MetaDescription: "Daily Software & Technology Radar Archive",
		CanonicalURL:    siteURL + "/archive/",
		OGImageURL:      ogImageURL,
		PagePath:        basePath + "/archive/",
		GoatCounterSite: goatSite,
		BasePath:        basePath,
		EditionDate:     latest.EditionDate,
		EditionNumber:   latest.EditionNumber,
		Editions:        editions,
	}
	if err := renderToFile(archiveTmpl, "layout", avm, filepath.Join(cfg.OutDir, "archive", "index.html")); err != nil {
		return err
	}
	sitemapURLs = append(sitemapURLs, siteURL+"/archive/")

	if err := writeRSS(filepath.Join(cfg.OutDir, "rss.xml"), siteURL, latest); err != nil {
		return err
	}
	if err := writeSitemap(filepath.Join(cfg.OutDir, "sitemap.xml"), sitemapURLs, latest.GeneratedAt); err != nil {
		return err
	}
	robots := fmt.Sprintf("User-agent: *\nAllow: /\nSitemap: %s/sitemap.xml\n", siteURL)
	if err := os.WriteFile(filepath.Join(cfg.OutDir, "robots.txt"), []byte(robots), 0o644); err != nil {
		return err
	}

	return nil
}

func buildEditionJSONLD(pageURL string, ed model.DailyEdition) template.HTML {
	type ldItem struct {
		Type     string `json:"@type"`
		Position int    `json:"position"`
		Name     string `json:"name"`
		URL      string `json:"url"`
	}
	items := make([]ldItem, 0, len(ed.Topics))
	for _, t := range ed.Topics {
		items = append(items, ldItem{
			Type:     "ListItem",
			Position: t.Rank,
			Name:     t.Title,
			URL:      t.PrimaryURL,
		})
	}
	doc := map[string]any{
		"@context":        "https://schema.org",
		"@type":           "ItemList",
		"name":            fmt.Sprintf("FOMO Radar — %s Software & Tech", ed.EditionDate),
		"url":             pageURL,
		"numberOfItems":   len(items),
		"itemListElement": items,
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return ""
	}
	// Escape </script> defensively inside JSON-LD.
	safe := strings.ReplaceAll(string(raw), "</", `<\/`)
	return template.HTML(`<script type="application/ld+json">` + safe + `</script>`)
}

func splitSpotlight(topics []model.EditionTopic) (spotlight, feed []model.EditionTopic) {
	if len(topics) <= 3 {
		return topics, nil
	}
	return topics[:3], topics[3:]
}

func renderToFile(tmpl *template.Template, name string, data any, targetPath string) error {
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		return fmt.Errorf("execute template %s for %s: %w", name, targetPath, err)
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(targetPath, buf.Bytes(), 0o644)
}

func writeJSONFile(targetPath string, payload any) error {
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(targetPath, append(raw, '\n'), 0o644)
}

type rssFeed struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title       string    `xml:"title"`
	Link        string    `xml:"link"`
	Description string    `xml:"description"`
	Language    string    `xml:"language"`
	PubDate     string    `xml:"pubDate"`
	Items       []rssItem `xml:"item"`
}

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	GUID        string `xml:"guid"`
	PubDate     string `xml:"pubDate"`
	Description string `xml:"description"`
}

func writeRSS(targetPath, siteURL string, latest model.DailyEdition) error {
	pub := latest.GeneratedAt
	if pub.IsZero() {
		pub = time.Now().UTC()
	}
	items := make([]rssItem, 0, len(latest.Topics))
	for _, t := range latest.Topics {
		desc := t.Summary
		if desc == "" {
			var srcNames []string
			for _, ev := range t.Evidence {
				srcNames = append(srcNames, fmt.Sprintf("%s (%s)", ev.DisplayName, ev.MetricLabel))
			}
			desc = strings.Join(srcNames, " · ")
		}
		items = append(items, rssItem{
			Title:       fmt.Sprintf("#%d: %s", t.Rank, t.Title),
			Link:        t.PrimaryURL,
			GUID:        fmt.Sprintf("%s#%s", t.PrimaryURL, latest.EditionDate),
			PubDate:     pub.Format(time.RFC1123Z),
			Description: desc,
		})
	}

	feed := rssFeed{
		Version: "2.0",
		Channel: rssChannel{
			Title:       "FOMO Radar — Software & Tech",
			Link:        siteURL + "/",
			Description: fmt.Sprintf("Daily top %d trending software engineering and technology topics (%s).", len(latest.Topics), latest.EditionDate),
			Language:    "en-us",
			PubDate:     pub.Format(time.RFC1123Z),
			Items:       items,
		},
	}

	raw, err := xml.MarshalIndent(feed, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(targetPath, append([]byte(xml.Header), raw...), 0o644)
}

type urlSet struct {
	XMLName xml.Name     `xml:"urlset"`
	Xmlns   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod"`
}

func writeSitemap(targetPath string, urls []string, mod time.Time) error {
	if mod.IsZero() {
		mod = time.Now().UTC()
	}
	lastMod := mod.Format("2006-01-02")
	entries := make([]sitemapURL, 0, len(urls))
	for _, u := range urls {
		entries = append(entries, sitemapURL{Loc: u, LastMod: lastMod})
	}
	doc := urlSet{
		Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9",
		URLs:  entries,
	}
	raw, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(targetPath, append([]byte(xml.Header), raw...), 0o644)
}
