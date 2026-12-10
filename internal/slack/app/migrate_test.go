package app

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A local database under the old name is copied, adopted as tesseract-slack,
// and left in place. keep restore is not asked.
func TestMigrationCopiesTheLocalLegacyDatabase(t *testing.T) {
	root := t.TempDir()
	backup := novemberBackup(t, root)
	dir, logPath := fakeKeepEnv(t, root, "echo 'restore must not run' >&2\nexit 9")
	legacy := dbFile(legacyDatabaseName)
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(backup)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	focus, created, err := ensureFocus(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	if created || focus.After != novAfter || len(focus.Read) != 1 || focus.Read[0].MessageID != novMark {
		t.Fatalf("focus = %#v created %v", focus, created)
	}
	live := dbFile(focusDatabaseName)
	log, _ := os.ReadFile(logPath)
	if string(log) != "keep adopt tesseract-slack "+live+"\n" {
		t.Fatalf("nebula log = %q", log)
	}
	if info, err := os.Stat(live); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("runtime file: %v %v", info, err)
	}
	if kept, err := os.ReadFile(legacy); err != nil || !bytes.Equal(kept, raw) {
		t.Fatalf("old database changed: %v", err)
	}
	if _, err := os.Stat(live + ".legacy"); !os.IsNotExist(err) {
		t.Fatalf("copy left a temp file: %v", err)
	}
}

// With no local database and no tesseract-slack backup, the old backup is
// restored into the new file and published as tesseract-slack.
func TestMigrationRestoresTheLegacyBackup(t *testing.T) {
	root := t.TempDir()
	backup := novemberBackup(t, root)
	get := "case \"$2\" in *tesseract-slack.sqlite) echo \"s3 get: $2: not found\" >&2; exit 1;; esac\ncp " + backup + " \"$3\""
	dir, logPath := fakeKeepEnv(t, root, get)
	now := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	focus, created, err := ensureFocus(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	if created || focus.After != novAfter || len(focus.Read) != 1 || len(focus.Teams) != 1 {
		t.Fatalf("focus = %#v created %v", focus, created)
	}
	live := dbFile(focusDatabaseName)
	want := "keep restore tesseract-slack " + live + "\n" +
		"keep restore " + legacyDatabaseName + " " + live + "\n" +
		"keep mark tesseract-slack " + live + "\n"
	log, _ := os.ReadFile(logPath)
	if string(log) != want {
		t.Fatalf("nebula log = %q", log)
	}
	if _, err := os.Stat(dbFile(legacyDatabaseName)); !os.IsNotExist(err) {
		t.Fatalf("migration made a database under the old name: %v", err)
	}
}

// A local database under the old name with no rows is not adopted.
func TestMigrationSkipsAnEmptyLegacyDatabase(t *testing.T) {
	root := t.TempDir()
	backup := novemberBackup(t, root)
	dir, logPath := fakeKeepEnv(t, root, "cp "+backup+" \"$3\"")
	legacy := dbFile(legacyDatabaseName)
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := applyModels(legacy, focusORM); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ensureFocus(dir, time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	log, _ := os.ReadFile(logPath)
	if string(log) != "keep restore tesseract-slack "+dbFile(focusDatabaseName)+"\n" {
		t.Fatalf("nebula log = %q", log)
	}
}

func TestStateDirIsTesseractSlack(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SLK_STATE_DIR", "")
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_STATE_HOME", "")
	if got, want := stateDir(), filepath.Join(root, "home", ".local", "state", "tesseract", "slack"); got != want {
		t.Fatalf("stateDir = %s, want %s", got, want)
	}
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "xdg"))
	if got, want := stateDir(), filepath.Join(root, "xdg", "tesseract", "slack"); got != want {
		t.Fatalf("stateDir = %s, want %s", got, want)
	}
	t.Setenv("SLK_STATE_DIR", filepath.Join(root, "override"))
	if got := stateDir(); got != filepath.Join(root, "override") {
		t.Fatalf("SLK_STATE_DIR ignored: %s", got)
	}
}

// The old board is copied once, and the old directory stays.
func TestLegacyBoardIsCopiedOnce(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "xdg")
	t.Setenv("SLK_STATE_DIR", "")
	t.Setenv("XDG_STATE_HOME", state)
	legacy := filepath.Join(state, legacyStateName, "board.json")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte(`{"ok":true,"error":"old"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := stateDir()
	board, err := loadBoard(dir)
	if err != nil || board.Error != "old" {
		t.Fatalf("board = %#v %v", board, err)
	}
	if err := saveBoard(dir, Board{OK: true, Error: "new"}); err != nil {
		t.Fatal(err)
	}
	stateDir()
	if board, err := loadBoard(dir); err != nil || board.Error != "new" {
		t.Fatalf("the old board came back: %#v %v", board, err)
	}
	if _, err := os.Stat(legacy); err != nil {
		t.Fatalf("old board: %v", err)
	}
}

// SLK_STATE_DIR names its own directory, so nothing is copied into it.
func TestStateOverrideCopiesNoBoard(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "xdg"))
	t.Setenv("SLK_STATE_DIR", filepath.Join(root, "override"))
	legacy := filepath.Join(root, "xdg", legacyStateName, "board.json")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte(`{"ok":true}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(boardPath(stateDir())); !os.IsNotExist(err) {
		t.Fatalf("override got a board: %v", err)
	}
}
