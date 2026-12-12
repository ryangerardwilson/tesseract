package peer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ryangerardwilson/tesseract/internal/snapshot"
	"github.com/ryangerardwilson/tesseract/internal/tmux"
)

// firstPane is the id of the session's leftmost pane.
func firstPane(t *testing.T, api interface {
	Command(...string) (string, error)
}, session string) string {
	t.Helper()
	out, err := api.Command("list-panes", "-t", "="+session+":", "-F", "#{pane_id}")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(out)[0]
}

// resolve session reads the pane's session, its managed kind, and the
// pane's pid from tmux: "-" before the session is managed, work after,
// and root in the root session.
func TestResolveSessionReadsTmux(t *testing.T) {
	api := privateServer(t)
	newSession(t, api, "abc")
	pane := firstPane(t, api, "abc")
	pid := mustTmux(t, api, "display-message", "-p", "-t", pane, "#{pane_pid}")
	if out, code := cli(t, api, "resolve", "session", pane); code != 0 || out != "abc\t-\t"+pid+"\n" {
		t.Fatalf("unmanaged: %d %q", code, out)
	}
	cli(t, api, "manage", "session", "abc")
	if out, code := cli(t, api, "resolve", "session", pane); code != 0 || out != "abc\twork\t"+pid+"\n" {
		t.Fatalf("managed: %d %q", code, out)
	}
	if _, code := cli(t, api, "ensure", "root"); code != 0 {
		t.Fatal("ensure root")
	}
	if out, _ := cli(t, api, "resolve", "session", firstPane(t, api, "root")); !strings.HasPrefix(out, "root\troot\t") {
		t.Fatalf("root: %q", out)
	}
	if _, code := cli(t, api, "resolve", "session", "%999"); code == 0 {
		t.Fatal("a missing pane resolved")
	}
	if _, code := cli(t, api, "resolve", "session", "abc"); code == 0 {
		t.Fatal("a session name was taken for a pane id")
	}
}

// stamp pane gives a root pane without a stamp a root peer and leaves a
// stamped pane's peer alone; a pane of an unmanaged session is refused.
func TestStampPaneStampsARootPane(t *testing.T) {
	api := privateServer(t)
	cli(t, api, "ensure", "root")
	pane := firstPane(t, api, "root")
	before := mustTmux(t, api, "show-options", "-p", "-qv", "-t", pane, peerOption)
	if out, code := cli(t, api, "stamp", "pane", pane); code != 0 || out != before+"\n" {
		t.Fatalf("stamped pane: %d %q, was %q", code, out, before)
	}
	mustTmux(t, api, "set-option", "-p", "-u", "-t", pane, peerOption)
	out, code := cli(t, api, "stamp", "pane", pane)
	after := mustTmux(t, api, "show-options", "-p", "-qv", "-t", pane, peerOption)
	if code != 0 || after == "" || after == before || out != after+"\n" {
		t.Fatalf("restamp: %d %q, pane has %q", code, out, after)
	}
	if calls := fakeCalls(t, api); strings.Count(calls, "harness peer open --root") != 2 {
		t.Fatalf("calls %q", calls)
	}
	if out, code := cli(t, api, "stamp", "pane", firstPane(t, api, "bar")); code == 0 || !strings.Contains(out, "session bar, which is not managed") {
		t.Fatalf("unmanaged: %d %q", code, out)
	}
}

// start session makes a detached managed work session named from the
// directory, runs the command in its stamped pane with the environment
// given, takes the next free name for a second start, never takes root,
// and leaves every other session as it was.
func TestStartSessionMakesAManagedSession(t *testing.T) {
	api := privateServer(t)
	parent := t.TempDir()
	dir := filepath.Join(parent, "my repo.x")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	barPanes := mustTmux(t, api, "list-panes", "-t", "=bar:", "-F", "#{pane_id}")
	out, code := cli(t, api, "start", "session", dir, "--env", "FOO=bar baz", "--", "sh", "-c", `printf '%s %s' "$FOO" "$PWD" > out; sleep 30`)
	if code != 0 {
		t.Fatalf("start: %d %q", code, out)
	}
	f := strings.Split(strings.TrimSpace(out), "\t")
	if len(f) != 2 || f[0] != "my-repo-x" || !strings.HasPrefix(f[1], "%") {
		t.Fatalf("start printed %q", out)
	}
	if p, err := PaneSession(api, f[1]); err != nil || p.Session != "my-repo-x" || p.Kind != "work" {
		t.Fatalf("place %+v %v", p, err)
	}
	if peer := mustTmux(t, api, "show-options", "-p", "-qv", "-t", f[1], peerOption); peer == "" {
		t.Fatal("the pane has no peer")
	}
	got := waitForFile(t, filepath.Join(dir, "out"))
	if real, _ := filepath.EvalSymlinks(dir); got != "bar baz "+dir && got != "bar baz "+real {
		t.Fatalf("the command saw %q", got)
	}
	if out, _ := cli(t, api, "start", "session", dir, "--", "sleep", "30"); !strings.HasPrefix(out, "my-repo-x-2\t") {
		t.Fatalf("second start %q", out)
	}
	root := filepath.Join(parent, "root")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, _ := cli(t, api, "start", "session", root, "--", "sleep", "30"); !strings.HasPrefix(out, "root-2\t") {
		t.Fatalf("a root directory: %q", out)
	}
	if api.HasSession("root") {
		t.Fatal("start session made a session named root")
	}
	if now := mustTmux(t, api, "list-panes", "-t", "=bar:", "-F", "#{pane_id}"); now != barPanes || isManaged(api, "bar") {
		t.Fatalf("bar changed: %q -> %q", barPanes, now)
	}
	for _, bad := range [][]string{{"start", "session", dir}, {"start", "session", dir, "--"}, {"start", "session", "--", "sh"},
		{"start", "session", filepath.Join(parent, "missing"), "--", "sh"}, {"start", "session", dir, "--env", "NOEQUALS", "--", "sh"}} {
		if _, code := cli(t, api, bad...); code == 0 {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// startIn runs start session for a directory named base under parent and
// returns the session name it printed.
func startIn(t *testing.T, api *tmux.API, parent, base string) string {
	t.Helper()
	dir := filepath.Join(parent, base)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	out, code := cli(t, api, "start", "session", dir, "--", "sleep", "30")
	if code != 0 {
		t.Fatalf("start %s: %d %q", base, code, out)
	}
	return strings.Split(out, "\t")[0]
}

// recordID is the id of name's managed record, or "" when it has none.
func recordID(t *testing.T, name string) string {
	t.Helper()
	m, ok, err := lookup(name)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		return ""
	}
	return m.ID
}

// A recorded name whose tmux session is gone is taken again, with a new
// record in place of the stale row; a live session still holds its name.
func TestStartSessionReclaimsADeadName(t *testing.T) {
	api := privateServer(t)
	parent := t.TempDir()
	if got := startIn(t, api, parent, "abc"); got != "abc" {
		t.Fatalf("first start %q", got)
	}
	if got := startIn(t, api, parent, "abc"); got != "abc-2" {
		t.Fatalf("a live session gave up its name: %q", got)
	}
	old, kept := recordID(t, "abc"), recordID(t, "abc-2")
	mustTmux(t, api, "kill-session", "-t", "=abc")
	if got := startIn(t, api, parent, "abc"); got != "abc" {
		t.Fatalf("the dead name was not taken again: %q", got)
	}
	if now := recordID(t, "abc"); now == "" || now == old {
		t.Fatalf("abc record %q, was %q", now, old)
	}
	if !isManaged(api, "abc") || recordID(t, "abc-2") != kept {
		t.Fatal("the new abc is not managed, or abc-2 lost its record")
	}
}

// A name the saved snapshot will bring back keeps its record, the root
// record is never removed, and a session renamed in tmux takes its record
// along, so its old name is free.
func TestStartSessionKeepsNamesThatRestoreAndRootHold(t *testing.T) {
	api := privateServer(t)
	parent := t.TempDir()
	startIn(t, api, parent, "keep")
	if _, err := snapshot.WriteRuntimeSnapshot(api, nil); err != nil {
		t.Fatal(err)
	}
	kept := recordID(t, "keep")
	mustTmux(t, api, "kill-session", "-t", "=keep")
	if got := startIn(t, api, parent, "keep"); got != "keep-2" || recordID(t, "keep") != kept {
		t.Fatalf("a name restore brings back was taken: %q", got)
	}
	cli(t, api, "ensure", "root")
	root := recordID(t, "root")
	mustTmux(t, api, "kill-session", "-t", "=root")
	if got := startIn(t, api, parent, "root"); got != "root-2" || root == "" || recordID(t, "root") != root {
		t.Fatalf("root: %q, record %q was %q", got, recordID(t, "root"), root)
	}
	startIn(t, api, parent, "ren")
	moved := recordID(t, "ren")
	mustTmux(t, api, "rename-session", "-t", "=ren", "ren-x")
	if got := startIn(t, api, parent, "ren"); got != "ren" || recordID(t, "ren-x") != moved {
		t.Fatalf("renamed: %q, ren-x record %q, was %q", got, recordID(t, "ren-x"), moved)
	}
}

func TestSessionBaseIsAManagedName(t *testing.T) {
	for dir, want := range map[string]string{"/a/c3po": "c3po", "/a/my repo.x/": "my-repo-x", "/a/--x--": "x", "/a/...": "agent", "/": "agent", "/a/root": "root"} {
		if got := sessionBase(dir); got != want {
			t.Errorf("sessionBase(%q) = %q, want %q", dir, got, want)
		}
	}
}

func waitForFile(t *testing.T, path string) string {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
			return string(b)
		}
	}
	t.Fatalf("%s never appeared", path)
	return ""
}
