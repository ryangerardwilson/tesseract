package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/tesseract/internal/tmux"
	"github.com/ryangerardwilson/tesseract/internal/version"
)

func TestRunHelpDoesNotNeedTmux(t *testing.T) {
	var out bytes.Buffer
	var errOut bytes.Buffer

	code := Run([]string{"help"}, tmux.NewAPI(map[string]string{"HOME": t.TempDir()}), &out, &errOut)

	if code != 0 {
		t.Fatalf("unexpected code: %d stderr=%s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "tesseract open picker") {
		t.Fatalf("help missing command list:\n%s", out.String())
	}
}

func TestRunVersionDoesNotNeedTmux(t *testing.T) {
	var out bytes.Buffer
	var errOut bytes.Buffer

	code := Run([]string{"version"}, tmux.NewAPI(map[string]string{"HOME": t.TempDir()}), &out, &errOut)

	if code != 0 {
		t.Fatalf("unexpected code: %d stderr=%s", code, errOut.String())
	}
	if strings.TrimSpace(out.String()) != version.Version {
		t.Fatalf("unexpected version output: %q", out.String())
	}
}

func TestRunRejectsRemovedBareCommands(t *testing.T) {
	var out bytes.Buffer
	var errOut bytes.Buffer

	code := Run([]string{"restore"}, tmux.NewAPI(map[string]string{"HOME": t.TempDir()}), &out, &errOut)

	if code == 0 {
		t.Fatal("expected invalid command to fail")
	}
	if !strings.Contains(errOut.String(), "valid shape") {
		t.Fatalf("unexpected stderr: %s", errOut.String())
	}
}

func TestRunKMConfigSeedsFile(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("EDITOR", "/usr/bin/true")
	var out bytes.Buffer
	var errOut bytes.Buffer

	code := Run([]string{"km", "config"}, tmux.NewAPI(map[string]string{"HOME": t.TempDir()}), &out, &errOut)

	if code != 0 {
		t.Fatalf("unexpected code: %d stderr=%s", code, errOut.String())
	}
	target := filepath.Join(configHome, "km", "keyd.config")
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("expected config: %v", err)
	}
}

func TestRunInvokedAsKMPrintsTesseractVersion(t *testing.T) {
	var out bytes.Buffer
	var errOut bytes.Buffer

	code := RunInvoked("/usr/local/bin/km", []string{"version"}, tmux.NewAPI(map[string]string{"HOME": t.TempDir()}), &out, &errOut)

	if code != 0 {
		t.Fatalf("unexpected code: %d stderr=%s", code, errOut.String())
	}
	if strings.TrimSpace(out.String()) != version.Version {
		t.Fatalf("unexpected version output: %q", out.String())
	}
}

func TestRunInvokedAsMusicaPrintsTesseractVersion(t *testing.T) {
	var out bytes.Buffer
	var errOut bytes.Buffer

	code := RunInvoked("/usr/local/bin/musica", []string{"version"}, tmux.NewAPI(map[string]string{"HOME": t.TempDir()}), &out, &errOut)

	if code != 0 {
		t.Fatalf("unexpected code: %d stderr=%s", code, errOut.String())
	}
	if strings.TrimSpace(out.String()) != version.Version {
		t.Fatalf("unexpected version output: %q", out.String())
	}
}

func TestRunMusicaVersionDoesNotPrepareTmux(t *testing.T) {
	var out bytes.Buffer
	var errOut bytes.Buffer

	code := Run([]string{"musica", "version"}, tmux.NewAPI(map[string]string{"HOME": t.TempDir()}), &out, &errOut)

	if code != 0 {
		t.Fatalf("unexpected code: %d stderr=%s", code, errOut.String())
	}
	if strings.TrimSpace(out.String()) != version.Version {
		t.Fatalf("unexpected version output: %q", out.String())
	}
}

func TestRunKMHelpDoesNotPrepareTmux(t *testing.T) {
	var out bytes.Buffer
	var errOut bytes.Buffer

	code := Run([]string{"km"}, tmux.NewAPI(map[string]string{"HOME": t.TempDir()}), &out, &errOut)

	if code != 0 {
		t.Fatalf("unexpected code: %d stderr=%s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "tesseract km config") {
		t.Fatalf("help missing keyd command:\n%s", out.String())
	}
}

// desktopEnv points every path a desktop command reads into a temporary
// directory, with stub omarchy, hyprctl, s3, and tmux first on PATH. It
// returns the stub directory, where each stub logs its calls.
func desktopEnv(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"omarchy", "hyprctl", "s3", "tmux"} {
		script := "#!/bin/bash\necho \"$*\" >>\"" + filepath.Join(root, name+".log") + "\"\nexit 0\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "home", ".config"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "run"))
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("SQLX_ROOT", "")
	t.Setenv("SQLX_RUNTIME", "")
	return root
}

func TestRunListDesktopDoesNotTouchTmux(t *testing.T) {
	root := desktopEnv(t)
	var out bytes.Buffer
	var errOut bytes.Buffer

	code := Run([]string{"list", "desktop"}, tmux.NewAPI(map[string]string{"HOME": os.Getenv("HOME"), "PATH": os.Getenv("PATH")}), &out, &errOut)

	if code != 0 {
		t.Fatalf("unexpected code: %d stderr=%s", code, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(root, "tmux.log")); !os.IsNotExist(err) {
		t.Fatalf("list desktop ran tmux: %v", err)
	}
}

func TestHelpListsDesktopCommands(t *testing.T) {
	var out bytes.Buffer
	var errOut bytes.Buffer

	Run([]string{"help"}, tmux.NewAPI(map[string]string{"HOME": t.TempDir()}), &out, &errOut)

	for _, command := range []string{"tesseract set theme", "tesseract set font", "tesseract set background", "tesseract register bind", "tesseract register layer", "tesseract register plugin", "tesseract unregister bind", "tesseract unregister layer", "tesseract unregister plugin", "tesseract list desktop", "tesseract apply desktop", "tesseract apply theme", "tesseract snapshot desktop", "tesseract restore desktop"} {
		if !strings.Contains(out.String(), command) {
			t.Errorf("help is missing %q", command)
		}
		if !strings.Contains(usage, command) {
			t.Errorf("usage is missing %q", command)
		}
	}
}

func TestHelpListsToolCommands(t *testing.T) {
	var out bytes.Buffer
	var errOut bytes.Buffer

	Run([]string{"help"}, tmux.NewAPI(map[string]string{"HOME": t.TempDir()}), &out, &errOut)

	for _, command := range []string{"tesseract tool list", "tesseract tool snapshot", "tesseract tool apply", "tesseract tool set grok vim", "tesseract tool set codex theme", "tesseract tool bind claude", "tesseract tool bind codex", "tesseract tool unbind claude", "tesseract tool unbind codex"} {
		if !strings.Contains(out.String(), command) {
			t.Errorf("help is missing %q", command)
		}
		if !strings.Contains(usage, command) {
			t.Errorf("usage is missing %q", command)
		}
	}
}

func TestHelpListsReboot(t *testing.T) {
	var out bytes.Buffer
	var errOut bytes.Buffer

	Run([]string{"help"}, tmux.NewAPI(map[string]string{"HOME": t.TempDir()}), &out, &errOut)

	if !strings.Contains(out.String(), "tesseract reboot") || !strings.Contains(usage, "tesseract reboot") {
		t.Fatal("help or usage is missing tesseract reboot")
	}
}
