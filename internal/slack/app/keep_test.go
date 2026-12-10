package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// buildDesk builds the helper binary once per test.
func buildDesk(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "tesseract")
	cmd := exec.Command("go", "build", "-o", bin, "../../../cmd/tesseract")
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return bin
}

// fakeNebula is a nebula on NEBULA_BIN whose keep mark only logs, and an
// s3 on PATH that fails loudly: the desk must not call it.
func fakeNebula(t *testing.T, root string) (nebulaLog, s3Log string) {
	t.Helper()
	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	nebulaLog = filepath.Join(root, "nebula.log")
	s3Log = filepath.Join(root, "s3.log")
	nebula := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + nebulaLog + "\n"
	if err := os.WriteFile(filepath.Join(binDir, "nebula"), []byte(nebula), 0o755); err != nil {
		t.Fatal(err)
	}
	s3 := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + s3Log + "\nsleep 5\n"
	if err := os.WriteFile(filepath.Join(binDir, "s3"), []byte(s3), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("NEBULA_BIN", filepath.Join(binDir, "nebula"))
	return nebulaLog, s3Log
}

func deskEnv(t *testing.T, root string) string {
	t.Helper()
	state := filepath.Join(root, "state")
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("SQLX_ROOT", "")
	t.Setenv("SLK_STATE_DIR", state)
	t.Setenv("SQLX_RUNTIME", filepath.Join(root, "runtime"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "xdg"))
	return state
}

// seedDesk writes a focus state and one desk row without starting a
// publisher: wakeBackup is a no-op inside the test binary.
func seedDesk(t *testing.T, state string) string {
	t.Helper()
	const since = "1700000000.000000"
	if err := saveFocus(state, focusState{Since: since, After: since, Read: []focusRead{}}); err != nil {
		t.Fatal(err)
	}
	id := "D1:1700000001.000100"
	board := Board{OK: true, Workspaces: []Workspace{{
		Preset: "1", Name: "default",
		DMs: []Item{{MessageID: id, TS: "1700000001.000100", Text: "ping"}},
	}}}
	if err := saveBoard(state, board); err != nil {
		t.Fatal(err)
	}
	return id
}

func unusedWaitFor(t *testing.T, within time.Duration, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestReadCommitsAndHandsTheFileToKeep(t *testing.T) {
	bin := buildDesk(t)
	root := t.TempDir()
	state := deskEnv(t, root)
	id := seedDesk(t, state)
	nebulaLog, s3Log := fakeNebula(t, root)
	live := dbFile(focusDatabaseName)

	start := time.Now()
	out, err := exec.Command(bin, "slack", "read", "1", id).Output()
	took := time.Since(start)
	if err != nil {
		t.Fatalf("read: %v %s", err, out)
	}
	t.Logf("read returned in %v", took)
	if took > 300*time.Millisecond {
		t.Fatalf("read took %v", took)
	}
	var board Board
	if err := json.Unmarshal(out, &board); err != nil {
		t.Fatalf("read did not print the desk: %v %q", err, out)
	}
	if len(board.Workspaces) != 1 || len(board.Workspaces[0].DMs) != 0 {
		t.Fatalf("read left the row: %#v", board.Workspaces)
	}
	log, _ := os.ReadFile(nebulaLog)
	if string(log) != "keep mark tesseract-slack "+live+"\n" {
		t.Fatalf("nebula ran %q", log)
	}
	if _, err := os.Stat(s3Log); !os.IsNotExist(err) {
		body, _ := os.ReadFile(s3Log)
		t.Fatalf("the desk called s3 itself: %q", body)
	}
	var reads []struct {
		MessageID string `json:"message_id"`
	}
	if err := sqliteQueryJSON(live, "SELECT message_id FROM focus_read", &reads); err != nil || len(reads) != 1 || reads[0].MessageID != id {
		t.Fatalf("committed read set = %#v %v", reads, err)
	}
}

// The installed desk finds nebula on PATH when NEBULA_BIN is unset.
func TestTheDeskFindsNebulaOnPath(t *testing.T) {
	bin := buildDesk(t)
	root := t.TempDir()
	state := deskEnv(t, root)
	id := seedDesk(t, state)
	nebulaLog, _ := fakeNebula(t, root)
	t.Setenv("NEBULA_BIN", "")
	if out, err := exec.Command(bin, "slack", "read", "1", id).CombinedOutput(); err != nil {
		t.Fatalf("read: %v %s", err, out)
	}
	log, _ := os.ReadFile(nebulaLog)
	if string(log) != "keep mark tesseract-slack "+dbFile(focusDatabaseName)+"\n" {
		t.Fatalf("nebula ran %q", log)
	}
}

// Without nebula the desk cannot reach its backup, so a missing database
// stays missing and the command fails instead of starting an empty desk.
func TestTheDeskWithoutNebulaLeavesAMissingDatabaseMissing(t *testing.T) {
	bin := buildDesk(t)
	root := t.TempDir()
	deskEnv(t, root)
	t.Setenv("NEBULA_BIN", "")
	t.Setenv("PATH", t.TempDir())
	out, err := exec.Command(bin, "slack", "show").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "nebula is not on PATH") {
		t.Fatalf("show: %v %s", err, out)
	}
	if _, err := os.Stat(dbFile(focusDatabaseName)); !os.IsNotExist(err) {
		t.Fatalf("show made a database: %v", err)
	}
}

// A test binary is given no nebula. With NEBULA_BIN unset it calls none,
// even with one on PATH: a missing desk starts empty and a save marks nothing.
func TestATestBinaryCallsNoNebula(t *testing.T) {
	root := t.TempDir()
	dir, logPath := fakeKeepEnv(t, root, "exit 0")
	t.Setenv("NEBULA_BIN", "")
	t.Setenv("PATH", filepath.Join(root, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	focus, created, err := ensureFocus(dir, time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC))
	if err != nil || !created {
		t.Fatalf("ensureFocus created %v err %v", created, err)
	}
	if err := saveFocus(dir, focus); err != nil {
		t.Fatal(err)
	}
	if log, err := os.ReadFile(logPath); !os.IsNotExist(err) {
		t.Fatalf("nebula ran: %q %v", log, err)
	}
}

func TestAFailedMarkDoesNotFailTheRead(t *testing.T) {
	bin := buildDesk(t)
	root := t.TempDir()
	state := deskEnv(t, root)
	id := seedDesk(t, state)
	fakeNebula(t, root)
	broken := filepath.Join(root, "bin", "nebula")
	if err := os.WriteFile(broken, []byte("#!/bin/sh\necho 'usage: nebula help' >&2\nexit 2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(bin, "slack", "read", "1", id).CombinedOutput(); err != nil {
		t.Fatalf("read failed after it committed: %v %s", err, out)
	}
}

func TestReadWaitsForTheDeskLockInsteadOfFailing(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SQLX_ROOT", filepath.Join(root, "sqlx"))
	state := filepath.Join(root, "state")
	id := seedDesk(t, state)
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	refresh, locked, err := lockRefresh(state)
	if err != nil || !locked {
		t.Fatal(locked, err)
	}
	defer refresh()
	file, err := os.OpenFile(filepath.Join(state, "desk.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
		_ = file.Close()
	}()
	start := time.Now()
	board, err := markRead(state, "1", id, time.Unix(1_700_000_100, 0))
	if err != nil {
		t.Fatalf("read failed while a refresh ran: %v", err)
	}
	if waited := time.Since(start); waited < 250*time.Millisecond {
		t.Fatalf("read did not wait for the desk lock: %v", waited)
	}
	if len(board.Workspaces[0].DMs) != 0 {
		t.Fatalf("read left the row: %#v", board.Workspaces)
	}
}

func TestAStuckDeskLockTimesOut(t *testing.T) {
	state := t.TempDir()
	release, err := lockDeskWithin(state, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	done := make(chan error, 1)
	go func() {
		file, err := os.OpenFile(filepath.Join(state, "desk.lock"), os.O_RDWR, 0o644)
		if err != nil {
			done <- err
			return
		}
		defer file.Close()
		done <- syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	}()
	if err := <-done; err == nil {
		t.Fatal("desk lock was not exclusive")
	}
	if _, err := lockDeskWithin(state, 50*time.Millisecond); !errors.Is(err, errDeskBusy) {
		t.Fatalf("err = %v", err)
	}
}

func TestReadDuringARefreshIsKept(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SQLX_ROOT", filepath.Join(dir, "sqlx"))
	now := time.Unix(1_700_000_000, 0)
	tsDM := "1700000001.000"
	glm := filepath.Join(dir, "glm")
	class := `{"dms":["D1:` + tsDM + `"],"tagged":[],"aware":[]}`
	if err := os.WriteFile(glm, []byte("#!/bin/sh\nprintf '%s\\n' '"+class+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	hold := make(chan struct{})
	holding := make(chan struct{}, 1)
	var block bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		if block && strings.Contains(q, "is:dm") && !strings.Contains(q, "-is:dm") {
			select {
			case holding <- struct{}{}:
			default:
			}
			<-hold
		}
		body := `{"ok":true,"messages":{"matches":[]}}`
		if strings.Contains(q, "is:dm") && !strings.Contains(q, "-is:dm") {
			body = `{"ok":true,"messages":{"matches":[{"ts":"` + tsDM + `","text":"ping","username":"Ada","user":"U2","channel":{"id":"D1","name":"Ada"}}]}}`
		}
		_, _ = io.WriteString(w, body)
	}))
	defer server.Close()
	oldSearch := SearchURL
	SearchURL = server.URL
	t.Cleanup(func() { SearchURL = oldSearch })
	config := filepath.Join(dir, "config.json")
	if err := os.WriteFile(config, []byte(`{"accounts":{"1":{"name":"default","user_id":"U1","token":{"user":"xoxp-a"}}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, "state")
	deps := Deps{Grok: glm, ConfigPath: config, StateDir: state, Now: func() time.Time { return now }, HTTP: server.Client()}
	board, err := Refresh(deps)
	if err != nil || len(board.Workspaces) != 1 || len(board.Workspaces[0].DMs) != 1 {
		t.Fatalf("first refresh = %#v %v", board.Workspaces, err)
	}

	block = true
	type result struct {
		board Board
		err   error
	}
	done := make(chan result, 1)
	go func() {
		b, err := Refresh(deps)
		done <- result{b, err}
	}()
	select {
	case <-holding:
	case <-time.After(5 * time.Second):
		t.Fatal("refresh never reached Slack")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	readDone := make(chan error, 1)
	go func() {
		_, err := markRead(state, "1", "D1:"+tsDM, now)
		readDone <- err
	}()
	select {
	case err := <-readDone:
		if err != nil {
			t.Fatalf("read during refresh: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("read waited for the Slack search")
	}
	close(hold)
	res := <-done
	if res.err != nil {
		t.Fatal(res.err)
	}
	if len(res.board.Workspaces[0].DMs) != 0 {
		t.Fatalf("refresh put back a row read during it: %#v", res.board.Workspaces[0].DMs)
	}
	saved, err := loadBoard(state)
	if err != nil || len(saved.Workspaces[0].DMs) != 0 {
		t.Fatalf("saved desk = %#v %v", saved.Workspaces, err)
	}
	focus, err := loadFocus(state)
	if err != nil || !isRead(focus, "1", "D1:"+tsDM) {
		t.Fatalf("read lost by the merge: %#v %v", focus.Read, err)
	}
}

func TestTheReadSetHoldsOneRowPerMessage(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SQLX_ROOT", filepath.Join(root, "sqlx"))
	state := filepath.Join(root, "state")
	path := dbFile(focusDatabaseName)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	legacy := "CREATE TABLE focus_read (id INTEGER PRIMARY KEY, preset TEXT NOT NULL, message_id TEXT NOT NULL);\n" +
		"INSERT INTO focus_read(preset, message_id) VALUES ('1', 'D1:1.1'), ('1', 'D1:1.1'), ('2', 'D1:1.1');\n"
	if err := sqliteExec(path, legacy); err != nil {
		t.Fatal(err)
	}
	preparedDB.Delete(path)
	if err := addRead(state, "1", "D1:1.1"); err != nil {
		t.Fatal(err)
	}
	if err := addRead(state, "1", "D1:2.2"); err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Preset    string `json:"preset"`
		MessageID string `json:"message_id"`
	}
	if err := sqliteQueryJSON(path, "SELECT preset, message_id FROM focus_read ORDER BY id", &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].MessageID != "D1:1.1" || rows[1].Preset != "2" || rows[2].MessageID != "D1:2.2" {
		t.Fatalf("read set = %#v", rows)
	}
	if err := sqliteExec(path, "INSERT INTO focus_read(preset, message_id) VALUES ('1', 'D1:2.2')"); err == nil {
		t.Fatal("the schema accepted a duplicate read")
	}
}
