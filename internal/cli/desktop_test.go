package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/tesseract/internal/tmux"
)

// restoreStubs replace omarchy, hyprctl, s3, and the commands km apply runs
// (sudo, pacman) with scripts that append "<name> <args>" to one call log,
// so the order across them is visible. sudo runs nothing it is given.
func restoreStubs(t *testing.T) (root string, calls func() []string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("km apply skips sudo as root and would install into /etc/keyd")
	}
	root = desktopEnv(t)
	log := filepath.Join(root, "calls.log")
	bin := strings.SplitN(os.Getenv("PATH"), ":", 2)[0]
	scripts := map[string]string{
		"omarchy": `case "$1 $2" in
"font list") echo Hack ;;
"plugin list") echo '[]' ;;
"theme dir") echo "$HOME/.config/omarchy/themes/$3" ;;
esac`,
		"hyprctl": ``,
		"s3":      ``,
		"sudo":    ``,
		"pacman":  ``,
	}
	for name, body := range scripts {
		script := "#!/bin/bash\necho \"" + name + " $*\" >>\"" + log + "\"\n" + body + "\nexit 0\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	hypr := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "hypr", "hyprland.lua")
	if err := os.MkdirAll(filepath.Dir(hypr), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hypr, []byte("require(\"hypr.bindings\")\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, func() []string {
		data, _ := os.ReadFile(log)
		return strings.Split(strings.TrimSpace(string(data)), "\n")
	}
}

func runDesktopCLI(t *testing.T, argv ...string) (int, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	api := tmux.NewAPI(map[string]string{"HOME": os.Getenv("HOME"), "PATH": os.Getenv("PATH")})
	code := Run(argv, api, &out, &errOut)
	return code, out.String() + errOut.String()
}

func keydConfigPath() string {
	return filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "km", "keyd.config")
}

func indexOf(calls []string, prefix string) int {
	for i, call := range calls {
		if strings.HasPrefix(call, prefix) {
			return i
		}
	}
	return -1
}

func TestKMApplyRecordsTheConfigAfterItSucceeds(t *testing.T) {
	_, _ = restoreStubs(t)
	if err := os.MkdirAll(filepath.Dir(keydConfigPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keydConfigPath(), []byte("[main]\ncapslock = esc\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, output := runDesktopCLI(t, "km", "apply"); code != 0 {
		t.Fatalf("km apply: %d %s", code, output)
	}

	if _, output := runDesktopCLI(t, "list", "desktop"); !strings.Contains(output, "setting\tkeyd_config\t22 bytes") {
		t.Fatalf("km apply was not recorded: %q", output)
	}
}

func TestRestoreDesktopEndsWithKMApplyAndWritesAMissingKeydConfig(t *testing.T) {
	_, calls := restoreStubs(t)
	for _, argv := range [][]string{
		{"set", "theme", "ember", "--from", "https://github.com/example/omarchy-ember-theme.git"},
		{"set", "font", "Hack"},
		{"register", "bind", "SUPER + E", "nautilus"},
	} {
		if code, output := runDesktopCLI(t, argv...); code != 0 {
			t.Fatalf("%v: %d %s", argv, code, output)
		}
	}
	if err := os.MkdirAll(filepath.Dir(keydConfigPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keydConfigPath(), []byte("[main]\ncapslock = esc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, output := runDesktopCLI(t, "km", "apply"); code != 0 {
		t.Fatalf("km apply: %d %s", code, output)
	}
	if err := os.Remove(keydConfigPath()); err != nil {
		t.Fatal(err)
	}
	start := len(calls())

	code, output := runDesktopCLI(t, "restore", "desktop")

	if code != 0 {
		t.Fatalf("restore desktop: %d %s", code, output)
	}
	got := calls()[start:]
	order := []string{"omarchy theme install", "omarchy font list", "omarchy font set Hack", "omarchy restart hyprctl", "omarchy hook install", "sudo install -Dm644"}
	last := -1
	for _, prefix := range order {
		i := indexOf(got, prefix)
		if i <= last {
			t.Fatalf("%q is out of order in\n%s", prefix, strings.Join(got, "\n"))
		}
		last = i
	}
	data, err := os.ReadFile(keydConfigPath())
	if err != nil || string(data) != "[main]\ncapslock = esc\n" {
		t.Fatalf("keyd.config = %q %v", data, err)
	}
	if indexOf(got, "tmux") >= 0 {
		t.Fatalf("restore desktop ran tmux: %q", got)
	}
}

func TestRestoreDesktopKeepsAnExistingKeydConfig(t *testing.T) {
	_, calls := restoreStubs(t)
	if err := os.MkdirAll(filepath.Dir(keydConfigPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keydConfigPath(), []byte("[main]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, output := runDesktopCLI(t, "km", "apply"); code != 0 {
		t.Fatalf("km apply: %d %s", code, output)
	}
	if err := os.WriteFile(keydConfigPath(), []byte("# edited on this machine\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, output := runDesktopCLI(t, "restore", "desktop"); code != 0 {
		t.Fatalf("restore desktop: %d %s", code, output)
	}

	if data, _ := os.ReadFile(keydConfigPath()); string(data) != "# edited on this machine\n" {
		t.Fatalf("restore overwrote keyd.config: %q", data)
	}
	if n := strings.Count(strings.Join(calls(), "\n"), "sudo install -Dm644"); n != 2 {
		t.Fatalf("km apply ran %d times, want once each", n)
	}
}

func TestRestoreDesktopStopsBeforeKMApplyWhenTheFontIsMissing(t *testing.T) {
	_, calls := restoreStubs(t)
	if code, output := runDesktopCLI(t, "set", "font", "Comic Mono"); code != 0 {
		t.Fatalf("set font: %d %s", code, output)
	}
	if err := os.MkdirAll(filepath.Dir(keydConfigPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keydConfigPath(), []byte("[main]\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, output := runDesktopCLI(t, "restore", "desktop")

	if code == 0 || !strings.Contains(output, `"Comic Mono" is not installed`) {
		t.Fatalf("restore desktop: %d %s", code, output)
	}
	for _, call := range calls() {
		if strings.HasPrefix(call, "sudo") || strings.HasPrefix(call, "omarchy restart") {
			t.Fatalf("restore went on past the missing font: %q", calls())
		}
	}
}

func TestToolCommandsDoNotReachTheDesktop(t *testing.T) {
	root := desktopEnv(t)
	home := os.Getenv("HOME")
	config := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(config), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte("theme = \"mono-dark\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	code, out := runDesktopCLI(t, "tool", "set", "codex", "theme", "ansi")

	if code != 0 {
		t.Fatalf("tool set exited %d: %s", code, out)
	}
	if data, _ := os.ReadFile(config); string(data) != "theme = \"ansi\"\n" {
		t.Fatalf("config.toml = %q", data)
	}
	for _, name := range []string{"omarchy.log", "tmux.log"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatalf("tool set ran %s: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "tesseract-desktop")); !os.IsNotExist(err) {
		t.Fatalf("tool set opened the desktop record: %v", err)
	}
}

func TestSetThemeForAToolIsNotADesktopShape(t *testing.T) {
	root := desktopEnv(t)

	code, out := runDesktopCLI(t, "set", "codex", "theme", "ansi")

	if code == 0 {
		t.Fatalf("set codex theme exited 0: %s", out)
	}
	if _, err := os.Stat(filepath.Join(root, "omarchy.log")); !os.IsNotExist(err) {
		t.Fatalf("set codex theme ran omarchy: %v", err)
	}
}
