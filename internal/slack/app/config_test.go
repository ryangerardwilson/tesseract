package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSlackConfigReadsTheDeskFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SLK_MODEL", "")
	t.Setenv("SLK_GROK", "")
	t.Setenv("SLK_GLM", "")
	t.Setenv("SLK_CONFIG", "")
	t.Setenv("SLK_BROWSER", "")
	dir := filepath.Join(home, ".config", "tesseract")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "model = \"grok-4\"\nrefresh = \"15m\"\nbrowser = \"/tmp/browser\"\naccounts = \"/tmp/accounts.json\"\ngrok = \"/tmp/grok\"\n"
	if err := os.WriteFile(filepath.Join(dir, "slack.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := loadSlackConfig()
	if cfg.Model != "grok-4" || cfg.Refresh != "15m" || cfg.Browser != "/tmp/browser" || cfg.Accounts != "/tmp/accounts.json" || cfg.Grok != "/tmp/grok" {
		t.Fatalf("config %#v", cfg)
	}
	if RefreshEvery() != 15*time.Minute {
		t.Fatalf("refresh %s", RefreshEvery())
	}
	deps := depsFromEnv()
	if deps.Model != "grok-4" || deps.Grok != "/tmp/grok" || deps.ConfigPath != "/tmp/accounts.json" || browserBin() != "/tmp/browser" {
		t.Fatalf("deps %#v browser %s", deps, browserBin())
	}
	t.Setenv("SLK_MODEL", "grok-3")
	t.Setenv("SLK_GLM", "/bin/glm")
	t.Setenv("SLK_BROWSER", "/bin/other")
	t.Setenv("SLK_CONFIG", "/tmp/env.json")
	deps = depsFromEnv()
	if deps.Model != "grok-3" || deps.Grok != "/bin/glm" || deps.ConfigPath != "/tmp/env.json" || browserBin() != "/bin/other" {
		t.Fatalf("env deps %#v browser %s", deps, browserBin())
	}
	t.Setenv("SLK_GROK", "/bin/grok")
	if got := depsFromEnv().Grok; got != "/bin/grok" {
		t.Fatalf("SLK_GROK = %s", got)
	}
}

func TestSlackConfigDefaultsWhenTheFileIsAbsent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SLK_MODEL", "")
	t.Setenv("SLK_GROK", "")
	t.Setenv("SLK_GLM", "")
	t.Setenv("SLK_CONFIG", "")
	t.Setenv("SLK_BROWSER", "")
	cfg := loadSlackConfig()
	if cfg.Model != defaultGrokModel || cfg.Refresh != "30m" || cfg.Grok != "" || cfg.Browser != "/usr/bin/chromium" || cfg.Accounts != "" {
		t.Fatalf("defaults %#v", cfg)
	}
	if RefreshEvery() != 30*time.Minute {
		t.Fatalf("refresh %s", RefreshEvery())
	}
	deps := depsFromEnv()
	if deps.Model != defaultGrokModel || deps.Grok != "grok" || browserBin() != "/usr/bin/chromium" {
		t.Fatalf("deps %#v browser %s", deps, browserBin())
	}
}

func TestRefreshEveryIgnoresABadDuration(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".config", "tesseract")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "slack.toml"), []byte("refresh = \"30min\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if RefreshEvery() != 30*time.Minute {
		t.Fatalf("refresh %s", RefreshEvery())
	}
}
