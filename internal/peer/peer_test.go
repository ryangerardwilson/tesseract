package peer

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ryangerardwilson/tesseract/internal/snapshot"
	"github.com/ryangerardwilson/tesseract/internal/tmux"
)

// privateServer starts a tmux server on its own socket with no config and
// returns an API bound to it. Nothing reaches the operator's server: the
// API's environment holds only HOME, PATH, TMUX naming the private socket,
// and TESSERACT_BIN, which the row hooks run.
func privateServer(t *testing.T) *tmux.API {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux is not installed")
	}
	home := t.TempDir()
	t.Setenv("SQLX_ROOT", filepath.Join(home, "sqlx"))
	sock := filepath.Join(home, "tmux.sock")
	start := exec.Command("tmux", "-S", sock, "-f", "/dev/null", "new-session", "-d", "-s", "bar", "-x", "200", "-y", "50")
	start.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "SHELL=/bin/sh"}
	if out, err := start.CombinedOutput(); err != nil {
		t.Fatalf("start private tmux: %v: %s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("tmux", "-S", sock, "kill-server").Run() })
	fake := filepath.Join(home, "fake-c3po")
	if err := os.MkdirAll(fake, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fake, "c3po"), []byte(fakeC3po), 0o755); err != nil {
		t.Fatal(err)
	}
	return tmux.NewAPI(map[string]string{"HOME": home, "PATH": os.Getenv("PATH"), "SHELL": "/bin/sh",
		"TMUX": sock + ",0,0", "TESSERACT_BIN": "/bin/true", "C3PO_BIN": filepath.Join(fake, "c3po"), "FAKE_C3PO": fake})
}

// fakeC3po stands in for c3po: it logs each call, hands out peer ids
// peer1, peer2, ... for harness peer open, and otherwise prints the file
// reply.<first-four-words joined by -> when the test wrote one, or fails
// with fail.<...>.
const fakeC3po = `#!/bin/sh
dir="$FAKE_C3PO"
printf '%s\n' "$*" >> "$dir/calls"
if [ "$1 $2 $3" = "harness peer open" ]; then
  n=$(( $(cat "$dir/n" 2>/dev/null || echo 0) + 1 ))
  echo "$n" > "$dir/n"
  echo "peer$n"
  exit 0
fi
key=$(printf '%s-%s-%s-%s' "$1" "$2" "$3" "$4" | sed 's/-*$//')
if [ -f "$dir/fail.$key" ]; then cat "$dir/fail.$key" >&2; exit 1; fi
if [ -f "$dir/reply.$key" ]; then cat "$dir/reply.$key"; fi
exit 0
`

// fakeCalls is every c3po call so far, one per line.
func fakeCalls(t *testing.T, api *tmux.API) string {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(api.Env["FAKE_C3PO"], "calls"))
	return string(b)
}

// fakeReply makes the fake c3po print body for the command whose first
// words are key, joined by -.
func fakeReply(t *testing.T, api *tmux.API, key, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(api.Env["FAKE_C3PO"], "reply."+key), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func mustTmux(t *testing.T, api *tmux.API, args ...string) string {
	t.Helper()
	out, err := api.Command(args...)
	if err != nil {
		t.Fatalf("tmux %v: %v", args, err)
	}
	return strings.TrimSpace(out)
}

func newSession(t *testing.T, api *tmux.API, name string) {
	t.Helper()
	mustTmux(t, api, "new-session", "-d", "-s", name, "-x", "200", "-y", "50")
}

func cli(t *testing.T, api *tmux.API, argv ...string) (string, int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(argv, api, &out, &errOut)
	return out.String() + errOut.String(), code
}

func TestManageRecordsTheSessionAndKeepsItsID(t *testing.T) {
	api := privateServer(t)
	newSession(t, api, "abc")
	out, code := cli(t, api, "manage", "session", "abc")
	if code != 0 {
		t.Fatalf("manage: %d %s", code, out)
	}
	first, _, _ := lookup("abc")
	if first.Kind != "work" || first.ID == "" {
		t.Fatalf("record %+v", first)
	}
	if got := sessionOption(api, "abc", managedOption); got != "1" {
		t.Fatalf("@tesseract_managed = %q", got)
	}
	if hooks := mustTmux(t, api, "show-hooks", "-t", "=abc:"); !strings.Contains(hooks, "after-split-window") || !strings.Contains(hooks, "enforce row") {
		t.Fatalf("hooks: %s", hooks)
	}
	if _, code := cli(t, api, "manage", "session", "abc"); code != 0 {
		t.Fatal("second manage failed")
	}
	again, _, _ := lookup("abc")
	if again.ID != first.ID {
		t.Fatalf("id moved: %s -> %s", first.ID, again.ID)
	}
	out, _ = cli(t, api, "list", "managed")
	if !strings.Contains(out, "abc\twork\t"+first.ID) {
		t.Fatalf("list managed: %q", out)
	}
}

func TestManagedNamesAreAddressable(t *testing.T) {
	api := privateServer(t)
	newSession(t, api, "r2d2")
	if out, code := cli(t, api, "manage", "session", "r2d2"); code != 0 {
		t.Fatalf("a trailing digit was refused: %s", out)
	}
	if got, code := cli(t, api, "resolve", "peer", "r2d2", "1"); code != 0 || strings.TrimSpace(got) != "peer1" {
		t.Fatalf("r2d2 1 = %q %d, want peer1", got, code)
	}
	for _, name := range []string{"root", "index", "a b", "x.y", "r2d2 1"} {
		if _, code := cli(t, api, "manage", "session", name); code == 0 {
			t.Fatalf("%q was accepted", name)
		}
	}
	if all, _ := list(); len(all) != 1 || all[0].Name != "r2d2" {
		t.Fatalf("a refused name was recorded: %+v", all)
	}
	newSession(t, api, "two")
	mustTmux(t, api, "new-window", "-d", "-t", "=two")
	if out, code := cli(t, api, "manage", "session", "two"); code == 0 || !strings.Contains(out, "2 windows") {
		t.Fatalf("two windows: %d %s", code, out)
	}
}

func TestAddPaneGoesAtTheRight(t *testing.T) {
	api := privateServer(t)
	newSession(t, api, "abc")
	if _, code := cli(t, api, "add", "pane", "abc"); code == 0 {
		t.Fatal("add pane in an unmanaged session")
	}
	cli(t, api, "manage", "session", "abc")
	out, code := cli(t, api, "add", "pane", "abc")
	if code != 0 {
		t.Fatalf("add pane: %s", out)
	}
	r, _ := row(api, "abc")
	if len(r) != 2 || r[1].ID != strings.TrimSpace(out) || r[0].Top != r[1].Top {
		t.Fatalf("row %+v, new %s", r, out)
	}
}

func TestEnforceRowUndoesAVerticalSplitAndANewWindow(t *testing.T) {
	api := privateServer(t)
	newSession(t, api, "abc")
	cli(t, api, "manage", "session", "abc")
	cli(t, api, "add", "pane", "abc")
	before, _ := row(api, "abc")
	mustTmux(t, api, "split-window", "-d", "-v", "-t", before[0].ID)
	mustTmux(t, api, "new-window", "-d", "-t", "=abc")
	if _, code := cli(t, api, "enforce", "row", "abc"); code != 0 {
		t.Fatal("enforce row failed")
	}
	all, _ := panes(api, "abc")
	if len(all) != 2 || all[0].ID != before[0].ID || all[1].ID != before[1].ID || all[0].Top != all[1].Top || all[0].Window != all[1].Window {
		t.Fatalf("after enforce: %+v", all)
	}
}

func TestEnforceRowJoinsAStampedPaneBack(t *testing.T) {
	api := privateServer(t)
	newSession(t, api, "abc")
	cli(t, api, "manage", "session", "abc")
	id, _ := cli(t, api, "add", "pane", "abc")
	id = strings.TrimSpace(id)
	mustTmux(t, api, "set-option", "-p", "-t", id, peerOption, "p1")
	mustTmux(t, api, "break-pane", "-d", "-s", id)
	cli(t, api, "enforce", "row", "abc")
	r, _ := row(api, "abc")
	all, _ := panes(api, "abc")
	if len(all) != 2 || len(r) != 2 || r[1].ID != id || r[1].Peer != "p1" {
		t.Fatalf("stamped pane not joined back: %+v", all)
	}
}

func TestEnforceRowLeavesUnmanagedSessionsAlone(t *testing.T) {
	api := privateServer(t)
	newSession(t, api, "free")
	mustTmux(t, api, "split-window", "-d", "-v", "-t", "=free:")
	cli(t, api, "enforce", "row", "free")
	if all, _ := panes(api, "free"); len(all) != 2 {
		t.Fatalf("unmanaged session changed: %+v", all)
	}
}

// The bindings parse and refuse a vertical split, a new window, and
// break-pane only where @tesseract_managed is set.
func TestBindingsRefuseInAManagedSession(t *testing.T) {
	api := privateServer(t)
	for _, name := range []string{"40-pane-controls.conf", "50-window-navigation.conf"} {
		mustTmux(t, api, "source-file", filepath.Join("..", "..", "tmux", "tmux.conf.d", name))
	}
	for _, key := range []string{"h", "c", "!"} {
		got := mustTmux(t, api, "list-keys", "-T", "prefix", key)
		if !strings.Contains(got, "@tesseract_managed") {
			t.Fatalf("prefix %s: %s", key, got)
		}
	}
	for _, key := range []string{"M-|", "M-End"} {
		if got := mustTmux(t, api, "list-keys", "-T", "root", key); !strings.Contains(got, "@tesseract_managed") {
			t.Fatalf("%s: %s", key, got)
		}
	}
	if got := mustTmux(t, api, "list-keys", "-T", "prefix", "v"); strings.Contains(got, "@tesseract_managed") {
		t.Fatalf("side-by-side split is guarded: %s", got)
	}
}

func TestAddressResolvesToTheStampedPeer(t *testing.T) {
	api := privateServer(t)
	newSession(t, api, "abc")
	cli(t, api, "manage", "session", "abc")
	cli(t, api, "add", "pane", "abc")
	cli(t, api, "add", "pane", "abc")
	for position, want := range []string{"peer1", "peer2", "peer3"} {
		got, code := cli(t, api, "resolve", "peer", "abc", strconv.Itoa(position+1))
		if code != 0 || strings.TrimSpace(got) != want {
			t.Fatalf("abc %d = %q %d, want %s", position+1, got, code, want)
		}
	}
	r, _ := row(api, "abc")
	if got, _ := cli(t, api, "resolve", "pane", r[0].ID); strings.TrimSpace(got) != "peer1" {
		t.Fatalf("resolve pane %s = %q", r[0].ID, got)
	}
	// An address is not an identity: closing abc 2 makes abc 3 the new abc 2.
	mustTmux(t, api, "kill-pane", "-t", r[1].ID)
	if got, _ := cli(t, api, "resolve", "peer", "abc", "2"); strings.TrimSpace(got) != "peer3" {
		t.Fatalf("abc 2 after a close = %q, want peer3", got)
	}
	if _, code := cli(t, api, "resolve", "peer", "abc", "3"); code == 0 {
		t.Fatal("abc 3 resolved after a close")
	}
	newSession(t, api, "free")
	if _, code := cli(t, api, "resolve", "peer", "free", "1"); code == 0 {
		t.Fatal("an unmanaged session resolved")
	}
	if !strings.Contains(fakeCalls(t, api), "harness peer open") {
		t.Fatalf("no peer was opened through c3po: %s", fakeCalls(t, api))
	}
}

func TestPeerIDSurvivesSnapshotAndRestore(t *testing.T) {
	api := privateServer(t)
	newSession(t, api, "abc")
	cli(t, api, "manage", "session", "abc")
	cli(t, api, "add", "pane", "abc")
	if _, err := snapshot.WriteRuntimeSnapshot(api, nil); err != nil {
		t.Fatal(err)
	}
	mustTmux(t, api, "kill-session", "-t", "=abc")
	if _, err := snapshot.RestoreSavedSessions(api); err != nil {
		t.Fatal(err)
	}
	if err := Reapply(api); err != nil {
		t.Fatal(err)
	}
	for position, want := range []string{"peer1", "peer2"} {
		if got, err := Resolve(api, "abc", position+1); err != nil || got != want {
			t.Fatalf("restored abc %d = %q %v, want %s", position+1, got, err, want)
		}
	}
	if !isManaged(api, "abc") {
		t.Fatal("restore lost the managed option")
	}
	if n := strings.Count(fakeCalls(t, api), "harness peer open"); n != 2 {
		t.Fatalf("restore opened new peers: %d opens", n)
	}
}

func paneOption(t *testing.T, api *tmux.API, paneID, name string) string {
	t.Helper()
	out, _ := api.Command("show-options", "-p", "-qv", "-t", paneID, name)
	return strings.TrimSpace(out)
}

// A notice is one line kept on an idle pane, never typed into it, and no
// border bar shows it.
func TestNoticeIsOneLineOnThePane(t *testing.T) {
	api := privateServer(t)
	newSession(t, api, "xyz")
	cli(t, api, "manage", "session", "xyz")
	r, _ := row(api, "xyz")
	before := mustTmux(t, api, "capture-pane", "-p", "-t", r[0].ID)
	if out, code := cli(t, api, "notice", "peer", "peer1", "report 4 from abc 3:\nc3po harness read 4\x1b[31m"); code != 0 {
		t.Fatal(out)
	}
	if got := paneOption(t, api, r[0].ID, noticeOption); got != "report 4 from abc 3: c3po harness read 4 [31m" {
		t.Fatalf("notice %q", got)
	}
	if after := mustTmux(t, api, "capture-pane", "-p", "-t", r[0].ID); after != before {
		t.Fatalf("the notice reached the pane's text: %q", after)
	}
	for _, option := range []string{"pane-border-status", "pane-border-format"} {
		if out, _ := api.Command("show-options", "-w", "-qv", "-t", "=xyz:", option); strings.TrimSpace(out) != "" {
			t.Fatalf("a managed window set %s to %q", option, out)
		}
	}
	cli(t, api, "notice", "peer", "peer1", strings.Repeat("y", 400))
	if got := paneOption(t, api, r[0].ID, noticeOption); len([]rune(got)) != noticeWidth {
		t.Fatalf("a long notice kept %d runes", len([]rune(got)))
	}
	cli(t, api, "notice", "peer", "peer1")
	if got := paneOption(t, api, r[0].ID, noticeOption); got != "" {
		t.Fatalf("an empty notice did not clear: %q", got)
	}
	mustTmux(t, api, "set-option", "-p", "-t", r[0].ID, pendingOption, "task 9 from abc 3")
	if err := deliverPending(api, "peer1", time.Millisecond, time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if got := paneOption(t, api, r[0].ID, noticeOption); got != "task 9 from abc 3" || paneOption(t, api, r[0].ID, pendingOption) != "" {
		t.Fatalf("pending notice not shown: %q", got)
	}
	if _, code := cli(t, api, "notice", "peer", "nobody", "x"); code == 0 {
		t.Fatal("a notice to an unplaced peer")
	}
	if out, _ := cli(t, api, "locate", "peer", "peer1"); strings.TrimSpace(out) != "xyz 1" {
		t.Fatalf("locate %q", out)
	}
}

// The operator grants a link by address; tesseract resolves both ends and
// hands c3po the peer ids.
func TestGrantLinkByAddress(t *testing.T) {
	api := privateServer(t)
	for _, name := range []string{"abc", "xyz"} {
		newSession(t, api, name)
		cli(t, api, "manage", "session", name)
	}
	cli(t, api, "add", "pane", "abc")
	fakeReply(t, api, "harness-link-grant-peer3", "7\n")
	out, code := cli(t, api, "grant", "link", "abc", "2", "xyz", "1", "task")
	if code != 0 || strings.TrimSpace(out) != "7" {
		t.Fatalf("grant: %d %q", code, out)
	}
	if !strings.Contains(fakeCalls(t, api), "harness link grant peer3 peer2 task") {
		t.Fatalf("calls: %s", fakeCalls(t, api))
	}
	if _, code := cli(t, api, "grant", "link", "abc", "9", "xyz", "1", "task"); code == 0 {
		t.Fatal("a link from an empty position")
	}
	fakeReply(t, api, "harness-link-list", "7\tpeer3\tpeer2\ttask\tstanding\n")
	if out, _ := cli(t, api, "list", "links"); out != "7\tabc 2\txyz 1\ttask\tstanding\n" {
		t.Fatalf("list links %q", out)
	}
}

// The peer view puts c3po's counts beside each live address.
func TestListPeersShowsAddressesAndCounts(t *testing.T) {
	api := privateServer(t)
	newSession(t, api, "abc")
	cli(t, api, "manage", "session", "abc")
	cli(t, api, "add", "pane", "abc")
	fakeReply(t, api, "harness-peer-status---json", `[{"peer":"peer1","kind":"harnessed","session":"s1","agent":"claude","unread":2,"assignments":1,"stale":true},`+
		`{"peer":"peer2","kind":"harnessed","session":"","agent":"","unread":0,"assignments":0}]`)
	out, code := cli(t, api, "list", "peers")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if code != 0 || len(lines) != 2 || lines[0] != "abc 1\tpeer1\tharnessed\tclaude\tsession s1\tinbox 2\ttasks 1\tstale: restart" ||
		!strings.HasPrefix(lines[1], "abc 2\tpeer2\tharnessed\t") || !strings.HasSuffix(lines[1], "\tno session\tinbox 0\ttasks 0") {
		t.Fatalf("list peers %d:\n%s", code, out)
	}
	out, _ = cli(t, api, "list", "peers", "--json")
	if !strings.Contains(out, `"address":"abc 1"`) || !strings.Contains(out, `"unread":2`) {
		t.Fatalf("json %s", out)
	}
}

// The root session is made on demand, kind root, and is permanent: it
// keeps its name, is not killed by tesseract, and comes back.
func TestRootSessionIsPermanent(t *testing.T) {
	api := privateServer(t)
	if _, code := cli(t, api, "ensure", "root"); code != 0 {
		t.Fatal("ensure root")
	}
	m, ok, _ := lookup("root")
	if !ok || m.Kind != "root" || !strings.Contains(fakeCalls(t, api), "harness peer open --root") {
		t.Fatalf("root record %+v, calls %s", m, fakeCalls(t, api))
	}
	for _, option := range []string{"pane-border-status", "pane-border-format"} {
		if out, _ := api.Command("show-options", "-w", "-qv", "-t", "=root:", option); strings.TrimSpace(out) != "" {
			t.Fatalf("root set %s to %q", option, out)
		}
	}
	if _, err := tmux.KillSessionSafely(api, "root"); err == nil {
		t.Fatal("tesseract killed root")
	}
	if err := api.RenameSession("root", "other"); err == nil {
		t.Fatal("root was renamed")
	}
	newSession(t, api, "abc")
	cli(t, api, "manage", "session", "abc")
	if err := api.RenameSession("abc", "root"); err == nil {
		t.Fatal("a session took root's name")
	}
	if err := api.RenameSession("abc", "a b"); err == nil {
		t.Fatal("a managed session took a name with a space")
	}
	if err := api.RenameSession("abc", "def9"); err != nil {
		t.Fatal(err)
	}
	if got, err := Resolve(api, "def9", 1); err != nil || got == "" {
		t.Fatalf("a renamed managed session lost its record: %v", err)
	}
	mustTmux(t, api, "rename-session", "-t", "=root", "elsewhere")
	if _, code := cli(t, api, "enforce", "root"); code != 0 || !api.HasSession("root") || api.HasSession("elsewhere") {
		t.Fatal("a renamed root was not put back")
	}
	mustTmux(t, api, "kill-session", "-t", "=root")
	if err := Reapply(api); err != nil || !api.HasSession("root") {
		t.Fatalf("root was not restored: %v", err)
	}
	if got := mustTmux(t, api, "show-hooks", "-g", "session-closed"); !strings.Contains(got, "enforce root") {
		t.Fatalf("session-closed hook %q", got)
	}
}

// A free root pane is an idle shell; a busy one makes tesseract add a
// pane. A run's pane looks like its mode until it ends.
func TestRootPanesForRuns(t *testing.T) {
	api := privateServer(t)
	out, code := cli(t, api, "free", "root", "pane")
	first := strings.TrimSpace(out)
	if code != 0 || first == "" {
		t.Fatalf("free root pane: %s", out)
	}
	if _, code := cli(t, api, "start", "root", first, "jfdi", "--", "sleep", "30"); code != 0 {
		t.Fatal("start root")
	}
	r, _ := row(api, "root")
	if paneOptionValue(api, r[0].ID, rootModeOption) != "jfdi" || paneOptionValue(api, r[0].ID, "window-style") != rootModeStyle["jfdi"] {
		t.Fatal("the jfdi pane does not look like jfdi")
	}
	out, _ = cli(t, api, "free", "root", "pane")
	second := strings.TrimSpace(out)
	if second == first || second == "" {
		t.Fatalf("a busy root pane was handed out: %q", second)
	}
	cli(t, api, "start", "root", second, "interventionist", "--", "sleep", "30")
	r, _ = row(api, "root")
	if len(r) != 2 || paneOptionValue(api, r[1].ID, "window-style") != rootModeStyle["interventionist"] || rootModeStyle["interventionist"] == rootModeStyle["jfdi"] {
		t.Fatal("the interventionist pane does not look different")
	}
	if _, code := cli(t, api, "end", "root", first); code != 0 || paneOptionValue(api, r[0].ID, rootModeOption) != "" {
		t.Fatal("end root kept the mode")
	}
	newSession(t, api, "abc")
	cli(t, api, "manage", "session", "abc")
	if _, code := cli(t, api, "start", "root", "peer"+strings.TrimPrefix(second, "peer")+"x", "jfdi", "--", "true"); code == 0 {
		t.Fatal("start root on an unknown peer")
	}
	abc, _ := Resolve(api, "abc", 1)
	if _, code := cli(t, api, "start", "root", abc, "jfdi", "--", "true"); code == 0 {
		t.Fatal("a work pane ran root")
	}
}

// The release key sends the focused pane's oldest pending request to c3po.
func TestReleaseKeyAndRequestMark(t *testing.T) {
	api := privateServer(t)
	newSession(t, api, "xyz")
	cli(t, api, "manage", "session", "xyz")
	r, _ := row(api, "xyz")
	if _, code := cli(t, api, "mark", "request", "peer1", "jfdi 4 pending"); code != 0 || paneOptionValue(api, r[0].ID, requestOption) != "[jfdi 4 pending]" {
		t.Fatal("mark request")
	}
	fakeReply(t, api, "harness-root-pending---peer", `[{"id":4,"kind":"jfdi","peer":"peer1","want":"rotate the key"}]`)
	fakeReply(t, api, "harness-root-release-4", "released jfdi request 4: jfdi run 1 at root 1\n")
	out, code := cli(t, api, "release", "request", "--pane", r[0].ID)
	if code != 0 || !strings.Contains(out, "released jfdi request 4") || !strings.Contains(fakeCalls(t, api), "harness root release 4") {
		t.Fatalf("release key: %d %s\n%s", code, out, fakeCalls(t, api))
	}
	cli(t, api, "decline", "request", "--pane", r[0].ID)
	if !strings.Contains(fakeCalls(t, api), "harness root decline 4") {
		t.Fatal("decline key")
	}
	cli(t, api, "mark", "request", "peer1")
	if paneOptionValue(api, r[0].ID, requestOption) != "" {
		t.Fatal("an empty mark did not clear")
	}
	fakeReply(t, api, "harness-root-pending---json", `[{"id":4,"kind":"jfdi","peer":"peer1","want":"rotate the key\n\nctx"}]`)
	if out, _ := cli(t, api, "list", "requests"); out != "4\tjfdi\txyz 1\trotate the key\n" {
		t.Fatalf("list requests %q", out)
	}
	mustTmux(t, api, "source-file", filepath.Join("..", "..", "tmux", "tmux.conf.d", "60-session-controls.conf"))
	if got := mustTmux(t, api, "list-keys", "-T", "prefix", "g"); !strings.Contains(got, "\" release ") {
		t.Fatalf("release key binding %q", got)
	}
	fakeReply(t, api, "harness-root-pending---json", `[{"id":4,"kind":"jfdi","peer":"peer1","want":"one"},{"id":5,"kind":"jfdi","peer":"peer1","want":"two"},{"id":6,"kind":"intervention","peer":"peer1","want":"keep"}]`)
	fakeReply(t, api, "harness-root-release-4", "released jfdi request 4\n")
	fakeReply(t, api, "harness-root-release-5", "released jfdi request 5\n")
	out, code = cli(t, api, "release")
	calls := fakeCalls(t, api)
	if code != 0 || !strings.Contains(out, "released jfdi request 4") || !strings.Contains(out, "released jfdi request 5") || !strings.Contains(calls, "harness root release 4") || !strings.Contains(calls, "harness root release 5") || strings.Contains(calls, "harness root release 6") {
		t.Fatalf("release all jfdi: %d %s\n%s", code, out, calls)
	}
	for _, key := range []string{"K", "R"} {
		if got := mustTmux(t, api, "list-keys", "-T", "prefix", key); !strings.Contains(got, "root") {
			t.Fatalf("%s does not guard root: %q", key, got)
		}
	}
}

// The approval view lists interventions with their refusal, decides by id,
// and lists unexplained jfdi runs, all through c3po.
func TestApprovalView(t *testing.T) {
	api := privateServer(t)
	newSession(t, api, "xyz")
	cli(t, api, "manage", "session", "xyz")
	fakeReply(t, api, "harness-root-pending---json", `[{"id":5,"kind":"intervention","peer":"peer1","want":"push tags","refused_action":"push","guard":"git"}]`)
	if out, _ := cli(t, api, "list", "requests"); out != "5\tintervention\txyz 1\tpush tags\trefused push by git\n" {
		t.Fatalf("list requests %q", out)
	}
	fakeReply(t, api, "harness-root-release-5", "released intervention request 5\n")
	if out, code := cli(t, api, "release", "request", "5"); code != 0 || out != "released intervention request 5\n" {
		t.Fatalf("release by id %q", out)
	}
	cli(t, api, "decline", "request", "6")
	if !strings.Contains(fakeCalls(t, api), "harness root decline 6") {
		t.Fatal("decline by id")
	}
	fakeReply(t, api, "harness-root-unexplained---json", `[{"id":2,"agent":"claude","request_id":3,"want":"rotate the key\nctx","ended_at":9}]`)
	if out, _ := cli(t, api, "list", "unexplained"); out != "2\tclaude\tended\trotate the key\n" {
		t.Fatalf("list unexplained %q", out)
	}
}
