package app

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SlackConfig is ~/.config/tesseract/slack.toml. Empty fields keep the defaults.
// Accounts is the Slack account file. Empty uses the c3po slack config.
type SlackConfig struct {
	Model    string
	Refresh  string
	Browser  string
	Accounts string
	Grok     string
}

func defaultSlackConfig() SlackConfig {
	return SlackConfig{Model: defaultGrokModel, Refresh: "30m", Browser: "/usr/bin/chromium"}
}

func loadSlackConfig() SlackConfig {
	cfg := defaultSlackConfig()
	home, err := os.UserHomeDir()
	if err != nil {
		return cfg
	}
	data, err := os.ReadFile(filepath.Join(home, ".config", "tesseract", "slack.toml"))
	if err != nil {
		return cfg
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || !strings.Contains(line, "=") {
			continue
		}
		key, value, _ := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"`)
		if value == "" {
			continue
		}
		switch key {
		case "model":
			cfg.Model = value
		case "refresh":
			cfg.Refresh = value
		case "browser":
			cfg.Browser = value
		case "accounts":
			cfg.Accounts = value
		case "grok":
			cfg.Grok = value
		}
	}
	return cfg
}

// RefreshEvery is the desk timer interval from config. An unreadable value is 30 minutes.
func RefreshEvery() time.Duration {
	d, err := time.ParseDuration(loadSlackConfig().Refresh)
	if err != nil || d <= 0 {
		return 30 * time.Minute
	}
	return d
}
