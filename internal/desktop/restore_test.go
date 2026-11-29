package desktop

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (e *testEnv) restore() (Restored, string, error) {
	e.t.Helper()
	var errOut strings.Builder
	restored, err := Restore(io.Discard, &errOut)
	return restored, errOut.String(), err
}

// newMachine is a record made elsewhere and published to s3, fetched by a
// machine with none of the look applied.
func newMachine(t *testing.T) *testEnv {
	t.Helper()
	env := newEnv(t)
	env.write(env.hypr("hyprland.lua"), entryLua)
	env.write(filepath.Join(env.stub, "fonts"), "Hack\n")
	image := filepath.Join(env.home, "Pictures", "sky.png")
	env.write(image, "image")
	env.mustRun("set", "theme", "ember", "--from", "https://github.com/example/omarchy-ember-theme.git")
	env.mustRun("set", "font", "Hack")
	env.mustRun("set", "background", image)
	env.mustRun("register", "plugin", "acme.weather", weatherURL)
	env.mustRun("register", "bind", "SUPER + E", "nautilus")
	if err := RecordKeydConfig("[main]\ncapslock = esc\n", io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{env.dbPath(), filepath.Join(env.stub, "font"), filepath.Join(env.stub, "omarchy.log"),
		filepath.Join(env.home, ".local"), filepath.Join(env.home, ".config", "omarchy")} {
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
	}
	env.write(filepath.Join(env.stub, "plugins-after-add.json"), `[{"id":"acme.weather","enabled":true}]`)
	return env
}

func TestRestoreRebuildsANewMachineInOrder(t *testing.T) {
	env := newMachine(t)

	restored, errOut, err := env.restore()

	if err != nil || restored.Failed != nil {
		t.Fatalf("restore: %v %v\n%s", err, restored.Failed, errOut)
	}
	if restored.KeydConfig != "[main]\ncapslock = esc\n" {
		t.Fatalf("keyd config = %q", restored.KeydConfig)
	}
	image := filepath.Join(env.home, "Pictures", "sky.png")
	want := []string{
		"1|theme install https://github.com/example/omarchy-ember-theme.git",
		"1|font set Hack",
		"1|theme bg set " + image,
		"1|plugin add " + weatherURL + " --enable --yes",
		"1|restart hyprctl",
	}
	calls := env.omarchyCalls()
	if strings.Join(calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("omarchy calls =\n%s\nwant\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
	}
	if got := env.read(env.hypr("tesseract.lua")); !strings.Contains(got, `o.rebind("SUPER + E"`) {
		t.Fatalf("tesseract.lua = %q", got)
	}
	if _, err := os.Stat(hookPath("post-update")); err != nil {
		t.Fatalf("restore left no post-update hook: %v", err)
	}
}

func TestRestoreSetsAnInstalledThemeWithoutInstalling(t *testing.T) {
	env := newMachine(t)
	if err := os.MkdirAll(filepath.Join(env.home, ".config", "omarchy", "themes", "ember"), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, errOut, err := env.restore(); err != nil {
		t.Fatalf("restore: %v\n%s", err, errOut)
	}
	calls := env.omarchyCalls()
	if len(calls) == 0 || calls[0] != "1|theme set ember" {
		t.Fatalf("omarchy calls = %q", calls)
	}
	for _, call := range calls {
		if strings.Contains(call, "theme install") {
			t.Fatalf("an installed theme was installed again: %q", calls)
		}
	}
}

func TestRestoreStopsWhenTheRecordedFontIsMissing(t *testing.T) {
	env := newMachine(t)
	env.write(filepath.Join(env.stub, "fonts"), "DejaVu Sans Mono\n")

	_, _, err := env.restore()

	if err == nil || !strings.Contains(err.Error(), `the recorded font "Hack" is not installed`) {
		t.Fatalf("restore error = %v", err)
	}
	for _, call := range env.omarchyCalls() {
		if !strings.Contains(call, "theme install") {
			t.Fatalf("restore went on past the missing font: %q", env.omarchyCalls())
		}
	}
	if _, err := os.Stat(env.hypr("tesseract.lua")); !os.IsNotExist(err) {
		t.Fatalf("restore rendered Hyprland after the missing font: %v", err)
	}
}

func TestRestoreFailsWithoutTheRecordAndKeepsTesseractLua(t *testing.T) {
	env := newMachine(t)
	env.write(env.hypr("tesseract.lua"), "-- kept\n")
	env.write(filepath.Join(env.stub, "s3-get-error"), "connection refused\n")

	_, _, err := env.restore()

	if err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("restore error = %v", err)
	}
	if got := env.read(env.hypr("tesseract.lua")); got != "-- kept\n" {
		t.Fatalf("tesseract.lua = %q", got)
	}
	if calls := env.omarchyCalls(); len(calls) != 0 {
		t.Fatalf("restore ran omarchy without a record: %q", calls)
	}
}

func TestListDesktopShowsTheKeydConfigSize(t *testing.T) {
	env := newEnv(t)
	if err := RecordKeydConfig("[main]\n", io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := env.mustRun("list", "desktop"); got != "setting\tkeyd_config\t7 bytes\n" {
		t.Fatalf("list desktop = %q", got)
	}
}
