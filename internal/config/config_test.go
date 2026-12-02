package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeBasePath(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"/", ""},
		{"   ", ""},
		{"fomo-radar", "/fomo-radar"},
		{"/fomo-radar/", "/fomo-radar"},
		{" /sub/path/ ", "/sub/path"},
	}
	for _, tc := range cases {
		if got := NormalizeBasePath(tc.in); got != tc.want {
			t.Fatalf("NormalizeBasePath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestLoadDotEnvRespectsOSEnv(t *testing.T) {
	tmp := t.TempDir()
	envPath := filepath.Join(tmp, ".env")
	content := `# comment line
FOMO_TEST_SITE="https://fomo.example.dev"
FOMO_TEST_QUOTED='ygoc95'
FOMO_TEST_EXISTING=from_dotenv
`
	if err := os.WriteFile(envPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("FOMO_TEST_EXISTING", "from_os")
	t.Cleanup(func() {
		_ = os.Unsetenv("FOMO_TEST_SITE")
		_ = os.Unsetenv("FOMO_TEST_QUOTED")
	})

	if err := loadDotEnv(envPath); err != nil {
		t.Fatalf("loadDotEnv: %v", err)
	}

	if got := os.Getenv("FOMO_TEST_SITE"); got != "https://fomo.example.dev" {
		t.Fatalf("FOMO_TEST_SITE = %q, want https://fomo.example.dev", got)
	}
	if got := os.Getenv("FOMO_TEST_QUOTED"); got != "ygoc95" {
		t.Fatalf("FOMO_TEST_QUOTED = %q, want ygoc95", got)
	}
	if got := os.Getenv("FOMO_TEST_EXISTING"); got != "from_os" {
		t.Fatalf("OS env var was overwritten: got %q, want from_os", got)
	}
}
