package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// stubTesseract logs each run, with the applying variable, to
// $STUB/tesseract.log.
const stubTesseract = `#!/bin/bash
echo "${TESSERACT_DESKTOP_APPLYING:-}|$*" >>"$STUB/tesseract.log"
`

func (e *testEnv) stubTesseract() {
	e.t.Helper()
	bin := strings.SplitN(os.Getenv("PATH"), ":", 2)[0]
	if err := os.WriteFile(filepath.Join(bin, "tesseract"), []byte(stubTesseract), 0o755); err != nil {
		e.t.Fatal(err)
	}
}

func TestApplyInstallsTheHooksThroughOmarchyOnce(t *testing.T) {
	env := newEnv(t)
	env.write(env.hypr("hyprland.lua"), entryLua)

	env.mustRun("apply", "desktop")
	env.mustRun("apply", "desktop")

	staged := filepath.Join(env.runtime, "tesseract-desktop", "hook", "tesseract-desktop")
	for _, hookType := range []string{"post-update", "theme-set", "font-set"} {
		if n := env.count("omarchy", "1|hook install "+hookType+" "+staged); n != 1 {
			t.Errorf("%s was installed %d times: %q", hookType, n, env.log("omarchy"))
		}
		installed := filepath.Join(env.home, ".config", "omarchy", "hooks", hookType+".d", "tesseract-desktop")
		if got := env.read(installed); got != hookScript {
			t.Errorf("%s hook = %q", hookType, got)
		}
	}
	if strings.Contains(hookScript, "snapshot") {
		t.Fatal("the hook snapshots the menu into the record")
	}
}

func TestHookExitsWhileTesseractIsApplying(t *testing.T) {
	env := newEnv(t)
	env.stubTesseract()
	script := filepath.Join(env.stub, "hook")
	env.write(script, hookScript)
	runHook := func(extra ...string) {
		t.Helper()
		cmd := exec.Command("bash", script, "nord")
		cmd.Env = append(os.Environ(), extra...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("hook failed: %v %s", err, out)
		}
	}

	runHook(ApplyingEnv + "=1")
	env.write(LockPath(), "1\n")
	runHook()
	if lines := env.log("tesseract"); len(lines) != 0 {
		t.Fatalf("the hook chased tesseract's own write: %q", lines)
	}

	os.Remove(LockPath())
	runHook()
	if got := env.log("tesseract"); len(got) != 1 || got[0] != "|apply desktop" {
		t.Fatalf("tesseract calls = %q", got)
	}
}

func TestAMenuChangeIsSetBackAndApplyDoesNotChaseItself(t *testing.T) {
	env := newEnv(t)
	env.stubTesseract()
	env.write(env.hypr("hyprland.lua"), entryLua)
	env.write(filepath.Join(env.stub, "fonts"), "Hack\n")
	env.liveLook("nord", "Hack", filepath.Join(env.home, "bg.png"))
	env.mustRun("snapshot", "desktop")
	env.mustRun("apply", "desktop")

	// The menu runs omarchy theme set without tesseract, and its hook asks
	// tesseract to apply the record.
	menu := exec.Command("omarchy", "theme", "set", "tokyo-night")
	if out, err := menu.CombinedOutput(); err != nil {
		t.Fatalf("menu theme set: %v %s", err, out)
	}
	if got := env.log("tesseract"); len(got) != 1 || got[0] != "|apply desktop" {
		t.Fatalf("the theme-set hook ran %q", got)
	}

	// That apply sets the row back; its own theme-set hook stays quiet.
	env.mustRun("apply", "desktop")
	if theme, _ := liveTheme(); theme != "nord" {
		t.Fatalf("live theme = %q, want the recorded nord", theme)
	}
	env.mustRun("set", "font", "Hack")
	if got := env.log("tesseract"); len(got) != 1 {
		t.Fatalf("tesseract's own writes ran the hook: %q", got)
	}
}
