package snapshot

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

// A flat tm.sqlite from before schema version 2 becomes tesseract.sqlite with
// its rows linked by id.
func TestLegacyTMDatabaseBecomesTesseract(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SQLX_ROOT", root)
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(data, "tm.sqlite")
	// The oldest flat tables had no agent columns and no pane screen.
	sql := `CREATE TABLE meta (id INTEGER PRIMARY KEY, key TEXT NOT NULL, value TEXT);
CREATE TABLE session (id INTEGER PRIMARY KEY, name TEXT NOT NULL, last_accessed INTEGER,
  active_window_position INTEGER NOT NULL, position INTEGER NOT NULL);
CREATE TABLE "window" (id INTEGER PRIMARY KEY, session_name TEXT NOT NULL, position INTEGER NOT NULL,
  name TEXT NOT NULL, layout TEXT NOT NULL, active_pane_position INTEGER NOT NULL);
CREATE TABLE pane (id INTEGER PRIMARY KEY, session_name TEXT NOT NULL, window_position INTEGER NOT NULL,
  position INTEGER NOT NULL, cwd TEXT NOT NULL, kind TEXT NOT NULL, codex_thread_id TEXT, codex_profile TEXT);
INSERT INTO meta(key, value) VALUES ('version', '1'), ('captured_at', '1700000000'), ('imported_snapshot', '1');
INSERT INTO session(name, last_accessed, active_window_position, position) VALUES ('tm', 1700000000, 0, 0);
INSERT INTO "window"(session_name, position, name, layout, active_pane_position) VALUES ('tm', 0, 'work', 'tiled', 1);
INSERT INTO pane(session_name, window_position, position, cwd, kind, codex_thread_id, codex_profile) VALUES
  ('tm', 0, 0, '/home/user', 'grok', '01a00000-0000-7000-8000-000000000001', NULL),
  ('tm', 0, 1, '/home/user', 'codex', '', 'zai'),
  ('gone', 0, 0, '/home/user', 'shell', NULL, NULL);
`
	cmd := exec.Command("sqlite3", legacy, sql)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("seed: %v %s", err, out)
	}
	db, err := openDB("")
	if err != nil {
		t.Fatal(err)
	}
	if db != filepath.Join(data, "tesseract.sqlite") {
		t.Fatalf("database = %s", db)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("legacy still present: %v", err)
	}
	saved, err := readSavedSnapshot(db)
	if err != nil {
		t.Fatal(err)
	}
	want := &SavedSnapshot{
		Version:    1,
		CapturedAt: 1_700_000_000,
		Sessions: []SessionSnapshot{{
			Name:         "tm",
			LastAccessed: 1_700_000_000,
			Windows: []WindowSnapshot{{
				Name:               "work",
				Layout:             "tiled",
				ActivePanePosition: 1,
				Panes: []PaneSnapshot{
					{CWD: "/home/user", Kind: "grok", ResumeID: "01a00000-0000-7000-8000-000000000001"},
					// A codex pane with no thread restored as a shell, so it is one.
					{CWD: "/home/user", Kind: "shell"},
				},
			}},
		}},
	}
	if !reflect.DeepEqual(saved, want) {
		t.Fatalf("saved = %+v, want %+v", saved, want)
	}
	var flat []struct {
		Name string `json:"name"`
	}
	if err := sqliteQueryJSON(db, "SELECT name FROM sqlite_master WHERE type = 'table' AND name IN ('meta', 'session', 'window', 'pane')", &flat); err != nil {
		t.Fatal(err)
	}
	if len(flat) != 0 {
		t.Fatalf("flat tables left: %+v", flat)
	}
	if version, err := userVersion(db); err != nil || version != schemaVersion {
		t.Fatalf("user_version = %d, %v; want %d", version, err, schemaVersion)
	}
}

// paneSnapshotModelV2 is pane_snapshot at schema version 2, before the
// harness columns.
const paneSnapshotModelV2 = "model pane_snapshot\n" +
	"  id integer primary key\n" +
	"  window_id integer not null references window_snapshot(id) on delete cascade\n" +
	"  position integer not null\n" +
	"  cwd text not null\n" +
	"  kind text not null\n" +
	"  resume_id text\n" +
	"  codex_profile text\n" +
	"  screen text\n" +
	"  check (kind in ('shell', 'codex', 'grok', 'c3po', 'r2d2'))\n" +
	"  check ((kind = 'shell') = (resume_id is null))\n" +
	"  check (codex_profile is null or kind = 'codex')\n" +
	"  check ((screen is not null) = (kind in ('c3po', 'r2d2')))\n" +
	"  index pane_snapshot_position unique window_id position\n"

// A version 2 file gains the harness columns with its panes kept and outside
// the harness, and then holds the same checks and index as a new file.
func TestVersion2DatabaseGainsHarnessColumns(t *testing.T) {
	home := t.TempDir()
	isolateSQLX(t, home)
	db := dbFile(databaseName)
	if err := os.MkdirAll(filepath.Dir(db), 0o700); err != nil {
		t.Fatal(err)
	}
	models := savedSnapshotModel + "\n" + sessionSnapshotModel + "\n" + sessionAgentModel + "\n" +
		windowSnapshotModel + "\n" + paneSnapshotModelV2
	if err := applyModels(db, models); err != nil {
		t.Fatal(err)
	}
	seed := `INSERT INTO saved_snapshot(id, version, captured_at) VALUES (1, 1, 1700000000);
INSERT INTO session_snapshot(id, name, position, active_window_position) VALUES (1, 'work', 0, 0);
INSERT INTO window_snapshot(id, session_id, position, name, layout, active_pane_position) VALUES (1, 1, 0, 'main', 'tiled', 0);
INSERT INTO pane_snapshot(id, window_id, position, cwd, kind, resume_id, codex_profile, screen) VALUES
  (7, 1, 0, '/home/user', 'codex', 't', 'zai', NULL),
  (8, 1, 1, '/home/user', 'r2d2', 'r', NULL, 'o');
PRAGMA user_version = 2;
`
	if err := sqliteExec(db, seed); err != nil {
		t.Fatal(err)
	}

	saved, err := LoadSavedSnapshot(home)
	if err != nil {
		t.Fatal(err)
	}
	want := &SavedSnapshot{Version: 1, CapturedAt: 1_700_000_000, Sessions: []SessionSnapshot{{
		Name: "work",
		Windows: []WindowSnapshot{{Name: "main", Layout: "tiled", Panes: []PaneSnapshot{
			{CWD: "/home/user", Kind: "codex", ResumeID: "t", CodexProfile: "zai"},
			{CWD: "/home/user", Kind: "r2d2", ResumeID: "r", Screen: "o"},
		}}},
	}}}
	if !reflect.DeepEqual(saved, want) {
		t.Fatalf("saved = %+v, want %+v", saved, want)
	}
	if version, err := userVersion(db); err != nil || version != schemaVersion {
		t.Fatalf("user_version = %d, %v; want %d", version, err, schemaVersion)
	}
	var ids []struct {
		ID int `json:"id"`
	}
	if err := sqliteQueryJSON(db, "SELECT id FROM pane_snapshot ORDER BY position", &ids); err != nil || len(ids) != 2 || ids[0].ID != 7 || ids[1].ID != 8 {
		t.Fatalf("pane ids = %+v, %v; want 7 and 8", ids, err)
	}
	rejected := map[string]string{
		"a repeated pane position":   "INSERT INTO pane_snapshot(window_id, position, cwd, kind) VALUES (1, 0, '/', 'shell')",
		"a worktree with no harness": "INSERT INTO pane_snapshot(window_id, position, cwd, kind, worktree) VALUES (1, 2, '/', 'shell', '/w')",
		"an empty lease list":        "INSERT INTO pane_snapshot(window_id, position, cwd, kind, harness_session_id, leases) VALUES (1, 2, '/', 'shell', 'S', '[]')",
	}
	for name, sql := range rejected {
		if err := sqliteExec(db, sql); err == nil {
			t.Errorf("the upgraded schema accepted %s", name)
		}
	}

	saved.Sessions[0].Windows[0].Panes[0].HarnessSessionID = "S"
	saved.Sessions[0].Windows[0].Panes[0].ScratchDir = "/scratch"
	saved.Sessions[0].Windows[0].Panes[0].Leases = []Lease{{Kind: "port", Name: "8080"}}
	if err := writeSavedSnapshot(home, saved); err != nil {
		t.Fatal(err)
	}
	if again, err := LoadSavedSnapshot(home); err != nil || !reflect.DeepEqual(again, saved) {
		t.Fatalf("after the upgrade loaded %+v, %v; want %+v", again, err, saved)
	}
}
