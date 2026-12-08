package snapshot

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The harness PATH shims route the bare agent names to the c3po launcher.
// Restore emits the bare names, never names c3po, and never runs it.
func TestRestoreLeavesLaunchingToTheHarnessShims(t *testing.T) {
	const id = "01a1e190-c2f6-7332-9ceb-cd46670c350b"
	tests := []struct {
		name    string
		pane    PaneSnapshot
		command string
		tool    string
		args    []string
	}{
		{name: "codex", pane: PaneSnapshot{Kind: "codex", ResumeID: id}, command: "codex resume '" + id + "'", tool: "codex", args: []string{"resume", id}},
		{name: "codex with a profile", pane: PaneSnapshot{Kind: "codex", ResumeID: id, CodexProfile: "zai"}, command: "codex --profile 'zai' resume '" + id + "'", tool: "codex", args: []string{"--profile", "zai", "resume", id}},
		{name: "grok", pane: PaneSnapshot{Kind: "grok", ResumeID: id}, command: "grok --resume '" + id + "'", tool: "grok", args: []string{"--resume", id}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got, want := restoreCommand(test.pane), `"${SHELL:-/bin/sh}" -lc `+shellQuoted(test.command)+`; exec "${SHELL:-/bin/sh}"`; got != want {
				t.Fatalf("restoreCommand() = %q, want %q", got, want)
			}
			home := restoreThroughTmux(t, test.tool, test.pane)
			data, err := os.ReadFile(filepath.Join(home, test.tool+".args"))
			if err != nil {
				t.Fatalf("%s did not run: %v", test.tool, err)
			}
			got := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
			if want := append([]string{test.tool}, test.args...); !reflect.DeepEqual(got, want) {
				t.Fatalf("restore ran %q, want %q", got, want)
			}
			if _, err := os.Stat(filepath.Join(home, "c3po.args")); !os.IsNotExist(err) {
				t.Fatalf("restore ran c3po: %v", err)
			}
		})
	}
	for _, kind := range []string{"shell", "codex", "grok", "c3po", "r2d2"} {
		pane := PaneSnapshot{Kind: kind, ResumeID: id, CodexProfile: "zai", Screen: "o"}
		if got := restoreCommand(pane); strings.Contains(got, "c3po") {
			t.Fatalf("restoreCommand(%s) = %q names c3po", kind, got)
		}
	}
}

// shellQuoted is tmux.ShellQuote spelled out, so the expected command does
// not come from the code under test.
func shellQuoted(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'"'"'`) + "'"
}

// restoreThroughTmux restores one pane on an isolated tmux server whose login
// profile puts stand-ins for tool and c3po on PATH. It returns the home once
// the pane's agent has exited to the fallback shell.
func restoreThroughTmux(t *testing.T, tool string, pane PaneSnapshot) string {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux is not installed")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	home := loginProfileHome(t, bash, tool)
	record := "#!/bin/sh\nprintf '%s\\n' \"$(basename \"$0\")\" \"$@\" > \"$HOME/$(basename \"$0\").args\"\n"
	for _, name := range []string{tool, "c3po"} {
		if err := os.WriteFile(filepath.Join(home, "tools", name), []byte(record), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	api := bareTmuxServer(t, home)
	pane.CWD = filepath.Join(home, "workspace")
	saved := &SavedSnapshot{Sessions: []SessionSnapshot{{
		Name:    "agent",
		Windows: []WindowSnapshot{{Name: tool, Panes: []PaneSnapshot{pane}}},
	}}}
	if result := RestoreSnapshot(api, saved); len(result.RestoredSessions) != 1 {
		t.Fatalf("RestoreSnapshot() = %#v, want the agent session restored", result)
	}
	waitForFile(t, filepath.Join(home, "fallback"))
	return home
}

// The broker opens a child Session's tmux window from outside the sandbox.
// Tesseract lists and saves it like any other pane and starts no agent.
func TestBrokerWindowIsAnOrdinaryPane(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux is not installed")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	const thread = "01a1e190-c2f6-7332-9ceb-cd46670c350b"
	home := loginProfileHome(t, bash, "c3po")
	isolateSQLX(t, home)
	api := bareTmuxServer(t, home)
	workspace := filepath.Join(home, "workspace")
	openWorkerWindow(t, home, thread)

	panes, err := api.ListPanes("bar:worker")
	if err != nil || len(panes) != 1 {
		t.Fatalf("ListPanes(bar:worker) = %#v, %v, want the worker pane", panes, err)
	}
	if _, err := WriteRuntimeSnapshot(api, nil); err != nil {
		t.Fatalf("WriteRuntimeSnapshot() failed: %v", err)
	}
	saved, err := LoadSavedSnapshot(home)
	if err != nil {
		t.Fatalf("LoadSavedSnapshot() failed: %v", err)
	}
	want := WindowSnapshot{Name: "worker", Panes: []PaneSnapshot{{CWD: workspace, Kind: "codex", ResumeID: thread}}}
	if got := savedWindow(saved, "bar", "worker"); !reflect.DeepEqual(got, want) {
		t.Fatalf("saved worker window = %#v, want %#v", got, want)
	}
	if data, _ := os.ReadFile(filepath.Join(home, "worker.starts")); string(data) != "start\n" {
		t.Fatalf("worker started %q, want once by the broker", data)
	}
	if _, err := os.Stat(filepath.Join(home, "c3po.args")); !os.IsNotExist(err) {
		t.Fatalf("tesseract ran c3po: %v", err)
	}
}

// openWorkerWindow opens bar:worker as the broker does, from outside
// tesseract. The worker stands in for codex: it counts its starts and holds
// its rollout file open, as codex does.
func openWorkerWindow(t *testing.T, home, thread string) {
	t.Helper()
	worker := filepath.Join(home, "worker", "codex")
	if err := os.MkdirAll(filepath.Dir(worker), 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\necho start >> \"$HOME/worker.starts\"\nexec 3>>\"$HOME/rollout-2026-12-08T00-00-00-" + thread + ".jsonl\"\nsleep 60\n"
	if err := os.WriteFile(worker, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	broker := exec.Command("tmux", "-S", filepath.Join(home, "tmux.sock"), "new-window", "-d", "-t", "bar", "-n", "worker", "-c", filepath.Join(home, "workspace"), worker)
	if output, err := broker.CombinedOutput(); err != nil {
		t.Fatalf("broker new-window: %v: %s", err, output)
	}
	waitForFile(t, filepath.Join(home, "worker.starts"))
}

// harnessPane is a Codex pane that ran in harness Session S with its worktree,
// an on-disk scratch directory holding a file, and two unreleased leases.
func harnessPane(t *testing.T, thread string) PaneSnapshot {
	t.Helper()
	dir := t.TempDir()
	scratch := filepath.Join(dir, "scratch")
	if err := os.Mkdir(scratch, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(scratch, "notes"), []byte("kept\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return PaneSnapshot{
		CWD:              dir,
		Kind:             "codex",
		ResumeID:         thread,
		CodexProfile:     "zai",
		HarnessSessionID: "S-01a1e190",
		Worktree:         filepath.Join(dir, "worktree"),
		ScratchDir:       scratch,
		Leases:           []Lease{{Kind: "port", Name: "8080"}, {Kind: "branch", Name: "it's-mine"}},
	}
}

// A restored agent pane comes back with its harness Session, worktree, and
// scratch directory on the record, in the same sqlite file and tables. The
// pane command is the one a pane outside the harness gets.
func TestRestoredPaneReturnsToItsHarnessSession(t *testing.T) {
	const thread = "01a1e190-c2f6-7332-9ceb-cd46670c350b"
	home := t.TempDir()
	isolateSQLX(t, home)
	pane := harnessPane(t, thread)
	saved := &SavedSnapshot{Version: Version, CapturedAt: 1, Sessions: []SessionSnapshot{{
		Name: "agent",
		Windows: []WindowSnapshot{{Name: "codex", Panes: []PaneSnapshot{
			pane,
			{CWD: "/", Kind: "shell"},
			{CWD: "/", Kind: "grok", ResumeID: thread},
		}}},
	}}}
	if err := writeSavedSnapshot(home, saved); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadSavedSnapshot(home)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded, saved) {
		t.Fatalf("loaded = %+v, want %+v", loaded, saved)
	}
	entries, err := os.ReadDir(filepath.Join(home, "sqlx", "data"))
	if err != nil || len(entries) != 1 || entries[0].Name() != databaseName+".sqlite" {
		t.Fatalf("data files = %v, %v; want only %s.sqlite", entries, err, databaseName)
	}
	var tables []struct {
		Name string `json:"name"`
	}
	db := dbFile(databaseName)
	if err := sqliteQueryJSON(db, "SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name", &tables); err != nil {
		t.Fatal(err)
	}
	want := "pane_snapshot saved_snapshot session_agent session_snapshot window_snapshot"
	if got := tableNames(tables); got != want {
		t.Fatalf("tables = %q, want %q", got, want)
	}

	restored := loaded.Sessions[0].Windows[0].Panes[0]
	outside := PaneSnapshot{CWD: restored.CWD, Kind: restored.Kind, ResumeID: restored.ResumeID, CodexProfile: restored.CodexProfile}
	if got, want := restoreCommand(restored), restoreCommand(outside); got != want {
		t.Fatalf("restoreCommand() = %q, want the command outside the harness %q", got, want)
	}
	runHome := restoreThroughTmux(t, "codex", restored)
	data, err := os.ReadFile(filepath.Join(runHome, "codex.args"))
	if want := "codex\n--profile\nzai\nresume\n" + thread + "\n"; err != nil || string(data) != want {
		t.Fatalf("restore ran %q, %v; want %q", data, err, want)
	}
	if data, err := os.ReadFile(filepath.Join(restored.ScratchDir, "notes")); err != nil || string(data) != "kept\n" {
		t.Fatalf("scratch notes = %q, %v; want them intact", data, err)
	}
}

func tableNames(rows []struct {
	Name string `json:"name"`
}) string {
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		names = append(names, row.Name)
	}
	return strings.Join(names, " ")
}

// The next snapshot of a restored pane keeps its Session and the leases it
// still holds unreleased, so a later restore returns the same set.
func TestRestoredPaneKeepsItsUnreleasedLeases(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux is not installed")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	const thread = "01a1e190-c2f6-7332-9ceb-cd46670c350b"
	home := loginProfileHome(t, bash, "c3po")
	isolateSQLX(t, home)
	api := bareTmuxServer(t, home)
	workspace := filepath.Join(home, "workspace")
	pane := harnessPane(t, thread)
	pane.CWD = workspace
	pane.CodexProfile = ""
	other := PaneSnapshot{CWD: workspace, Kind: "codex", ResumeID: "01a1e190-0000-7000-8000-000000000002", HarnessSessionID: "S-other", Leases: []Lease{{Kind: "port", Name: "9090"}}}
	previous := &SavedSnapshot{Version: Version, CapturedAt: 1, Sessions: []SessionSnapshot{{
		Name:         "bar",
		LastAccessed: time.Now().Unix(),
		Windows:      []WindowSnapshot{{Name: "worker", Panes: []PaneSnapshot{pane, other}}},
	}}}
	if err := writeSavedSnapshot(home, previous); err != nil {
		t.Fatal(err)
	}
	openWorkerWindow(t, home, thread)

	if _, err := WriteRuntimeSnapshot(api, nil); err != nil {
		t.Fatalf("WriteRuntimeSnapshot() failed: %v", err)
	}
	saved, err := LoadSavedSnapshot(home)
	if err != nil {
		t.Fatal(err)
	}
	want := WindowSnapshot{Name: "worker", Panes: []PaneSnapshot{pane}}
	if got := savedWindow(saved, "bar", "worker"); !reflect.DeepEqual(got, want) {
		t.Fatalf("saved worker window = %#v, want %#v", got, want)
	}
}

func savedWindow(saved *SavedSnapshot, session, window string) WindowSnapshot {
	for _, s := range saved.Sessions {
		for _, w := range s.Windows {
			if s.Name == session && w.Name == window {
				w.Layout = ""
				return w
			}
		}
	}
	return WindowSnapshot{}
}
