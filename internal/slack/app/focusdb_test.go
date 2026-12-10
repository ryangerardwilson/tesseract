package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	legacyAfter = "1792135300.765609"
	novAfter    = "1794976200.000000"
	novMark     = "D1:1794977000.000100"
)

// fakeKeepEnv points HOME and the runtime database at root and puts a fake
// nebula on NEBULA_BIN. Its keep restore runs getBody as s3 get would, with
// $3 the destination, and answers as nebula keep does: restored, fresh with
// an empty file when the backup is absent, or a failure that makes no file.
// keep mark is logged and does nothing else.
func fakeKeepEnv(t *testing.T, root, getBody string) (string, string) {
	t.Helper()
	home := filepath.Join(root, "home")
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("SQLX_ROOT", "")
	t.Setenv("SQLX_RUNTIME", filepath.Join(root, "runtime"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "xdg"))
	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(root, "nebula.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + logPath + "\n" +
		"if [ \"$1\" = keep ] && [ \"$2\" = restore ]; then\n" +
		"  dest=$4\n  mkdir -p \"$(dirname \"$dest\")\"\n  set -- get \"s3://backups/$3.sqlite\" \"$dest\"\n" +
		"  msg=$( { " + getBody + "\n  } 2>&1 ); rc=$?\n" +
		"  if [ $rc -eq 0 ]; then echo \"restored $dest\"; exit 0; fi\n" +
		"  case \"$msg\" in *'not found'*) : > \"$dest\"; echo \"fresh $dest\"; exit 0;; esac\n" +
		"  echo \"$msg\" >&2; exit 1\nfi\n"
	nebula := filepath.Join(binDir, "nebula")
	if err := os.WriteFile(nebula, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NEBULA_BIN", nebula)
	legacy := filepath.Join(home, ".local", "state", "slk", "focus.json")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	raw := `{"since":"1790734228.440536","after":"` + legacyAfter + `","read":[{"preset":"1","message_id":"D1:1792000000.000100"}]}` + "\n"
	if err := os.WriteFile(legacy, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	return productionStateDir(), logPath
}

func novemberBackup(t *testing.T, root string) string {
	t.Helper()
	path := filepath.Join(root, "backup.sqlite")
	if err := applyModels(path, focusORM); err != nil {
		t.Fatal(err)
	}
	sql := "INSERT INTO meta(key, value) VALUES ('since', '1790734228.440536'), ('after', '" + novAfter + "');\n" +
		"INSERT INTO focus_read(preset, message_id) VALUES ('1', '" + novMark + "');\n" +
		"INSERT INTO focus_team(preset, url, team_id) VALUES ('1', 'https://acme.slack.com/', 'T0ACME0001');\n"
	if err := sqliteExec(path, sql); err != nil {
		t.Fatal(err)
	}
	return path
}

// assertNoLegacyCursor checks that the runtime database, the file keep
// would back up, does not hold the legacy cursor.
func assertNoLegacyCursor(t *testing.T) {
	t.Helper()
	var rows []struct {
		Value string `json:"value"`
	}
	if err := sqliteQueryJSON(dbFile(focusDatabaseName), "SELECT value FROM meta", &rows); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.Value == legacyAfter {
			t.Fatal("the desk kept the legacy cursor")
		}
	}
}

func TestBootRestoresBackupOverLegacyFocus(t *testing.T) {
	root := t.TempDir()
	backup := novemberBackup(t, root)
	dir, logPath := fakeKeepEnv(t, root, "cp "+backup+" \"$3\"")
	now := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	focus, created, err := ensureFocus(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	if created || focus.After != novAfter || len(focus.Read) != 1 || focus.Read[0].MessageID != novMark {
		t.Fatalf("focus = %#v created %v", focus, created)
	}
	if len(focus.Teams) != 1 || focus.Teams[0].TeamID != "T0ACME0001" {
		t.Fatalf("teams = %#v", focus.Teams)
	}
	if focus, err = loadFocus(dir); err != nil || focus.After != novAfter || len(focus.Read) != 1 {
		t.Fatalf("reload = %#v err %v", focus, err)
	}
	log, _ := os.ReadFile(logPath)
	if string(log) != "keep restore tesseract-slack "+dbFile(focusDatabaseName)+"\n" {
		t.Fatalf("nebula log = %q", log)
	}
	assertNoLegacyCursor(t)
	if _, err := os.Stat(dbFile(focusDatabaseName)); err != nil {
		t.Fatalf("runtime file: %v", err)
	}
}

func TestBootGetFailureStopsTheDesk(t *testing.T) {
	root := t.TempDir()
	dir, logPath := fakeKeepEnv(t, root, "echo 'dial tcp 10.0.0.2:22: connection refused' >&2\nexit 2")
	now := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	if _, _, err := ensureFocus(dir, now); err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("ensureFocus err = %v", err)
	}
	if _, err := markRead(dir, "1", novMark, now); err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("markRead err = %v", err)
	}
	if _, err := focusedBoard(dir, now); err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("focusedBoard err = %v", err)
	}
	if err := saveFocus(dir, focusState{Since: novAfter, After: novAfter}); err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("saveFocus err = %v", err)
	}
	log, _ := os.ReadFile(logPath)
	if strings.Contains(string(log), "keep mark") {
		t.Fatalf("nebula log = %q", log)
	}
	if _, err := os.Stat(dbFile(focusDatabaseName)); !os.IsNotExist(err) {
		t.Fatalf("runtime file created: %v", err)
	}
}

func TestBootNotFoundStartsAnEmptyDesk(t *testing.T) {
	root := t.TempDir()
	dir, _ := fakeKeepEnv(t, root, "echo \"s3 get: $2: not found\" >&2\nexit 1")
	now := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	focus, created, err := ensureFocus(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	if !created || len(focus.Read) != 0 || focus.Since != formatTS(now) || focus.After != focus.Since || len(focus.Teams) != 0 {
		t.Fatalf("focus = %#v created %v", focus, created)
	}
	assertNoLegacyCursor(t)
}
