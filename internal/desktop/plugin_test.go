package desktop

import (
	"path/filepath"
	"strings"
	"testing"
)

const weatherURL = "https://github.com/acme/omarchy-weather.git"

func TestRegisterPluginWritesIDAndSource(t *testing.T) {
	env := newEnv(t)
	local := filepath.Join(env.home, "plugins", "clock")

	env.mustRun("register", "plugin", "acme.weather", weatherURL)
	env.mustRun("register", "plugin", "acme.clock", local)

	want := "plugin\tacme.clock\t" + local + "\nplugin\tacme.weather\t" + weatherURL + "\n"
	if got := env.mustRun("list", "desktop"); got != want {
		t.Fatalf("list desktop = %q, want %q", got, want)
	}
	if lines := env.log("omarchy"); len(lines) != 0 {
		t.Fatalf("register plugin ran omarchy: %q", lines)
	}
	if code, _, _ := env.run("register", "plugin", "acme.weather"); code == 0 {
		t.Fatal("a plugin without a source was accepted")
	}

	env.mustRun("unregister", "plugin", "acme.clock")
	if got := env.mustRun("list", "desktop"); got != "plugin\tacme.weather\t"+weatherURL+"\n" {
		t.Fatalf("after unregister: %q", got)
	}
}

func TestApplyEnablesPluginsThroughOmarchy(t *testing.T) {
	env := newEnv(t)
	env.write(env.hypr("hyprland.lua"), entryLua)
	env.write(filepath.Join(env.stub, "plugins.json"),
		`[{"id":"acme.clock","enabled":false},{"id":"acme.radio","enabled":true}]`)
	env.write(filepath.Join(env.stub, "plugins-after-add.json"),
		`[{"id":"acme.clock","enabled":true},{"id":"acme.radio","enabled":true},{"id":"acme.weather","enabled":true}]`)
	env.mustRun("register", "plugin", "acme.clock", filepath.Join(env.home, "plugins", "clock"))
	env.mustRun("register", "plugin", "acme.radio", "git@github.com:acme/radio.git")
	env.mustRun("register", "plugin", "acme.weather", weatherURL)

	env.mustRun("apply", "desktop")

	want := []string{"1|plugin enable acme.clock", "1|plugin add " + weatherURL + " --enable --yes", "1|restart hyprctl"}
	if got := env.omarchyCalls(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("omarchy calls = %q, want %q", got, want)
	}
}

func TestAPluginOmarchyCannotAddFailsApplyAfterTheOtherSteps(t *testing.T) {
	env := newEnv(t)
	env.write(env.hypr("hyprland.lua"), entryLua)
	env.mustRun("register", "plugin", "acme.clock", filepath.Join(env.home, "plugins", "clock"))
	env.mustRun("register", "plugin", "acme.weather", weatherURL)
	env.mustRun("register", "bind", "SUPER + E", "nautilus")

	code, _, errOut := env.run("apply", "desktop")

	if code == 0 || !strings.Contains(errOut, "plugin acme.clock: not installed") {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if !strings.Contains(errOut, "plugin acme.weather: omarchy plugin add "+weatherURL+" added no plugin") {
		t.Fatalf("an add that brought no plugin was not reported: %q", errOut)
	}
	if got := env.read(env.hypr("tesseract.lua")); !strings.Contains(got, "SUPER + E") {
		t.Fatalf("a plugin failure stopped the Hyprland step: %q", got)
	}
}
