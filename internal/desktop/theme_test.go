package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// themeSource writes a theme directory with colors, an alacritty file, an
// executable hook, and a background.
func (e *testEnv) themeSource(opacity string) string {
	e.t.Helper()
	src := filepath.Join(e.t.TempDir(), "theme")
	e.write(filepath.Join(src, "colors.toml"), "background = \"#000000\"\n")
	e.write(filepath.Join(src, "alacritty.toml"), "[window]\nopacity = "+opacity+"\n")
	e.write(filepath.Join(src, "backgrounds", "0-mono-dark.png"), "png "+opacity)
	e.write(filepath.Join(src, "hooks", "tesseract-theme"), "#!/bin/bash\n")
	if err := os.Chmod(filepath.Join(src, "hooks", "tesseract-theme"), 0o755); err != nil {
		e.t.Fatal(err)
	}
	return src
}

// liveTesseract makes tesseract the live theme, its current copy holding a
// generated file, with the background link on the theme's background.
func (e *testEnv) liveTesseract() string {
	e.t.Helper()
	current := filepath.Join(e.home, ".local", "state", "omarchy", "current", "theme")
	e.write(filepath.Join(current, "foot.ini"), "generated\n")
	background := filepath.Join(current, "backgrounds", "0-mono-dark.png")
	e.liveLook("tesseract", "JetBrainsMono Nerd Font", background)
	return current
}

func TestApplyThemeWritesBothCopiesAndReloadsTheBackground(t *testing.T) {
	env := newEnv(t)
	current := env.liveTesseract()
	src := env.themeSource("0.1")
	installed := filepath.Join(env.home, ".config", "omarchy", "themes", "tesseract")

	out := env.mustRun("apply", "theme", src)

	for _, dest := range []string{installed, current} {
		if got := env.read(filepath.Join(dest, "alacritty.toml")); got != "[window]\nopacity = 0.1\n" {
			t.Fatalf("%s alacritty.toml = %q", dest, got)
		}
		if got := env.read(filepath.Join(dest, "backgrounds", "0-mono-dark.png")); got != "png 0.1" {
			t.Fatalf("%s background = %q", dest, got)
		}
		info, err := os.Stat(filepath.Join(dest, "hooks", "tesseract-theme"))
		if err != nil || info.Mode().Perm() != 0o755 {
			t.Fatalf("%s hook mode = %v, %v", dest, info, err)
		}
	}
	if got := env.read(filepath.Join(current, "foot.ini")); got != "generated\n" {
		t.Fatalf("a generated file was changed: %q", got)
	}
	background := filepath.Join(current, "backgrounds", "0-mono-dark.png")
	want := []string{"1|shell background setInstant " + background}
	if got := env.omarchyCalls(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("omarchy calls = %q, want %q", got, want)
	}
	if !strings.Contains(out, "reloaded background "+background) {
		t.Fatalf("out = %q", out)
	}
}

func TestApplyThemeLeavesAnotherLiveTheme(t *testing.T) {
	env := newEnv(t)
	other := filepath.Join(env.home, "Pictures", "sky.png")
	env.liveLook("tokyo-night", "JetBrainsMono Nerd Font", other)
	src := env.themeSource("0.2")

	out := env.mustRun("apply", "theme", src)

	installed := filepath.Join(env.home, ".config", "omarchy", "themes", "tesseract")
	if got := env.read(filepath.Join(installed, "alacritty.toml")); got != "[window]\nopacity = 0.2\n" {
		t.Fatalf("installed alacritty.toml = %q", got)
	}
	current := filepath.Join(env.home, ".local", "state", "omarchy", "current", "theme")
	if _, err := os.Stat(current); !os.IsNotExist(err) {
		t.Fatalf("the current copy of another theme was written: %v", err)
	}
	if got := env.omarchyCalls(); len(got) != 0 {
		t.Fatalf("omarchy calls = %q", got)
	}
	if !strings.Contains(out, "the live theme is not tesseract") {
		t.Fatalf("out = %q", out)
	}
}

func TestApplyThemeDoesNotReloadAnotherBackground(t *testing.T) {
	env := newEnv(t)
	env.liveTesseract()
	other := filepath.Join(env.home, "Pictures", "sky.png")
	env.liveLook("tesseract", "JetBrainsMono Nerd Font", other)

	env.mustRun("apply", "theme", env.themeSource("0.3"))

	if got := env.omarchyCalls(); len(got) != 0 {
		t.Fatalf("omarchy calls = %q", got)
	}
}

func TestApplyThemeRefusesADirectoryThatIsNotATheme(t *testing.T) {
	env := newEnv(t)
	src := filepath.Join(t.TempDir(), "theme")
	env.write(filepath.Join(src, "alacritty.toml"), "[window]\n")

	if code, _, errOut := env.run("apply", "theme", src); code == 0 || !strings.Contains(errOut, "is not a theme") {
		t.Fatalf("code = %d, stderr = %q", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(env.home, ".config", "omarchy", "themes", "tesseract")); !os.IsNotExist(err) {
		t.Fatalf("a refused theme was written: %v", err)
	}
}

func TestApplyThemeRefusesASymlink(t *testing.T) {
	env := newEnv(t)
	src := env.themeSource("0.4")
	if err := os.Symlink("/etc/passwd", filepath.Join(src, "passwd")); err != nil {
		t.Fatal(err)
	}

	if code, _, errOut := env.run("apply", "theme", src); code == 0 || !strings.Contains(errOut, "not a regular file") {
		t.Fatalf("code = %d, stderr = %q", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(env.home, ".config", "omarchy", "themes", "tesseract")); !os.IsNotExist(err) {
		t.Fatalf("a refused theme was written: %v", err)
	}
}

func TestApplyThemeIsADesktopCommand(t *testing.T) {
	if !IsCommand([]string{"apply", "theme"}) || !IsCommand([]string{"apply", "theme", "/x"}) {
		t.Fatal("apply theme is not a desktop command")
	}
	if IsCommand([]string{"list", "theme"}) {
		t.Fatal("list theme is a desktop command")
	}
}
