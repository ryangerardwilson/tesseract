package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// omarchyCalls is the omarchy log without the read-only queries and the
// hook installs.
func (e *testEnv) omarchyCalls() []string {
	var calls []string
	for _, line := range e.log("omarchy") {
		if strings.Contains(line, "|font current") || strings.Contains(line, "|font list") ||
			strings.Contains(line, "|theme dir ") || strings.Contains(line, "|plugin list") ||
			strings.Contains(line, "|hook install ") {
			continue
		}
		calls = append(calls, line)
	}
	return calls
}

func (e *testEnv) settings() string {
	return e.mustRun("list", "desktop")
}

func TestSetThemeWritesTheRowOnlyAfterOmarchySucceeds(t *testing.T) {
	env := newEnv(t)
	env.write(filepath.Join(env.stub, "fail-theme-set"), "Theme not found\n")

	if code, _, _ := env.run("set", "theme", "Tokyo Night"); code == 0 {
		t.Fatal("a failed omarchy theme set succeeded")
	}
	if got := env.settings(); got != "" {
		t.Fatalf("a failed set wrote %q", got)
	}

	os.Remove(filepath.Join(env.stub, "fail-theme-set"))
	env.mustRun("set", "theme", "Tokyo Night")

	if got := env.settings(); got != "setting\ttheme\ttokyo-night\n" {
		t.Fatalf("record = %q", got)
	}
	if !containsLine(env.log("omarchy"), "1|theme set Tokyo Night") {
		t.Fatalf("omarchy calls = %q", env.log("omarchy"))
	}
}

func TestSetThemeFromInstallsAndRecordsTheSource(t *testing.T) {
	env := newEnv(t)
	url := "https://github.com/example/omarchy-ember-theme.git"

	env.mustRun("set", "theme", "ember", "--from", url)

	want := []string{"1|theme install " + url}
	if got := env.omarchyCalls(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("omarchy calls = %q, want %q", got, want)
	}
	if got := env.settings(); got != "setting\ttheme\tember\nsetting\ttheme_source\t"+url+"\n" {
		t.Fatalf("record = %q", got)
	}

	env.mustRun("set", "theme", "ember")
	if got := env.settings(); !strings.Contains(got, "theme_source") {
		t.Fatalf("setting the same theme dropped its source: %q", got)
	}
	env.mustRun("set", "theme", "nord")
	if got := env.settings(); got != "setting\ttheme\tnord\n" {
		t.Fatalf("another theme kept the old source: %q", got)
	}
	if code, _, errOut := env.run("set", "theme", "ember", "--from", "/tmp/not-a-git-url"); code == 0 || !strings.Contains(errOut, "git URL") {
		t.Fatalf("a local --from was accepted: code=%d stderr=%q", code, errOut)
	}
}

func TestSetFontAndBackgroundGoThroughOmarchy(t *testing.T) {
	env := newEnv(t)
	env.write(filepath.Join(env.stub, "fonts"), "Hack\nJetBrainsMono Nerd Font\n")
	image := filepath.Join(env.home, "Pictures", "sky.png")
	env.write(image, "image")

	env.mustRun("set", "font", "JetBrainsMono Nerd Font")
	env.mustRun("set", "background", image)
	if code, _, _ := env.run("set", "font", "Comic Mono"); code == 0 {
		t.Fatal("a font Omarchy refused was recorded")
	}

	want := "setting\tbackground\t" + image + "\nsetting\tfont\tJetBrainsMono Nerd Font\n"
	if got := env.settings(); got != want {
		t.Fatalf("record = %q, want %q", got, want)
	}
	calls := env.omarchyCalls()
	if !containsLine(calls, "1|font set JetBrainsMono Nerd Font") || !containsLine(calls, "1|theme bg set "+image) {
		t.Fatalf("omarchy calls = %q", calls)
	}
}

func TestApplySetsOnlyTheLookThatDrifted(t *testing.T) {
	env := newEnv(t)
	env.write(env.hypr("hyprland.lua"), entryLua)
	env.write(filepath.Join(env.stub, "fonts"), "Hack\n")
	image := filepath.Join(env.home, "Pictures", "sky.png")
	env.liveLook("nord", "Hack", image)
	env.mustRun("snapshot", "desktop")

	env.mustRun("apply", "desktop")
	if calls := env.omarchyCalls(); strings.Join(calls, "\n") != "1|restart hyprctl" {
		t.Fatalf("a matching desktop was changed: %q", calls)
	}

	// The menu picks another theme, which brings that theme's background.
	themeImage := filepath.Join(env.stub, "theme-background")
	env.liveLook("tokyo-night", "Hack", themeImage)
	os.Remove(filepath.Join(env.stub, "omarchy.log"))

	env.mustRun("apply", "desktop")

	want := []string{"1|theme set nord", "1|theme bg set " + image}
	if got := env.omarchyCalls(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("omarchy calls = %q, want %q", got, want)
	}
}

func TestIsGitURL(t *testing.T) {
	for source, want := range map[string]bool{
		"https://github.com/acme/omarchy-weather.git": true,
		"git@github.com:acme/omarchy-weather.git":     true,
		"ssh://git@host/acme/weather":                 true,
		"/tmp/plugins/weather":                        false,
		"./weather":                                   false,
		"weather@2:local/path":                        true,
		"plugins/a@b:c":                               false,
	} {
		if got := isGitURL(source); got != want {
			t.Errorf("isGitURL(%q) = %v, want %v", source, got, want)
		}
	}
}
