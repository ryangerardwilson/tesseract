package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryangerardwilson/tesseract/internal/appdb"
)

const entryLua = "dofile(\"/usr/share/omarchy/default/hypr/bootstrap.lua\")\nrequire(\"hypr.bindings\")\n"

// installedLua stands in for the tesseract.lua install.sh copies from git.
const installedLua = "-- installed from hypr/tesseract.lua\no.rebind(\"SUPER + B\", \"tesseract\", \"browser\")\n"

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

func TestRegisterAndUnregisterOfABindOrLayerAreRefused(t *testing.T) {
	env := newEnv(t)
	env.write(env.hypr("hyprland.lua"), entryLua)

	for _, argv := range [][]string{
		{"register", "bind", "SUPER + E", "uwsm-app", "--", "nautilus"},
		{"register", "layer", "widget-chrome", "blur=true"},
		{"unregister", "bind", "SUPER + E"},
		{"unregister", "layer", "widget-chrome"},
	} {
		code, _, errOut := env.run(argv...)
		if code == 0 || !strings.Contains(errOut, "hypr/tesseract.lua in the tesseract repo") {
			t.Fatalf("%v: code=%d stderr=%q", argv, code, errOut)
		}
	}
	if got := env.read(env.hypr("hyprland.lua")); got != entryLua {
		t.Fatalf("register edited hyprland.lua: %q", got)
	}
	if _, err := os.Stat(env.hypr("tesseract.lua")); !os.IsNotExist(err) {
		t.Fatalf("register wrote tesseract.lua: %v", err)
	}
	if _, err := os.Stat(env.dbPath()); !os.IsNotExist(err) {
		t.Fatalf("register wrote the record: %v", err)
	}
	if lines := env.log("omarchy"); len(lines) != 0 {
		t.Fatalf("register ran omarchy: %q", lines)
	}
}

func TestApplyGuardsTheEntryOnceAndLeavesTesseractLua(t *testing.T) {
	env := newEnv(t)
	env.write(env.hypr("hyprland.lua"), strings.TrimSuffix(entryLua, "\n"))
	env.write(env.hypr("tesseract.lua"), installedLua)

	env.mustRun("apply", "desktop")
	env.mustRun("apply", "desktop")

	if got := env.read(env.hypr("tesseract.lua")); got != installedLua {
		t.Fatalf("apply changed tesseract.lua:\n%s", got)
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
		t.Fatalf("apply wrote more than the guard: %v", entries)
	}
}

func TestApplyDoesNotCreateTesseractLua(t *testing.T) {
	env := newEnv(t)
	env.write(env.hypr("hyprland.lua"), entryLua)

	env.mustRun("apply", "desktop")

	if _, err := os.Stat(env.hypr("tesseract.lua")); !os.IsNotExist(err) {
		t.Fatalf("apply wrote tesseract.lua: %v", err)
	}
}

func TestApplyReportsConfigErrorsAfterTheGuard(t *testing.T) {
	env := newEnv(t)
	env.write(env.hypr("hyprland.lua"), entryLua)
	env.write(env.hypr("tesseract.lua"), "-- BROKEN\n")

	code, _, errOut := env.run("apply", "desktop")

	if code == 0 || !strings.Contains(errOut, "tesseract.lua:1: BROKEN") {
		t.Fatalf("code=%d stderr=%q, want the config errors", code, errOut)
	}
	if got := env.read(env.hypr("tesseract.lua")); got != "-- BROKEN\n" {
		t.Fatalf("apply changed tesseract.lua: %q", got)
	}
}

func TestOpenDropsTheRowsThatMovedIntoGit(t *testing.T) {
	env := newEnv(t)
	env.mustRun("register", "plugin", "acme.weather", weatherURL)
	legacy := "CREATE TABLE hypr_override (id integer primary key, kind text not null, key text not null, value text not null);\n" +
		"INSERT INTO hypr_override (kind, key, value) VALUES ('bind', 'SUPER + E', 'nautilus');\n" +
		"INSERT INTO desktop_setting (name, value) VALUES ('keyd_config', '[main]\n');\n"
	if err := appdb.Exec(env.dbPath(), legacy); err != nil {
		t.Fatal(err)
	}

	got := env.mustRun("list", "desktop")

	if got != "plugin\tacme.weather\t"+weatherURL+"\n" {
		t.Fatalf("list desktop = %q", got)
	}
	var rows []struct {
		N int `json:"n"`
	}
	if err := appdb.QueryJSON(env.dbPath(), "SELECT COUNT(*) AS n FROM sqlite_master WHERE name = 'hypr_override'", &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].N != 0 {
		t.Fatalf("hypr_override remains: %v", rows)
	}
	if n := len(env.log("s3")); n < 2 {
		t.Fatalf("the cleaned record was not published again: %q", env.log("s3"))
	}
}

func TestApplyHoldsTheLockAndReleasesIt(t *testing.T) {
	env := newEnv(t)
	env.write(env.hypr("hyprland.lua"), entryLua)

	env.mustRun("apply", "desktop")

	if got := env.log("locked"); !containsLine(got, "restart hyprctl") {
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
	if got := env.read(env.hypr("hyprland.lua")); got != entryLua {
		t.Fatalf("apply ran under another lock: %q", got)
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

func TestApplyLeavesHyprlandWhenTheRecordCannotBeFetched(t *testing.T) {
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
	if got := env.read(env.hypr("hyprland.lua")); got != entryLua {
		t.Fatalf("hyprland.lua = %q", got)
	}
	if lines := env.log("omarchy"); len(lines) != 0 {
		t.Fatalf("apply ran omarchy without a record: %q", lines)
	}
}
