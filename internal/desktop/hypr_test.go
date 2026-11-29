package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const entryLua = "dofile(\"/usr/share/omarchy/default/hypr/bootstrap.lua\")\nrequire(\"hypr.bindings\")\n"

func (e *testEnv) hypr(name string) string {
	return filepath.Join(e.config, "hypr", name)
}

func (e *testEnv) count(name, line string) int {
	n := 0
	for _, got := range e.log(name) {
		if got == line {
			n++
		}
	}
	return n
}

func TestRegisterWritesTheRowWithoutTouchingHyprland(t *testing.T) {
	env := newEnv(t)
	env.write(env.hypr("hyprland.lua"), entryLua)

	env.mustRun("register", "bind", "SUPER + E", "uwsm-app", "--", "nautilus")
	env.mustRun("register", "layer", "widget-chrome", "blur=true", "ignore_alpha=0.45")

	if got := env.read(env.hypr("hyprland.lua")); got != entryLua {
		t.Fatalf("register edited hyprland.lua: %q", got)
	}
	if _, err := os.Stat(env.hypr("tesseract.lua")); !os.IsNotExist(err) {
		t.Fatalf("register rendered tesseract.lua: %v", err)
	}
	if lines := env.log("omarchy"); len(lines) != 0 {
		t.Fatalf("register ran omarchy: %q", lines)
	}
	want := "bind\tSUPER + E\tuwsm-app -- nautilus\nlayer\twidget-chrome\tblur=true ignore_alpha=0.45\n"
	if got := env.mustRun("list", "desktop"); got != want {
		t.Fatalf("list desktop = %q, want %q", got, want)
	}
}

func TestApplyRendersOverridesAndGuardsTheEntryOnce(t *testing.T) {
	env := newEnv(t)
	env.write(env.hypr("hyprland.lua"), strings.TrimSuffix(entryLua, "\n"))
	env.mustRun("register", "bind", "SUPER + E", "notify-send", `"hi"`)
	env.mustRun("register", "layer", "widget-chrome", "blur=true", "ignore_alpha=0.45", "animation=slide")

	env.mustRun("apply", "desktop")
	env.mustRun("apply", "desktop")

	want := luaHeader +
		`o.rebind("SUPER + E", "tesseract", "notify-send \"hi\"")` + "\n" +
		`hl.layer_rule({ match = { namespace = "widget-chrome" }, blur = true, ignore_alpha = 0.45, animation = "slide" })` + "\n"
	if got := env.read(env.hypr("tesseract.lua")); got != want {
		t.Fatalf("tesseract.lua =\n%s\nwant\n%s", got, want)
	}
	if got := env.read(env.hypr("hyprland.lua")); got != entryLua+guardLine+"\n" {
		t.Fatalf("hyprland.lua = %q", got)
	}
	if n := env.count("omarchy", "1|restart hyprctl"); n != 1 {
		t.Fatalf("reloaded %d times, want once for one change: %q", n, env.log("omarchy"))
	}
	if n := env.count("hyprctl", "1|configerrors"); n != 1 {
		t.Fatalf("configerrors ran %d times: %q", n, env.log("hyprctl"))
	}
	entries, err := os.ReadDir(filepath.Join(env.config, "hypr"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("apply wrote more than tesseract.lua and the guard: %v", entries)
	}
}

func TestUnregisterDropsTheOverrideOnTheNextApply(t *testing.T) {
	env := newEnv(t)
	env.write(env.hypr("hyprland.lua"), entryLua)
	env.mustRun("register", "bind", "SUPER + E", "nautilus")
	env.mustRun("apply", "desktop")

	env.mustRun("unregister", "bind", "SUPER + E")
	env.mustRun("apply", "desktop")

	if got := env.read(env.hypr("tesseract.lua")); got != luaHeader {
		t.Fatalf("tesseract.lua = %q", got)
	}
	if code, _, errOut := env.run("unregister", "bind", "SUPER + E"); code == 0 || !strings.Contains(errOut, "no bind SUPER + E") {
		t.Fatalf("unregistering a missing bind: code=%d stderr=%q", code, errOut)
	}
}

func TestConfigErrorsBringThePreviousFileBack(t *testing.T) {
	for _, previous := range []string{"-- kept\n", ""} {
		t.Run(fmt.Sprintf("previous=%q", previous), func(t *testing.T) {
			env := newEnv(t)
			env.write(env.hypr("hyprland.lua"), entryLua)
			if previous != "" {
				env.write(env.hypr("tesseract.lua"), previous)
			}
			env.mustRun("register", "bind", "SUPER + E", "echo", "BROKEN")

			code, _, errOut := env.run("apply", "desktop")

			if code == 0 || !strings.Contains(errOut, "tesseract.lua:1: BROKEN") {
				t.Fatalf("code=%d stderr=%q, want the config errors", code, errOut)
			}
			data, err := os.ReadFile(env.hypr("tesseract.lua"))
			if previous == "" && !os.IsNotExist(err) {
				t.Fatalf("a rejected first render was kept: %q %v", data, err)
			}
			if previous != "" && string(data) != previous {
				t.Fatalf("tesseract.lua = %q, want %q", data, previous)
			}
			if n := env.count("omarchy", "1|restart hyprctl"); n != 2 {
				t.Fatalf("reloaded %d times, want 2: %q", n, env.log("omarchy"))
			}
		})
	}
}

func TestApplyHoldsTheLockAndReleasesIt(t *testing.T) {
	env := newEnv(t)
	env.write(env.hypr("hyprland.lua"), entryLua)
	env.mustRun("register", "bind", "SUPER + E", "nautilus")

	env.mustRun("apply", "desktop")

	if got := env.log("locked"); len(got) != 1 || got[0] != "restart hyprctl" {
		t.Fatalf("omarchy calls under the lock = %q", got)
	}
	if _, err := os.Stat(LockPath()); !os.IsNotExist(err) {
		t.Fatalf("lock was left behind: %v", err)
	}
}

func TestApplyRefusesALiveLockAndTakesOverAStaleOne(t *testing.T) {
	env := newEnv(t)
	env.write(env.hypr("hyprland.lua"), entryLua)
	env.write(LockPath(), fmt.Sprintf("%d\n", os.Getpid()))

	if code, _, errOut := env.run("apply", "desktop"); code == 0 || !strings.Contains(errOut, "another tesseract is applying") {
		t.Fatalf("code=%d stderr=%q, want a held lock", code, errOut)
	}
	if _, err := os.Stat(env.hypr("tesseract.lua")); !os.IsNotExist(err) {
		t.Fatalf("apply ran under another lock: %v", err)
	}

	env.write(LockPath(), "999999999\n")
	env.mustRun("apply", "desktop")
}

func TestApplyNeedsHyprlandLua(t *testing.T) {
	env := newEnv(t)

	code, _, errOut := env.run("apply", "desktop")

	if code == 0 || !strings.Contains(errOut, "does not create it") {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if _, err := os.Stat(env.hypr("hyprland.lua")); !os.IsNotExist(err) {
		t.Fatalf("apply created hyprland.lua: %v", err)
	}
}

func TestApplyLeavesTesseractLuaWhenTheRecordCannotBeFetched(t *testing.T) {
	env := newEnv(t)
	env.write(env.hypr("hyprland.lua"), entryLua)
	env.write(env.hypr("tesseract.lua"), "-- kept\n")
	env.write(filepath.Join(env.stub, "s3-get-error"), "connection refused\n")

	code, _, errOut := env.run("apply", "desktop")

	if code == 0 || !strings.Contains(errOut, "connection refused") {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got := env.read(env.hypr("tesseract.lua")); got != "-- kept\n" {
		t.Fatalf("tesseract.lua = %q", got)
	}
	if lines := env.log("omarchy"); len(lines) != 0 {
		t.Fatalf("apply ran omarchy without a record: %q", lines)
	}
}

func TestRegisterLayerRejectsARuleThatIsNotKeyValue(t *testing.T) {
	for _, words := range [][]string{{}, {"blur"}, {"match=x"}, {"Blur=true"}, {"blur="}} {
		env := newEnv(t)
		argv := append([]string{"register", "layer", "widget-chrome"}, words...)
		if code, _, _ := env.run(argv...); code == 0 {
			t.Fatalf("%v was accepted", words)
		}
	}
}

func TestLuaQuoteEscapesControlBytes(t *testing.T) {
	if got := luaQuote("a\"b\\c\nd\x01"); got != `"a\"b\\c\nd\001"` {
		t.Fatalf("luaQuote = %s", got)
	}
}
