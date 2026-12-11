package cli

import (
	"bytes"
	"os"
	"os/exec"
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

// gitRun runs git in dir with a fixed identity and no user config.
func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// keydCheckout is a tesseract checkout holding keyd/keyd.config, committed,
// with origin/main at HEAD.
func keydCheckout(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	source := filepath.Join(dir, "keyd", "keyd.config")
	if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("[main]\ncapslock = esc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "init", "-q", "-b", "main")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-qm", "keyd")
	gitRun(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	return dir
}

func indexOf(calls []string, prefix string) int {
	for i, call := range calls {
		if strings.HasPrefix(call, prefix) {
			return i
		}
	}
	return -1
}

func TestKMApplyInstallsTheCheckoutFileOnlyFromMain(t *testing.T) {
	_, calls := restoreStubs(t)
	checkout := keydCheckout(t)
	source := filepath.Join(checkout, "keyd", "keyd.config")

	if code, output := runDesktopCLI(t, "km", "apply", checkout); code != 0 {
		t.Fatalf("km apply: %d %s", code, output)
	}
	if indexOf(calls(), "sudo install -Dm644 "+source+" /etc/keyd/sticky_keys.conf") < 0 {
		t.Fatalf("km apply did not install the checkout file: %q", calls())
	}
	if _, output := runDesktopCLI(t, "list", "desktop"); strings.Contains(output, "keyd_config") {
		t.Fatalf("km apply wrote the keyd config into the record: %q", output)
	}

	start := len(calls())
	if err := os.WriteFile(source, []byte("[main]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, output := runDesktopCLI(t, "km", "apply", checkout); code == 0 || !strings.Contains(output, "uncommitted changes") {
		t.Fatalf("km apply of an edited file: %d %s", code, output)
	}
	gitRun(t, checkout, "commit", "-qam", "ahead of main")
	if code, output := runDesktopCLI(t, "km", "apply", checkout); code == 0 || !strings.Contains(output, "not on origin/main") {
		t.Fatalf("km apply of a commit not on main: %d %s", code, output)
	}
	if got := calls()[start:]; indexOf(got, "sudo") >= 0 {
		t.Fatalf("a refused km apply ran %q", got)
	}
}

func TestKMApplyRefusesOutsideACheckout(t *testing.T) {
	_, calls := restoreStubs(t)
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))

	code, output := runDesktopCLI(t, "km", "apply", dir)

	if code == 0 || !strings.Contains(output, "not inside a git worktree") {
		t.Fatalf("km apply: %d %s", code, output)
	}
	if indexOf(calls(), "sudo") >= 0 {
		t.Fatalf("a refused km apply ran %q", calls())
	}
}

func TestKMConfigOpensTheCheckoutFile(t *testing.T) {
	desktopEnv(t)
	checkout := keydCheckout(t)
	t.Setenv("EDITOR", "/usr/bin/true")

	if code, output := runDesktopCLI(t, "km", "config", checkout); code != 0 {
		t.Fatalf("km config: %d %s", code, output)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "km", "keyd.config")); !os.IsNotExist(err) {
		t.Fatalf("km config wrote ~/.config/km/keyd.config: %v", err)
	}
}

func TestRestoreDesktopEndsWithKMApplyFromTheWorkingCheckout(t *testing.T) {
	_, calls := restoreStubs(t)
	checkout := keydCheckout(t)
	t.Chdir(checkout)
	for _, argv := range [][]string{
		{"set", "theme", "ember", "--from", "https://github.com/example/omarchy-ember-theme.git"},
		{"set", "font", "Hack"},
	} {
		if code, output := runDesktopCLI(t, argv...); code != 0 {
			t.Fatalf("%v: %d %s", argv, code, output)
		}
	}
	start := len(calls())

	code, output := runDesktopCLI(t, "restore", "desktop")

	if code != 0 {
		t.Fatalf("restore desktop: %d %s", code, output)
	}
	got := calls()[start:]
	order := []string{"omarchy theme install", "omarchy font list", "omarchy font set Hack", "omarchy restart hyprctl", "omarchy hook install", "sudo install -Dm644 " + filepath.Join(checkout, "keyd", "keyd.config")}
	last := -1
	for _, prefix := range order {
		i := indexOf(got, prefix)
		if i <= last {
			t.Fatalf("%q is out of order in\n%s", prefix, strings.Join(got, "\n"))
		}
		last = i
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "km", "keyd.config")); !os.IsNotExist(err) {
		t.Fatalf("restore wrote ~/.config/km/keyd.config: %v", err)
	}
	if indexOf(got, "tmux") >= 0 {
		t.Fatalf("restore desktop ran tmux: %q", got)
	}
}

func TestRestoreDesktopFailsWhenKMApplyIsRefused(t *testing.T) {
	_, calls := restoreStubs(t)
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	t.Chdir(dir)

	code, output := runDesktopCLI(t, "restore", "desktop")

	if code == 0 || !strings.Contains(output, "km apply: ") {
		t.Fatalf("restore desktop: %d %s", code, output)
	}
	if indexOf(calls(), "sudo") >= 0 {
		t.Fatalf("restore installed a keyd config: %q", calls())
	}
}

func TestRestoreDesktopStopsBeforeKMApplyWhenTheFontIsMissing(t *testing.T) {
	_, calls := restoreStubs(t)
	t.Chdir(keydCheckout(t))
	if code, output := runDesktopCLI(t, "set", "font", "Comic Mono"); code != 0 {
		t.Fatalf("set font: %d %s", code, output)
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

func TestCommitPrintsAFullHashOrNothing(t *testing.T) {
	var out bytes.Buffer
	if err := writeCommit(&out); err != nil {
		t.Fatal(err)
	}
	got := strings.TrimSpace(out.String())
	if got != "" && len(got) != 40 {
		t.Fatalf("__commit printed %q", got)
	}
}
