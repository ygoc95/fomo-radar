package pipeline

import (
	"html"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"fomo-radar/internal/model"
)

var (
	arxivIDRe      = regexp.MustCompile(`(\d{4}\.\d{4,5})(?:v\d+)?`)
	htmlTagRe      = regexp.MustCompile(`<[^>]*>`)
	urlTokenRe     = regexp.MustCompile(`https?://[^\s<>"'\)\]]+`)
	trackingParams = map[string]bool{
		"utm_source": true, "utm_medium": true, "utm_campaign": true,
		"utm_term": true, "utm_content": true, "ref": true,
		"fbclid": true, "gclid": true, "si": true, "source": true,
	}
	spamDomains = []string{"medium.com/@spam", "linktr.ee"}

	nonTechBlockPhrases = []string{
		"sentenced to death", "has died", "died at", "obituary",
		"election", "senate", "congress", "parliament", "president ",
		"prime minister", "military", "airstrike", "ceasefire",
		"murder", "homicide", "warren buffett", "stock market",
		"tariff", "inflation", "supreme court", "indicted",
		"arrested", "nfl", "nba", "fifa", "world cup",
		"olympics", "box office",
	}

	nonTechNewsDomains = map[string]bool{
		"cnbc.com": true, "nytimes.com": true, "bbc.com": true, "bbc.co.uk": true,
		"reuters.com": true, "theguardian.com": true, "washingtonpost.com": true,
		"apnews.com": true, "cnn.com": true, "wsj.com": true, "ft.com": true,
		"bloomberg.com": true, "forbes.com": true, "politico.com": true,
		"theatlantic.com": true, "newyorker.com": true,
	}

	techExactDomains = map[string]bool{
		"github.com": true, "gitlab.com": true, "arxiv.org": true, "huggingface.co": true,
		"go.dev": true, "rust-lang.org": true, "sqlite.org": true, "postgresql.org": true,
		"kernel.org": true, "llvm.org": true, "ziglang.org": true, "astral.sh": true,
		"cloudflare.com": true, "vercel.com": true, "openai.com": true, "anthropic.com": true,
		"deepmind.google": true, "atproto.com": true, "adventofcode.com": true,
		"developer.mozilla.org": true, "typescriptlang.org": true, "python.org": true,
		"nodejs.org": true, "docker.com": true, "kubernetes.io": true,
	}

	techDomainSuffixes = []string{".dev", ".sh", ".rs", ".io", ".ai"}

	techSingleWords = map[string]bool{
		"ai": true, "llm": true, "llms": true, "gpt": true, "claude": true, "gemini": true,
		"openai": true, "anthropic": true, "nvidia": true, "gpu": true, "gpus": true,
		"cpu": true, "tpu": true, "chip": true, "chips": true, "silicon": true,
		"software": true, "linux": true, "github": true, "gitlab": true, "git": true,
		"cloud": true, "cyber": true, "cybersecurity": true, "security": true,
		"vulnerability": true, "exploit": true, "cve": true, "tls": true, "ssh": true,
		"hack": true, "hacking": true, "database": true, "databases": true, "sql": true,
		"sqlite": true, "postgres": true, "postgresql": true, "redis": true, "kafka": true,
		"duckdb": true, "vector": true, "programming": true, "developer": true,
		"developers": true, "coding": true, "code": true, "compiler": true,
		"compilers": true, "debugger": true, "terminal": true, "cli": true,
		"sdk": true, "api": true, "apis": true, "http": true, "grpc": true,
		"rust": true, "python": true, "golang": true, "go": true, "typescript": true,
		"javascript": true, "zig": true, "cpp": true, "wasm": true, "webassembly": true,
		"kubernetes": true, "k8s": true, "docker": true, "container": true, "containers": true,
		"browser": true, "browsers": true, "css": true, "html": true, "dom": true,
		"react": true, "svelte": true, "nextjs": true, "frontend": true, "backend": true,
		"infra": true, "infrastructure": true, "serverless": true, "microservices": true,
		"ebpf": true, "kernel": true, "posix": true, "unix": true, "macos": true,
		"windows": true, "android": true, "ios": true, "apple": true, "microsoft": true,
		"google": true, "meta": true, "amazon": true, "aws": true, "gcp": true, "azure": true,
		"open-source": true, "opensource": true, "atproto": true, "protocol": true,
		"encryption": true, "cryptography": true, "zero-day": true, "ransomware": true,
		"inference": true, "quantization": true, "benchmark": true, "benchmarks": true,
		"agent": true, "agents": true, "mcp": true, "eval": true, "evals": true,
		"embeddings": true, "tokenizer": true, "transformer": true, "transformers": true,
		"model": true, "models": true, "weights": true, "huggingface": true, "arxiv": true,
		"lsp": true, "ide": true, "neovim": true, "vim": true, "emacs": true,
		"webp": true, "ffmpeg": true, "codec": true, "hardware": true, "firmware": true,
		"robotics": true, "semiconductor": true, "microarchitecture": true, "simd": true,
		"algorithm": true, "algorithms": true, "regex": true, "parser": true,
		"networking": true, "dns": true, "tcp": true, "quic": true, "wireguard": true,
		"systemd": true, "otel": true, "opentelemetry": true, "observability": true,
		"terraform": true, "ansible": true, "ci/cd": true, "devops": true, "sre": true,
	}

	techPhrases = []string{
		"open source", "open-weight", "open weights", "type checker", "language server",
		"machine learning", "deep learning", "neural network", "vector search",
		"full-text search", "advent of code", "supply chain", "static site",
		"bare metal", "bare-metal", "system design", "data structure",
	}
)

// CleanSummary strips HTML tags, bare URLs, trailing non-Latin translations, and tiny snippets.
func CleanSummary(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	noTags := htmlTagRe.ReplaceAllString(raw, " ")
	unescaped := html.UnescapeString(noTags)
	noURLs := urlTokenRe.ReplaceAllString(unescaped, " ")
	cleaned := strings.Join(strings.Fields(strings.TrimSpace(noURLs)), " ")
	cleaned = TrimTrailingNonLatin(cleaned)
	if len(cleaned) < 15 || !IsMostlyEnglish(cleaned) {
		return ""
	}
	return cleaned
}

// TrimTrailingNonLatin removes trailing CJK/Cyrillic/Arabic translation blocks when a string
// begins with clean Latin/English text (common in bilingual GitHub repo descriptions).
func TrimTrailingNonLatin(s string) string {
	latinSeen := 0
	for i, r := range s {
		if unicode.IsLetter(r) {
			if unicode.Is(unicode.Latin, r) {
				latinSeen++
			} else if latinSeen >= 8 && isNonLatinScript(r) {
				prefix := strings.TrimSpace(s[:i])
				prefix = strings.TrimRight(prefix, "|/·—-•.,:; ")
				return prefix
			}
		}
	}
	return s
}

// IsMostlyEnglish checks that at least 75% of letter runes are Latin script.
func IsMostlyEnglish(s string) bool {
	var total, latin int
	for _, r := range s {
		if unicode.IsLetter(r) {
			total++
			if unicode.Is(unicode.Latin, r) {
				latin++
			}
		}
	}
	if total == 0 {
		return false
	}
	return float64(latin)/float64(total) >= 0.75
}

func isNonLatinScript(r rune) bool {
	return unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) ||
		unicode.Is(unicode.Hangul, r) ||
		unicode.Is(unicode.Cyrillic, r) ||
		unicode.Is(unicode.Arabic, r)
}

// extractReferencedKeys finds GitHub/HuggingFace/arXiv links embedded inside a summary/text
// so launch announcements on HN can automatically merge with the underlying repo/model.
func extractReferencedKeys(raw string) []string {
	unescaped := html.UnescapeString(raw)
	matches := urlTokenRe.FindAllString(unescaped, -1)
	seen := make(map[string]bool)
	var keys []string
	for _, m := range matches {
		m = strings.TrimRight(m, ".,;:!?")
		_, key := CanonicalizeURL(m)
		if strings.HasPrefix(key, "repo:") || strings.HasPrefix(key, "hf:") || strings.HasPrefix(key, "arxiv:") {
			if !seen[key] {
				seen[key] = true
				keys = append(keys, "ref:"+key)
			}
		}
	}
	return keys
}

// CanonicalizeURL strips tracking params and computes a deterministic CanonicalKey
// so identical GitHub repos, arXiv papers, YouTube videos, HN threads, or articles collapse cleanly.
func CanonicalizeURL(raw string) (canonicalURL string, canonicalKey string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw, "url:" + strings.ToLower(raw)
	}

	u.Scheme = "https"
	u.Host = strings.ToLower(strings.TrimPrefix(u.Host, "www."))
	u.Fragment = ""

	q := u.Query()
	for k := range q {
		lk := strings.ToLower(k)
		if strings.HasPrefix(lk, "utm_") || trackingParams[lk] {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	u.Path = strings.TrimRight(u.Path, "/")

	if u.Host == "youtube.com" || u.Host == "m.youtube.com" {
		if vid := strings.TrimSpace(q.Get("v")); vid != "" {
			return "https://youtube.com/watch?v=" + vid, "yt:" + vid
		}
	}
	if u.Host == "youtu.be" {
		vid := strings.Trim(u.Path, "/")
		if vid != "" {
			return "https://youtube.com/watch?v=" + vid, "yt:" + vid
		}
	}

	if u.Host == "news.ycombinator.com" && u.Path == "/item" {
		if id := strings.TrimSpace(q.Get("id")); id != "" {
			return "https://news.ycombinator.com/item?id=" + id, "hn:" + id
		}
	}

	if u.Host == "github.com" {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) >= 2 && parts[0] != "" && parts[1] != "" &&
			parts[0] != "topics" && parts[0] != "orgs" && parts[0] != "search" {
			repo := strings.ToLower(parts[0] + "/" + strings.TrimSuffix(parts[1], ".git"))
			return "https://github.com/" + repo, "repo:" + repo
		}
	}

	if u.Host == "arxiv.org" || (u.Host == "huggingface.co" && strings.HasPrefix(u.Path, "/papers/")) {
		if m := arxivIDRe.FindStringSubmatch(u.Path); len(m) == 2 {
			id := m[1]
			return "https://arxiv.org/abs/" + id, "arxiv:" + id
		}
	}

	if u.Host == "huggingface.co" {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) == 2 && parts[0] != "papers" && parts[0] != "spaces" && parts[0] != "datasets" {
			slug := strings.ToLower(parts[0] + "/" + parts[1])
			return "https://huggingface.co/" + slug, "hf:" + slug
		}
	}

	clean := u.String()
	return clean, "url:" + strings.ToLower(u.Host+u.Path)
}

// ExtractDomain returns a clean lowercase display host (without www.) for a URL.
func ExtractDomain(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(u.Host, "www."))
}

// IsSoftwareTech enforces a strict Software & Technology gate, rejecting politics,
// obituaries, general finance, sports, and off-topic general news.
func IsSoftwareTech(s model.RawSignal) bool {
	lowerTitle := strings.ToLower(s.Title)
	for _, bad := range nonTechBlockPhrases {
		if strings.Contains(lowerTitle, bad) {
			return false
		}
	}

	switch s.Source {
	case "github", "lobsters", "huggingface":
		return true
	}

	host := ExtractDomain(s.URL)
	if host == "" {
		host = ExtractDomain(s.DiscussionURL)
	}

	hasTechSignal := hasWholeWordTechToken(lowerTitle)

	if nonTechNewsDomains[host] {
		return hasTechSignal
	}
	if isTechDomain(host) {
		return true
	}
	return hasTechSignal
}

func isTechDomain(host string) bool {
	if host == "" {
		return false
	}
	if techExactDomains[host] {
		return true
	}
	for _, suf := range techDomainSuffixes {
		if strings.HasSuffix(host, suf) {
			return true
		}
	}
	return false
}

func hasWholeWordTechToken(lowerTitle string) bool {
	for _, phrase := range techPhrases {
		if strings.Contains(lowerTitle, phrase) {
			return true
		}
	}

	words := strings.FieldsFunc(lowerTitle, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' && r != '/'
	})
	for _, w := range words {
		w = strings.Trim(w, "-_/")
		if w == "" {
			continue
		}
		if techSingleWords[w] {
			return true
		}
	}
	return false
}

// NormalizeAndFilter cleans signals, deduplicates (source, external_id), extracts referenced
// entity keys, strips HTML/non-Latin noise, and drops non-English or off-topic items.
func NormalizeAndFilter(signals []model.RawSignal) []model.RawSignal {
	seen := make(map[string]bool, len(signals))
	out := make([]model.RawSignal, 0, len(signals))

	for _, s := range signals {
		s.Title = TrimTrailingNonLatin(strings.Join(strings.Fields(strings.TrimSpace(s.Title)), " "))
		if s.Title == "" || len(s.Title) < 6 || !IsMostlyEnglish(s.Title) {
			continue
		}
		if isLowSignal(s) || !IsSoftwareTech(s) {
			continue
		}

		refTags := extractReferencedKeys(s.Summary)
		if len(refTags) > 0 {
			s.Tags = append(append([]string{}, s.Tags...), refTags...)
		}
		s.Summary = CleanSummary(s.Summary)

		dedupKey := s.Source + ":" + s.ExternalID
		if s.ExternalID != "" {
			if seen[dedupKey] {
				continue
			}
			seen[dedupKey] = true
		}

		canonURL, canonKey := CanonicalizeURL(s.URL)
		if canonURL == "" {
			canonURL, canonKey = CanonicalizeURL(s.DiscussionURL)
		}
		if canonKey == "" {
			canonKey = "title:" + strings.ToLower(s.Title)
		}
		s.CanonicalURL = canonURL
		s.CanonicalKey = canonKey
		out = append(out, s)
	}

	return out
}

func isLowSignal(s model.RawSignal) bool {
	lowerURL := strings.ToLower(s.URL)
	for _, d := range spamDomains {
		if strings.Contains(lowerURL, d) {
			return true
		}
	}
	lowerTitle := strings.ToLower(s.Title)
	if strings.Contains(lowerTitle, "who is hiring") && s.Source == "hackernews" {
		return true
	}

	switch s.Source {
	case "hackernews":
		return s.Score < 20
	case "reddit":
		return s.Score < 25
	case "lobsters":
		return s.Score < 5
	case "bluesky":
		return s.Score < 12
	default:
		return false
	}
}
