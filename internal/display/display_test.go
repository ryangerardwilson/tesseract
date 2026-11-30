package display

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

const (
	laptopOnly   = `[{"id":0,"name":"eDP-1","mirrorOf":"none"}]`
	hdmiMirrored = `[{"id":0,"name":"eDP-1","mirrorOf":"none"},{"id":1,"name":"HDMI-A-1","mirrorOf":"0"}]`
	hdmiPinned   = `[{"id":0,"name":"eDP-1","mirrorOf":"none"},{"id":1,"name":"HDMI-A-1","mirrorOf":"none"}]`
	twoMirrored  = `[{"id":0,"name":"eDP-1","mirrorOf":"none"},{"id":2,"name":"DP-2","mirrorOf":"0"},{"id":1,"name":"HDMI-A-1","mirrorOf":"0"}]`
	twoPinned    = `[{"id":0,"name":"eDP-1","mirrorOf":"none"},{"id":2,"name":"DP-2","mirrorOf":"1"},{"id":1,"name":"HDMI-A-1","mirrorOf":"none"}]`
	dpOnly       = `[{"id":0,"name":"eDP-1","mirrorOf":"none"},{"id":3,"name":"DP-1","mirrorOf":"0"}]`
)

// fakeHyprctl is the stub hyprctl: it serves one monitors reply and records
// every other call. It never reaches a live Hyprland.
type fakeHyprctl struct {
	mu       sync.Mutex
	monitors string
	refuse   string
	writes   []string
	wrote    chan struct{}
}

func (f *fakeHyprctl) run(args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if reflect.DeepEqual(args, []string{"monitors", "all", "-j"}) {
		return []byte(f.monitors), nil
	}
	if len(args) != 2 || (args[0] != "eval" && args[0] != "dispatch") {
		return []byte("unknown request\n"), errors.New("exit status 1")
	}
	f.writes = append(f.writes, args[0]+" "+args[1])
	if f.wrote != nil {
		f.wrote <- struct{}{}
	}
	if f.refuse != "" && strings.Contains(args[1], f.refuse) {
		return []byte("error: refused\n"), errors.New("exit status 7")
	}
	return []byte("ok\n"), nil
}

func (f *fakeHyprctl) taken() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	writes := f.writes
	f.writes = nil
	return writes
}

func newDisplay(t *testing.T, monitors string) (Display, *fakeHyprctl) {
	t.Helper()
	fake := &fakeHyprctl{monitors: monitors}
	return Display{Run: fake.run, Dir: filepath.Join(t.TempDir(), "tesseract-display")}, fake
}

func monitor(name, mirror string) string {
	return `eval hl.monitor({ output = "` + name + `", mode = "preferred", position = "auto", scale = 1, mirror = "` + mirror + `" })`
}

func bind(workspace, name string) string {
	return `eval hl.workspace_rule({ workspace = "` + workspace + `", monitor = "` + name + `", persistent = true })`
}

func release(workspace string) string {
	return `eval hl.workspace_rule({ workspace = "` + workspace + `" }):set_enabled(false)`
}

func show(workspace, name string) string {
	return `eval local m, w = hl.get_monitor("` + name + `"), hl.get_workspace("` + workspace + `"); if m and w and w.monitor and w.monitor.name == m.name then m:set_workspace({ workspace = "` + workspace + `" }) end`
}

const focusLaptop = `dispatch hl.dsp.focus({ monitor = "eDP-1" })`

func home(workspace string) string {
	return `dispatch hl.dsp.workspace.move({ workspace = "` + workspace + `", monitor = "eDP-1" })`
}

var defaultMirror = []string{monitor("DP-2", "eDP-1"), monitor("DP-1", "eDP-1"), monitor("HDMI-A-1", "eDP-1")}

func wantWrites(t *testing.T, fake *fakeHyprctl, want ...string) {
	t.Helper()
	got := fake.taken()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("hyprctl writes:\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
}

func wantStatus(t *testing.T, d Display, want string) {
	t.Helper()
	got, err := d.Status()
	if err != nil || got != want {
		t.Fatalf("status = %q, %v; want %q", got, err, want)
	}
}

func toggle(t *testing.T, d Display, workspace int, want string) {
	t.Helper()
	got, err := d.Toggle(workspace)
	if err != nil || got != want {
		t.Fatalf("toggle %d = %q, %v; want %q", workspace, got, err, want)
	}
}

func TestPinGivesTheWorkspaceTheOneExternalOutput(t *testing.T) {
	d, fake := newDisplay(t, hdmiMirrored)

	toggle(t, d, 3, "pin 3")

	wantWrites(t, fake, monitor("HDMI-A-1", ""), bind("3", "HDMI-A-1"), show("3", "HDMI-A-1"), focusLaptop)
	wantStatus(t, d, "pin 3")
	data, err := os.ReadFile(filepath.Join(d.Dir, "pin"))
	if err != nil || string(data) != "3\n" {
		t.Fatalf("pin file = %q, %v", data, err)
	}
	for _, write := range fake.taken() {
		if strings.Contains(write, `output = "eDP-1"`) {
			t.Fatalf("the laptop panel got a rule: %s", write)
		}
	}
}

func TestPinUsesTheFirstConnectedConnector(t *testing.T) {
	d, fake := newDisplay(t, dpOnly)

	toggle(t, d, 2, "pin 2")

	wantWrites(t, fake, monitor("DP-1", ""), bind("2", "DP-1"), show("2", "DP-1"), focusLaptop)
}

func TestASecondExternalMirrorsTheFirst(t *testing.T) {
	d, fake := newDisplay(t, twoMirrored)

	toggle(t, d, 3, "pin 3")

	// DP-2 leaves the laptop's mirror before it mirrors the head.
	wantWrites(t, fake,
		monitor("HDMI-A-1", ""),
		monitor("DP-2", ""), monitor("DP-2", "HDMI-A-1"),
		bind("3", "HDMI-A-1"), show("3", "HDMI-A-1"), focusLaptop)
}

func TestCOnThePinnedWorkspaceClearsBackToTheLaptopMirror(t *testing.T) {
	d, fake := newDisplay(t, hdmiMirrored)
	toggle(t, d, 3, "pin 3")
	fake.taken()
	fake.monitors = hdmiPinned

	toggle(t, d, 3, "mirror")

	wantWrites(t, fake, append([]string{release("3")}, defaultMirror...)...)
	wantStatus(t, d, "mirror")
	if _, err := os.Stat(filepath.Join(d.Dir, "pin")); !os.IsNotExist(err) {
		t.Fatalf("pin file remains: %v", err)
	}
}

func TestClearTakesASecondExternalOffTheHeadFirst(t *testing.T) {
	d, fake := newDisplay(t, twoMirrored)
	toggle(t, d, 3, "pin 3")
	fake.taken()
	fake.monitors = twoPinned

	toggle(t, d, 3, "mirror")

	wantWrites(t, fake,
		release("3"),
		monitor("DP-2", ""), monitor("DP-2", "eDP-1"),
		monitor("DP-1", "eDP-1"),
		monitor("HDMI-A-1", "eDP-1"))
}

func TestCOnAnotherWorkspaceMovesThePin(t *testing.T) {
	d, fake := newDisplay(t, hdmiMirrored)
	toggle(t, d, 3, "pin 3")
	fake.taken()
	fake.monitors = hdmiPinned

	toggle(t, d, 5, "pin 5")

	wantWrites(t, fake,
		monitor("HDMI-A-1", ""), bind("5", "HDMI-A-1"), show("5", "HDMI-A-1"),
		release("3"), home("3"), focusLaptop)
	wantStatus(t, d, "pin 5")
}

func TestNoExternalOutputLeavesTheLayoutUntouched(t *testing.T) {
	d, fake := newDisplay(t, laptopOnly)

	toggle(t, d, 3, "mirror")

	wantWrites(t, fake)
	wantStatus(t, d, "mirror")
	if _, err := os.Stat(d.Dir); !os.IsNotExist(err) {
		t.Fatalf("a pin was written with no external output: %v", err)
	}
}

func TestNoExternalOutputKeepsAnEarlierPin(t *testing.T) {
	d, fake := newDisplay(t, hdmiMirrored)
	toggle(t, d, 3, "pin 3")
	fake.taken()
	fake.monitors = laptopOnly

	toggle(t, d, 3, "pin 3")
	toggle(t, d, 4, "pin 3")

	wantWrites(t, fake)
	if err := d.Apply(); err != nil {
		t.Fatal(err)
	}
	wantWrites(t, fake)
}

func TestApplyStatesTheDefaultMirrorWithNoPin(t *testing.T) {
	d, fake := newDisplay(t, hdmiMirrored)

	if err := d.Apply(); err != nil {
		t.Fatal(err)
	}

	wantWrites(t, fake, defaultMirror...)
}

func TestApplyStatesThePinWithoutTakingFocus(t *testing.T) {
	d, fake := newDisplay(t, hdmiMirrored)
	toggle(t, d, 3, "pin 3")
	fake.taken()

	if err := d.Apply(); err != nil {
		t.Fatal(err)
	}

	wantWrites(t, fake, monitor("HDMI-A-1", ""), bind("3", "HDMI-A-1"), show("3", "HDMI-A-1"))
}

func TestARefusalFromHyprlandIsReported(t *testing.T) {
	d, fake := newDisplay(t, hdmiMirrored)
	fake.refuse = "hl.workspace_rule"

	_, err := d.Toggle(3)

	if err == nil || !strings.Contains(err.Error(), "error: refused") {
		t.Fatalf("err = %v", err)
	}
}

func TestStatusRefusesAPinThatIsNotAWorkspace(t *testing.T) {
	d, _ := newDisplay(t, laptopOnly)
	if err := os.MkdirAll(d.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d.Dir, "pin"), []byte("HDMI\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := d.Status(); err == nil {
		t.Fatal("a malformed pin was accepted")
	}
}

func TestRuntimeDirIsUnderXDGRuntimeDir(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	dir, err := RuntimeDir()
	if err != nil || dir != "/run/user/1000/tesseract-display" {
		t.Fatalf("dir = %q, %v", dir, err)
	}
	t.Setenv("XDG_RUNTIME_DIR", "")
	if _, err := RuntimeDir(); err == nil {
		t.Fatal("no runtime dir was accepted")
	}
}
