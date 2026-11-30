package display

import (
	"bytes"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeSocket stands in for Hyprland's socket2 in a temp dir. The watcher is
// never pointed at the live one.
type fakeSocket struct {
	t        *testing.T
	path     string
	listener net.Listener
	conn     net.Conn
	stopped  chan error
}

// watch starts d.Watch against a fake socket and waits for it to connect.
func watch(t *testing.T, d Display) *fakeSocket {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".socket2.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	socket := &fakeSocket{t: t, path: path, listener: listener, stopped: make(chan error, 1)}
	go func() {
		socket.stopped <- d.Watch(path, 20*time.Millisecond, &bytes.Buffer{})
	}()
	socket.conn, err = listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(socket.close)
	return socket
}

func (s *fakeSocket) send(events ...string) {
	s.t.Helper()
	if _, err := s.conn.Write([]byte(strings.Join(events, "\n") + "\n")); err != nil {
		s.t.Fatal(err)
	}
}

// close ends the watch the way Hyprland does when it exits.
func (s *fakeSocket) close() {
	if s.conn == nil {
		return
	}
	s.conn.Close()
	s.listener.Close()
	s.conn = nil
	select {
	case <-s.stopped:
	case <-time.After(2 * time.Second):
		s.t.Error("the watch outlived its socket")
	}
}

// expect waits for exactly the writes in want, then checks nothing follows.
func (f *fakeHyprctl) expect(t *testing.T, want ...string) {
	t.Helper()
	for range want {
		select {
		case <-f.wrote:
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out; hyprctl writes so far: %v", f.taken())
		}
	}
	f.quiet(t)
	wantWrites(t, f, want...)
}

func (f *fakeHyprctl) quiet(t *testing.T) {
	t.Helper()
	select {
	case <-f.wrote:
		time.Sleep(50 * time.Millisecond)
		t.Fatalf("unexpected hyprctl write: %v", f.taken())
	case <-time.After(120 * time.Millisecond):
	}
}

func watched(t *testing.T, monitors string, pinned int) (Display, *fakeHyprctl) {
	t.Helper()
	d, fake := newDisplay(t, monitors)
	if pinned != 0 {
		if err := d.writePin(pinned); err != nil {
			t.Fatal(err)
		}
	}
	fake.wrote = make(chan struct{}, 64)
	return d, fake
}

func TestWatchAppliesTheDefaultMirrorAtStart(t *testing.T) {
	d, fake := watched(t, laptopOnly, 0)

	watch(t, d)

	fake.expect(t, defaultMirror...)
}

func TestWatchMirrorsAnExternalOutputThatAppears(t *testing.T) {
	d, fake := watched(t, laptopOnly, 0)
	socket := watch(t, d)
	fake.expect(t, defaultMirror...)

	fake.mu.Lock()
	fake.monitors = hdmiPinned
	fake.mu.Unlock()
	socket.send("monitoradded>>HDMI-A-1", "monitoraddedv2>>1,HDMI-A-1,Some TV")

	fake.expect(t, defaultMirror...)
}

func TestWatchAppliesThePinAtStart(t *testing.T) {
	d, fake := watched(t, hdmiMirrored, 3)

	watch(t, d)

	fake.expect(t, monitor("HDMI-A-1", ""), bind("3", "HDMI-A-1"), show("3", "HDMI-A-1"))
}

func TestAConfigReloadReappliesThePin(t *testing.T) {
	d, fake := watched(t, hdmiPinned, 3)
	socket := watch(t, d)
	pin := []string{monitor("HDMI-A-1", ""), bind("3", "HDMI-A-1"), show("3", "HDMI-A-1")}
	fake.expect(t, pin...)

	socket.send("configreloaded>>")

	fake.expect(t, pin...)
}

func TestAMonitorRemovalAndReturnReappliesThePin(t *testing.T) {
	d, fake := watched(t, hdmiPinned, 3)
	socket := watch(t, d)
	pin := []string{monitor("HDMI-A-1", ""), bind("3", "HDMI-A-1"), show("3", "HDMI-A-1")}
	fake.expect(t, pin...)

	fake.mu.Lock()
	fake.monitors = laptopOnly
	fake.mu.Unlock()
	socket.send("monitorremoved>>HDMI-A-1")
	fake.quiet(t)
	wantStatus(t, d, "pin 3")

	fake.mu.Lock()
	fake.monitors = hdmiPinned
	fake.mu.Unlock()
	socket.send("monitoradded>>HDMI-A-1")
	fake.expect(t, pin...)
}

func TestWatchFollowsARenumberedPinnedWorkspace(t *testing.T) {
	d, fake := watched(t, hdmiPinned, 3)
	socket := watch(t, d)
	fake.expect(t, monitor("HDMI-A-1", ""), bind("3", "HDMI-A-1"), show("3", "HDMI-A-1"))

	// A reload that renumbers the workspace reports both before the settle.
	socket.send("configreloaded>>", "changeworkspaceid>>3,13")

	fake.expect(t, release("3"), monitor("HDMI-A-1", ""), bind("13", "HDMI-A-1"), show("13", "HDMI-A-1"))
	wantStatus(t, d, "pin 13")
}

func TestWatchIgnoresOtherEvents(t *testing.T) {
	d, fake := watched(t, hdmiPinned, 3)
	socket := watch(t, d)
	fake.expect(t, monitor("HDMI-A-1", ""), bind("3", "HDMI-A-1"), show("3", "HDMI-A-1"))

	socket.send("workspace>>2", "changeworkspaceid>>4,14", "activewindow>>kitty,configreloaded>>", "focusedmon>>eDP-1,2")

	fake.quiet(t)
	wantStatus(t, d, "pin 3")
}

func TestWatchReturnsWhenHyprlandClosesTheSocket(t *testing.T) {
	d, fake := watched(t, laptopOnly, 0)
	socket := watch(t, d)
	fake.expect(t, defaultMirror...)

	socket.conn.Close()

	select {
	case err := <-socket.stopped:
		if err == nil {
			t.Fatal("watch returned no error")
		}
		socket.stopped <- err
	case <-time.After(2 * time.Second):
		t.Fatal("watch did not return")
	}
}

func TestWatchFailsWithoutASocket(t *testing.T) {
	d, fake := watched(t, laptopOnly, 0)

	if err := d.Watch(filepath.Join(t.TempDir(), "absent.sock"), time.Millisecond, &bytes.Buffer{}); err == nil {
		t.Fatal("watch connected to nothing")
	}
	fake.quiet(t)
}

func TestEventSocketNamesTheRunningCompositor(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "abc_1")
	path, err := EventSocket()
	if err != nil || path != "/run/user/1000/hypr/abc_1/.socket2.sock" {
		t.Fatalf("path = %q, %v", path, err)
	}
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")
	if _, err := EventSocket(); err == nil {
		t.Fatal("no signature was accepted")
	}
}
