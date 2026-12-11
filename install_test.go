package tesseract_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeExecutable(t *testing.T, path string, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

// fakeCommit is the commit the fake binaries embed.
const fakeCommit = "1111111111111111111111111111111111111111"

// fakeGit stands in for git, so the installer's checks of this checkout do
// not depend on its real state. FAKE_GIT_STATUS is what status prints, and
// merge-base refuses the commit FAKE_GIT_OFF_MAIN names.
const fakeGit = `#!/usr/bin/env bash
[[ "${1:-}" == -C ]] && shift 2
case "${1:-}" in
  status) printf '%s' "${FAKE_GIT_STATUS:-}" ;;
  merge-base) [[ " $* " == *" ${FAKE_GIT_OFF_MAIN:-none} "* ]] && exit 1 ;;
esac
exit 0
`

func runInstaller(t *testing.T, homeDir string, pathPrefix string, args ...string) string {
	t.Helper()
	out, err := tryInstaller(t, homeDir, pathPrefix, args...)
	if err != nil {
		t.Fatalf("installer failed: %v\n%s", err, out)
	}
	return out
}

func tryInstaller(t *testing.T, homeDir string, pathPrefix string, args ...string) (string, error) {
	t.Helper()
	installer, err := filepath.Abs("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	gitDir := t.TempDir()
	writeExecutable(t, filepath.Join(gitDir, "git"), fakeGit)
	cmd := exec.Command("/usr/bin/bash", append([]string{installer}, args...)...)
	env := make([]string, 0, len(os.Environ())+4)
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "BASH_ENV=") || strings.HasPrefix(entry, "HOME=") || strings.HasPrefix(entry, "PATH=") || strings.HasPrefix(entry, "TESSERACT_INSTALL_ACTIVATE_THEME=") || strings.HasPrefix(entry, "TESSERACT_INSTALL_LOGIN_THEME=") {
			continue
		}
		env = append(env, entry)
	}
	env = append(env, "HOME="+homeDir)
	env = append(env, "TESSERACT_INSTALL_ACTIVATE_THEME=0")
	env = append(env, "TESSERACT_INSTALL_LOGIN_THEME=0")
	if os.Getenv("TESSERACT_FAKE_COMMIT") == "" {
		env = append(env, "TESSERACT_FAKE_COMMIT="+fakeCommit)
	}
	if os.Getenv("TM_INSTALL_ACTIVATE_SYSTEMD") == "" {
		env = append(env, "TM_INSTALL_ACTIVATE_SYSTEMD=0")
	}
	if pathPrefix != "" {
		env = append(env, "PATH="+pathPrefix+":"+gitDir+":/usr/bin:/bin")
	} else {
		env = append(env, "PATH="+gitDir+":/usr/bin:/bin")
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestInstallerVersionPrintsLatestRelease(t *testing.T) {
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	homeDir := filepath.Join(tmp, "home")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(binDir, "curl"), "#!/usr/bin/env bash\nif [[ \"$*\" == *\"releases/latest\"* ]]; then\n  printf 'https://github.com/ryangerardwilson/tesseract/releases/tag/v0.1.21\\n'\n  exit 0\nfi\necho unexpected curl call >&2\nexit 1\n")

	out := runInstaller(t, homeDir, binDir, "version")

	if strings.TrimSpace(out) != "0.1.21" {
		t.Fatalf("unexpected version output: %q", out)
	}
}

func TestInstallerLocalBinaryInstallWritesManagedFiles(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sourceBinary := filepath.Join(homeDir, "source-tesseract")
	writeExecutable(t, sourceBinary, `#!/usr/bin/env bash
set -euo pipefail
case "${1:-}" in
  version)
    printf '0.0.0\n'
    ;;
  __commit)
    printf '%s\n' "$TESSERACT_FAKE_COMMIT"
    ;;
  __install-assets)
    mkdir -p "$2/quickshell/session-picker"
    printf 'picker\n' > "$2/quickshell/session-picker/shell.qml"
    mkdir -p "$2/tmux/tmux.conf.d" "$2/tmux/scripts"
    printf 'source-file ~/.config/tmux/tmux.conf.d/*.conf\n' > "$2/tmux/tmux.conf"
    ;;
  __render-tmux-config)
    mkdir -p "$(dirname "$2")"
    printf 'key=%s launcher=%s\n' "$3" "$4" > "$2"
    ;;
  *)
    printf 'tesseract:%s\n' "$*"
    ;;
esac
`)

	legacy := filepath.Join(homeDir, ".tm", "state")
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "kept"), []byte("row"), 0o644); err != nil {
		t.Fatal(err)
	}

	out := runInstaller(t, homeDir, "", "from", sourceBinary, "tmux", "key", "F8")

	internalBinary := filepath.Join(homeDir, ".tesseract", "bin", "tesseract")
	publicLauncher := filepath.Join(homeDir, ".local", "bin", "tesseract")
	configPath := filepath.Join(homeDir, ".config", "tmux", "tmux.conf")
	if _, err := os.Stat(internalBinary); err != nil {
		t.Fatalf("internal binary missing: %v", err)
	}
	kept, err := os.ReadFile(filepath.Join(homeDir, ".tesseract", "state", "kept"))
	if err != nil || string(kept) != "row" {
		t.Fatalf("legacy state was not moved: %v %q", err, kept)
	}
	if _, err := os.Stat(filepath.Join(homeDir, ".tm")); !os.IsNotExist(err) {
		t.Fatalf("legacy home remains: %v", err)
	}
	link, err := os.Readlink(filepath.Join(homeDir, ".local", "bin", "tm"))
	if err != nil || link != "tesseract" {
		t.Fatalf("compat launcher: %v %q", err, link)
	}
	kmLink, err := os.Readlink(filepath.Join(homeDir, ".local", "bin", "km"))
	if err != nil || kmLink != "tesseract" {
		t.Fatalf("km launcher: %v %q", err, kmLink)
	}
	musicaLink, err := os.Readlink(filepath.Join(homeDir, ".local", "bin", "musica"))
	if err != nil || musicaLink != "tesseract" {
		t.Fatalf("musica launcher: %v %q", err, musicaLink)
	}
	if _, err := os.Stat(publicLauncher); err != nil {
		t.Fatalf("public launcher missing: %v", err)
	}
	launcherText, err := os.ReadFile(publicLauncher)
	if err != nil || !strings.Contains(string(launcherText), `exec -a "$0"`) {
		t.Fatalf("launcher does not keep its invocation name: %v\n%s", err, launcherText)
	}
	if _, err := os.Stat(filepath.Join(homeDir, ".tesseract", "app", "quickshell", "session-picker", "shell.qml")); err != nil {
		t.Fatalf("asset missing: %v", err)
	}
	config, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(config), "key=F8") || !strings.Contains(string(config), publicLauncher) {
		t.Fatalf("unexpected tmux config:\n%s", config)
	}
	if !strings.Contains(out, "Manually add to ~/.bashrc if needed: export PATH="+filepath.Join(homeDir, ".local", "bin")+":$PATH") {
		t.Fatalf("missing manual PATH guidance:\n%s", out)
	}
}

func TestInstallerInstallsTheTesseractThemeAndRemovesRgwos(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	rgwos := filepath.Join(homeDir, ".config", "omarchy", "themes", "rgwos")
	if err := os.MkdirAll(rgwos, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rgwos, "colors.toml"), []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hookDir := filepath.Join(homeDir, ".config", "omarchy", "hooks", "theme-set.d")
	if err := os.MkdirAll(hookDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hookDir, "rgwos-theme-set"), []byte("#!/bin/bash\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	sourceBinary := filepath.Join(homeDir, "source-tesseract")
	writeExecutable(t, sourceBinary, `#!/usr/bin/env bash
set -euo pipefail
case "${1:-}" in
  version)
    printf '0.0.0\n'
    ;;
  __commit)
    printf '%s\n' "$TESSERACT_FAKE_COMMIT"
    ;;
  __install-assets)
    mkdir -p "$2/quickshell/session-picker" "$2/tmux/tmux.conf.d" "$2/tmux/scripts"
    printf 'picker\n' > "$2/quickshell/session-picker/shell.qml"
    printf 'source-file ~/.config/tmux/tmux.conf.d/*.conf\n' > "$2/tmux/tmux.conf"
    ;;
  __render-tmux-config)
    mkdir -p "$(dirname "$2")"
    : > "$2"
    ;;
  *)
    exit 0
    ;;
esac
`)

	_ = runInstaller(t, homeDir, "", "from", sourceBinary)

	theme := filepath.Join(homeDir, ".config", "omarchy", "themes", "tesseract")
	if _, err := os.Stat(filepath.Join(theme, ".git")); !os.IsNotExist(err) {
		t.Fatalf("installed theme contains .git: %v", err)
	}
	alacritty, err := os.ReadFile(filepath.Join(theme, "alacritty.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"transparent_background_colors = true", "size = 7", "opacity = 0.1"} {
		if !strings.Contains(string(alacritty), want) {
			t.Fatalf("alacritty.toml missing %q", want)
		}
	}
	if _, err := os.Stat(rgwos); !os.IsNotExist(err) {
		t.Fatalf("rgwos theme remains: %v", err)
	}
	if _, err := os.Stat(filepath.Join(hookDir, "rgwos-theme-set")); !os.IsNotExist(err) {
		t.Fatalf("rgwos hook remains: %v", err)
	}
	hook, err := os.ReadFile(filepath.Join(hookDir, "tesseract-theme"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(hook), `== "tesseract"`) || !strings.Contains(string(hook), "rgwos-ensure-chromium") {
		t.Fatalf("theme hook:\n%s", hook)
	}
}

func TestInstallerActivatesTmSnapshotTimer(t *testing.T) {
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	homeDir := filepath.Join(tmp, "home")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(tmp, "systemctl.log")
	t.Setenv("TM_INSTALL_ACTIVATE_SYSTEMD", "1")
	t.Setenv("SYSTEMCTL_LOG", logPath)
	writeExecutable(t, filepath.Join(binDir, "systemctl"), `#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >> "$SYSTEMCTL_LOG"
`)

	sourceBinary := filepath.Join(homeDir, "source-tesseract")
	writeExecutable(t, sourceBinary, `#!/usr/bin/env bash
set -euo pipefail
case "${1:-}" in
  version)
    printf '0.0.0\n'
    ;;
  __commit)
    printf '%s\n' "$TESSERACT_FAKE_COMMIT"
    ;;
  __install-assets)
    mkdir -p "$2/tmux/tmux.conf.d" "$2/tmux/scripts" "$2/quickshell/session-picker"
    printf 'source-file ~/.config/tmux/tmux.conf.d/*.conf\n' > "$2/tmux/tmux.conf"
    ;;
  __render-tmux-config)
    mkdir -p "$(dirname "$2")"
    : > "$2"
    ;;
  *)
    exit 0
    ;;
esac
`)

	_ = runInstaller(t, homeDir, binDir, "from", sourceBinary)

	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read systemctl log: %v", err)
	}
	commands := string(log)
	for _, want := range []string{
		"--user daemon-reload",
		"--user enable tesseract-restore.service tesseract-snapshot.timer",
		"--user reset-failed tesseract-restore.service tesseract-snapshot.service",
		"--user start tesseract-restore.service",
		"--user start tesseract-snapshot.timer",
		"--user enable tesseract-display.service",
		"--user restart tesseract-display.service",
	} {
		if !strings.Contains(commands, want) {
			t.Fatalf("missing systemctl command %q in:\n%s", want, commands)
		}
	}
	if !strings.Contains(commands, "disable --now tm-restore.service tm-snapshot.timer") {
		t.Fatalf("installer left the previous units enabled:\n%s", commands)
	}
	if !strings.Contains(commands, "disable --now rgw-slack-quickshell-plugin.timer") || !strings.Contains(commands, "enable tesseract-slack.timer") {
		t.Fatalf("slack timer was not switched:\n%s", commands)
	}
	if strings.Contains(commands, "start tesseract-slack") {
		t.Fatalf("installer started a slack refresh:\n%s", commands)
	}
	slackTimer, err := os.ReadFile(filepath.Join(homeDir, ".config", "systemd", "user", "tesseract-slack.timer"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(slackTimer), "OnUnitActiveSec=30min") {
		t.Fatalf("slack timer:\n%s", slackTimer)
	}
	slackService, err := os.ReadFile(filepath.Join(homeDir, ".config", "systemd", "user", "tesseract-slack.service"))
	if err != nil || !strings.Contains(string(slackService), "ExecStart=%h/.local/bin/tesseract slack refresh") {
		t.Fatalf("slack service: %v\n%s", err, slackService)
	}
	bins, err := os.ReadDir(filepath.Join(homeDir, ".local", "bin"))
	if err != nil {
		t.Fatal(err)
	}
	for _, bin := range bins {
		if strings.Contains(bin.Name(), "slack") {
			t.Fatalf("installer wrote a slack binary: %s", bin.Name())
		}
	}

	timer, err := os.ReadFile(filepath.Join(homeDir, ".config", "systemd", "user", "tesseract-snapshot.timer"))
	if err != nil {
		t.Fatalf("read snapshot timer: %v", err)
	}
	for _, want := range []string{"OnActiveSec=15min", "OnUnitActiveSec=15min", "WantedBy=timers.target"} {
		if !strings.Contains(string(timer), want) {
			t.Fatalf("snapshot timer missing %q:\n%s", want, timer)
		}
	}
	restore, err := os.ReadFile(filepath.Join(homeDir, ".config", "systemd", "user", "tesseract-restore.service"))
	if err != nil {
		t.Fatalf("read restore service: %v", err)
	}
	if !strings.Contains(string(restore), "After=graphical-session-pre.target") {
		t.Fatalf("restore service missing session PATH order:\n%s", restore)
	}
	display, err := os.ReadFile(filepath.Join(homeDir, ".config", "systemd", "user", "tesseract-display.service"))
	if err != nil {
		t.Fatalf("read display service: %v", err)
	}
	for _, want := range []string{"ExecStart=%h/.local/bin/tesseract display watch", "Restart=always", "PartOf=graphical-session.target", "ConditionEnvironment=HYPRLAND_INSTANCE_SIGNATURE", "WantedBy=graphical-session.target"} {
		if !strings.Contains(string(display), want) {
			t.Fatalf("display service missing %q:\n%s", want, display)
		}
	}
	service, err := os.ReadFile(filepath.Join(homeDir, ".config", "systemd", "user", "tesseract-slack.service"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(service), "ExecStart=%h/.local/bin/tesseract slack refresh") {
		t.Fatalf("slack service:\n%s", service)
	}
}

func TestInstallerMapsSlackRefreshToSystemd(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"15m", "15min"},
		{"15min", "15min"},
		{"2h", "2h"},
	} {
		tmp := t.TempDir()
		homeDir := filepath.Join(tmp, "home")
		if err := os.MkdirAll(filepath.Join(homeDir, ".config", "tesseract"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(homeDir, ".config", "tesseract", "slack.toml"), []byte("refresh = \""+tc.raw+"\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		sourceBinary := filepath.Join(homeDir, "source-tesseract")
		writeExecutable(t, sourceBinary, "#!/usr/bin/env bash\nset -euo pipefail\ncase \"${1:-}\" in\n  version) printf '0.0.0\\n' ;;\n  __commit) printf '%s\\n' \"$TESSERACT_FAKE_COMMIT\" ;;\n  __install-assets) mkdir -p \"$2/tmux/tmux.conf.d\" \"$2/tmux/scripts\" \"$2/quickshell/session-picker\"; printf 'source-file ~/.config/tmux/tmux.conf.d/*.conf\\n' > \"$2/tmux/tmux.conf\" ;;\n  __render-tmux-config) mkdir -p \"$(dirname \"$2\")\"; : > \"$2\" ;;\n  *) exit 0 ;;\nesac\n")
		_ = runInstaller(t, homeDir, "", "from", sourceBinary)
		timer, err := os.ReadFile(filepath.Join(homeDir, ".config", "systemd", "user", "tesseract-slack.timer"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(timer), "OnUnitActiveSec="+tc.want+"\n") {
			t.Fatalf("refresh %s timer:\n%s", tc.raw, timer)
		}
	}
}

// minimalBinary is a fake tesseract that installs nothing but what the
// installer needs to finish.
const minimalBinary = "#!/usr/bin/env bash\nset -euo pipefail\ncase \"${1:-}\" in\n  version) printf '0.0.0\\n' ;;\n  __commit) printf '%s\\n' \"$TESSERACT_FAKE_COMMIT\" ;;\n  __install-assets) mkdir -p \"$2/tmux/tmux.conf.d\" \"$2/tmux/scripts\" \"$2/quickshell/session-picker\"; printf 'source-file ~/.config/tmux/tmux.conf.d/*.conf\\n' > \"$2/tmux/tmux.conf\" ;;\n  __render-tmux-config) mkdir -p \"$(dirname \"$2\")\"; : > \"$2\" ;;\n  *) exit 0 ;;\nesac\n"

func installerHome(t *testing.T) (homeDir, sourceBinary string) {
	t.Helper()
	homeDir = filepath.Join(t.TempDir(), "home")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sourceBinary = filepath.Join(homeDir, "source-tesseract")
	writeExecutable(t, sourceBinary, minimalBinary)
	return homeDir, sourceBinary
}

func TestInstallerFromBinaryRefusesABinaryWithoutACommit(t *testing.T) {
	homeDir, sourceBinary := installerHome(t)
	t.Setenv("TESSERACT_FAKE_COMMIT", "none")

	out, err := tryInstaller(t, homeDir, "", "from", sourceBinary)

	if err == nil || !strings.Contains(out, "embeds no commit") {
		t.Fatalf("err = %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(homeDir, ".tesseract", "bin", "tesseract")); !os.IsNotExist(err) {
		t.Fatalf("a binary with no commit was installed: %v", err)
	}
}

func TestInstallerFromBinaryRefusesACommitNotOnMain(t *testing.T) {
	homeDir, sourceBinary := installerHome(t)
	t.Setenv("FAKE_GIT_OFF_MAIN", fakeCommit)

	out, err := tryInstaller(t, homeDir, "", "from", sourceBinary)

	if err == nil || !strings.Contains(out, fakeCommit+" is not on origin/main") {
		t.Fatalf("err = %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(homeDir, ".tesseract", "bin", "tesseract")); !os.IsNotExist(err) {
		t.Fatalf("a binary off main was installed: %v", err)
	}
}

func TestInstallerRefusesUncommittedOwnedFiles(t *testing.T) {
	homeDir, sourceBinary := installerHome(t)
	t.Setenv("FAKE_GIT_STATUS", " M hypr/tesseract.lua\n")

	out, err := tryInstaller(t, homeDir, "", "from", sourceBinary)

	if err == nil || !strings.Contains(out, "land them on origin/main") {
		t.Fatalf("err = %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(homeDir, ".config", "hypr", "tesseract.lua")); !os.IsNotExist(err) {
		t.Fatalf("an uncommitted tesseract.lua was installed: %v", err)
	}
}

func TestInstallerInstallsTheOwnedFilesWithHomeExpanded(t *testing.T) {
	homeDir, sourceBinary := installerHome(t)

	_ = runInstaller(t, homeDir, "", "from", sourceBinary)

	source, err := os.ReadFile(filepath.Join("hypr", "tesseract.lua"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), "@HOME@") || strings.Contains(string(source), "/home/") {
		t.Fatalf("hypr/tesseract.lua must name the home as @HOME@:\n%s", source)
	}
	lua, err := os.ReadFile(filepath.Join(homeDir, ".config", "hypr", "tesseract.lua"))
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.ReplaceAll(string(source), "@HOME@", homeDir); string(lua) != want {
		t.Fatalf("tesseract.lua =\n%s\nwant\n%s", lua, want)
	}
	for rel, dest := range map[string]string{
		"hypr/launch-chromium-devtools.sh": filepath.Join(homeDir, ".config", "hypr", "launch-chromium-devtools.sh"),
		"claude/keybindings.json":          filepath.Join(homeDir, ".claude", "keybindings.json"),
	} {
		want, err := os.ReadFile(rel)
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(dest)
		if err != nil || string(got) != string(want) {
			t.Fatalf("%s = %q %v", dest, got, err)
		}
	}
	info, err := os.Stat(filepath.Join(homeDir, ".config", "hypr", "launch-chromium-devtools.sh"))
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("launcher mode = %v %v", info, err)
	}
}

func TestOwnedFilesHoldNoHomePathOrSecret(t *testing.T) {
	for _, rel := range []string{"hypr/tesseract.lua", "hypr/launch-chromium-devtools.sh", "claude/keybindings.json", "keyd/keyd.config"} {
		data, err := os.ReadFile(rel)
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{"/home/", "PRIVATE KEY", "token", "secret", "password"} {
			if strings.Contains(strings.ToLower(string(data)), strings.ToLower(bad)) {
				t.Errorf("%s holds %q", rel, bad)
			}
		}
	}
}
