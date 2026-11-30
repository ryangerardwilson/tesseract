package cli

import (
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const fakeDisplayHyprctlScript = `#!/bin/sh
case "$1" in
monitors) printf '%s\n' "$HYPRCTL_MONITORS" ;;
eval|dispatch)
  printf '%s\t%s\n' "$1" "$2" >> "$HYPRCTL_LOG"
  printf 'ok\n' ;;
*) printf 'unknown request\n'; exit 1 ;;
esac
`

const (
	displayLaptopOnly = `[{"id":0,"name":"eDP-1","mirrorOf":"none"}]`
	displayWithHDMI   = `[{"id":0,"name":"eDP-1","mirrorOf":"none"},{"id":1,"name":"HDMI-A-1","mirrorOf":"0"}]`
)

// fakeDisplay puts a stub hyprctl alone on PATH and the pin in a temp
// runtime dir, so these tests reach neither the live compositor nor the live
// pin. It returns a reader for the eval and dispatch calls.
func fakeDisplay(t *testing.T, monitors string) func() []string {
	t.Helper()
	binDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binDir, "hyprctl"), []byte(fakeDisplayHyprctlScript), 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(t.TempDir(), "hyprctl.log")
	t.Setenv("PATH", binDir)
	t.Setenv("HYPRCTL_LOG", logPath)
	t.Setenv("HYPRCTL_MONITORS", monitors)
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "fake_1")
	return func() []string {
		data, err := os.ReadFile(logPath)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(strings.TrimSpace(string(data)), "\n")
	}
}

func TestRunDisplayStatusPrintsMirrorWithNoPin(t *testing.T) {
	calls := fakeDisplay(t, displayLaptopOnly)

	code, out, errOut := runCLI(t, "display", "status")

	if code != 0 || out != "mirror\n" {
		t.Fatalf("code = %d stdout=%q stderr=%s", code, out, errOut)
	}
	if got := calls(); len(got) != 0 {
		t.Fatalf("status must not write to hyprctl: %q", got)
	}
}

func TestRunDisplayPinPinsThenClears(t *testing.T) {
	calls := fakeDisplay(t, displayWithHDMI)

	code, out, errOut := runCLI(t, "display", "pin", "3")
	if code != 0 || out != "pin 3\n" {
		t.Fatalf("code = %d stdout=%q stderr=%s", code, out, errOut)
	}
	want := []string{
		"eval\thl.monitor({ output = \"HDMI-A-1\", mode = \"preferred\", position = \"auto\", scale = 1, mirror = \"\" })",
		"eval\thl.workspace_rule({ workspace = \"3\", monitor = \"HDMI-A-1\", persistent = true })",
	}
	if got := calls(); len(got) != 4 || !reflect.DeepEqual(got[:2], want) {
		t.Fatalf("calls = %q", got)
	}
	pin, err := os.ReadFile(filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "tesseract-display", "pin"))
	if err != nil || string(pin) != "3\n" {
		t.Fatalf("pin = %q, %v", pin, err)
	}
	if code, out, _ := runCLI(t, "display", "status"); code != 0 || out != "pin 3\n" {
		t.Fatalf("status: code = %d stdout=%q", code, out)
	}

	code, out, errOut = runCLI(t, "display", "pin", "3")
	if code != 0 || out != "mirror\n" {
		t.Fatalf("code = %d stdout=%q stderr=%s", code, out, errOut)
	}
	got := calls()
	if last := got[len(got)-1]; last != "eval\thl.monitor({ output = \"HDMI-A-1\", mode = \"preferred\", position = \"auto\", scale = 1, mirror = \"eDP-1\" })" {
		t.Fatalf("last call = %q", last)
	}
}

func TestRunDisplayPinWithNoExternalOutputChangesNothing(t *testing.T) {
	calls := fakeDisplay(t, displayLaptopOnly)

	code, out, errOut := runCLI(t, "display", "pin", "3")

	if code != 0 || out != "mirror\n" {
		t.Fatalf("code = %d stdout=%q stderr=%s", code, out, errOut)
	}
	if got := calls(); len(got) != 0 {
		t.Fatalf("calls = %q", got)
	}
}

func TestRunDisplayRejectsOtherShapes(t *testing.T) {
	calls := fakeDisplay(t, displayWithHDMI)

	for _, argv := range [][]string{{"display"}, {"display", "pin"}, {"display", "status", "now"}, {"display", "mirror"}, {"display", "pin", "3", "4"}} {
		code, _, errOut := runCLI(t, argv...)
		if code == 0 || !strings.Contains(errOut, "tesseract display pin <workspace-id>") {
			t.Fatalf("%q: code = %d stderr=%s", argv, code, errOut)
		}
	}
	code, _, errOut := runCLI(t, "display", "pin", "HDMI")
	if code == 0 || !strings.Contains(errOut, "workspace id must be a positive integer") {
		t.Fatalf("code = %d stderr=%s", code, errOut)
	}
	if got := calls(); len(got) != 0 {
		t.Fatalf("a malformed command must not reach hyprctl: %q", got)
	}
}

func TestRunDisplayWatchAppliesTheMirrorAndStopsWithItsSocket(t *testing.T) {
	calls := fakeDisplay(t, displayLaptopOnly)
	socketDir := filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "hypr", "fake_1")
	if err := os.MkdirAll(socketDir, 0o700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", filepath.Join(socketDir, ".socket2.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	stopped := make(chan int, 1)
	go func() {
		code, _, _ := runCLI(t, "display", "watch")
		stopped <- code
	}()
	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(calls()) < 3 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	conn.Close()

	select {
	case code := <-stopped:
		if code == 0 {
			t.Fatal("a watch that lost its socket must fail, so its service restarts")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("watch did not stop")
	}
	got := calls()
	if len(got) != 3 || !strings.Contains(got[2], `output = "HDMI-A-1"`) || !strings.Contains(got[2], `mirror = "eDP-1"`) {
		t.Fatalf("calls = %q", got)
	}
}

func TestRunUsageAndHelpListTheDisplayForms(t *testing.T) {
	_, _, errOut := runCLI(t, "open", "nowhere")
	_, help, _ := runCLI(t, "help")
	for _, form := range []string{"tesseract display watch", "tesseract display status", "tesseract display pin"} {
		if !strings.Contains(errOut, form) || !strings.Contains(help, form) {
			t.Fatalf("usage or help missing %q", form)
		}
	}
}
