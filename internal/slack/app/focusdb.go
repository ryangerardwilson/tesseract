package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// focusDatabaseName is the desk sqlite database and its nebula keep name,
// s3://backups/tesseract-slack.sqlite.
const focusDatabaseName = "tesseract-slack"

const focusORM = `model meta
  id integer primary key
  key text not null
  value text

model focus_read
  id integer primary key
  preset text not null
  message_id text not null
  index focus_read_message unique preset message_id

model focus_team
  id integer primary key
  preset text not null
  url text not null
  team_id text
`

// productionStateDir holds board.json and the desk lock.
func productionStateDir() string {
	return filepath.Join(stateHome(), "tesseract", "slack")
}

// stateHome is $XDG_STATE_HOME, or ~/.local/state.
func stateHome() string {
	if dir := os.Getenv("XDG_STATE_HOME"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = "/tmp"
	}
	return filepath.Join(home, ".local", "state")
}

func focusExists(dir string) bool {
	_ = dir
	path := dbFile(focusDatabaseName)
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() == 0 {
		return false
	}
	cols, err := tableColumns(path, "meta")
	return err == nil && len(cols) > 0
}

func loadFocus(dir string) (focusState, error) {
	focus, ok, err := readFocusDB(dir)
	if errors.Is(err, errNotFound) {
		return importFocusJSON(dir)
	}
	if err != nil {
		return focusState{}, err
	}
	if !ok {
		return focusState{}, os.ErrNotExist
	}
	if focus.Read == nil {
		focus.Read = []focusRead{}
	}
	return focus, nil
}

// importFocusJSON runs only when nebula keep has no backup of the focus database.
func importFocusJSON(dir string) (focusState, error) {
	for _, path := range focusJSONCandidates(dir) {
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			if os.IsNotExist(readErr) {
				continue
			}
			return focusState{}, readErr
		}
		var parsed focusState
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return focusState{}, err
		}
		if parsed.Read == nil {
			parsed.Read = []focusRead{}
		}
		if err := saveFocus(dir, parsed); err != nil {
			return focusState{}, err
		}
		return parsed, nil
	}
	return focusState{}, os.ErrNotExist
}

func focusJSONCandidates(dir string) []string {
	return []string{filepath.Join(dir, "focus.json")}
}

func saveFocus(dir string, focus focusState) error {
	if err := ensureFocusDB(dir); err != nil {
		return err
	}
	if focus.Read == nil {
		focus.Read = []focusRead{}
	}
	var b strings.Builder
	b.WriteString("BEGIN;\nDELETE FROM focus_read;\nDELETE FROM focus_team;\nDELETE FROM meta WHERE key IN ('since', 'after');\n")
	fmt.Fprintf(&b, "INSERT INTO meta(key, value) VALUES ('since', %s);\n", sqlQuote(focus.Since))
	fmt.Fprintf(&b, "INSERT INTO meta(key, value) VALUES ('after', %s);\n", sqlQuote(focus.After))
	for _, row := range focus.Read {
		fmt.Fprintf(&b, "INSERT INTO focus_read(preset, message_id) VALUES (%s, %s);\n", sqlQuote(row.Preset), sqlQuote(row.MessageID))
	}
	for _, team := range focus.Teams {
		fmt.Fprintf(&b, "INSERT INTO focus_team(preset, url, team_id) VALUES (%s, %s, %s);\n", sqlQuote(team.Preset), sqlQuote(team.URL), sqlQuote(team.TeamID))
	}
	b.WriteString("COMMIT;\n")
	return execSQL(dir, b.String())
}

// readFocusDB restores a missing runtime database through nebula keep and reads it as is.
// It returns errNotFound when there is no backup.
func readFocusDB(dir string) (focusState, bool, error) {
	_ = dir
	if err := restoreFocus(dbFile(focusDatabaseName)); err != nil {
		return focusState{}, false, err
	}
	var meta []struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	if err := queryJSON("", "SELECT key, value FROM meta WHERE key IN ('since', 'after')", &meta); err != nil {
		if strings.Contains(err.Error(), "does not exist") || strings.Contains(err.Error(), "no such table") {
			return focusState{}, false, nil
		}
		return focusState{}, false, err
	}
	var reads []struct {
		Preset    string `json:"preset"`
		MessageID string `json:"message_id"`
	}
	if err := queryJSON("", "SELECT preset, message_id FROM focus_read ORDER BY id", &reads); err != nil {
		return focusState{}, false, err
	}
	var teams []struct {
		Preset string `json:"preset"`
		URL    string `json:"url"`
		TeamID string `json:"team_id"`
	}
	if err := queryJSON("", "SELECT preset, url, team_id FROM focus_team ORDER BY id", &teams); err != nil {
		return focusState{}, false, err
	}
	if len(meta) == 0 && len(reads) == 0 && len(teams) == 0 {
		return focusState{}, false, nil
	}
	focus := focusState{Read: []focusRead{}}
	for _, row := range meta {
		switch row.Key {
		case "since":
			focus.Since = row.Value
		case "after":
			focus.After = row.Value
		}
	}
	for _, row := range reads {
		focus.Read = append(focus.Read, focusRead{Preset: row.Preset, MessageID: row.MessageID})
	}
	for _, team := range teams {
		focus.Teams = append(focus.Teams, focusTeam{Preset: team.Preset, URL: team.URL, TeamID: team.TeamID})
	}
	return focus, true, nil
}

// preparedDB remembers, for this process, the database files whose schema
// is already current. Models only add tables, columns, and indexes, so the
// answer cannot go stale while the process runs. It is package state on
// purpose (statute 2.11): every desk command is one short process, and the
// cache spares each write six sqlite3 runs.
var preparedDB sync.Map

func ensureFocusDB(dir string) error {
	_ = dir
	path := dbFile(focusDatabaseName)
	if _, ok := preparedDB.Load(path); ok {
		return nil
	}
	if err := prepareAppDB(path, focusDatabaseName, focusORM, restoreFocus, dropDuplicateReads); err != nil {
		return err
	}
	preparedDB.Store(path, true)
	return nil
}

// dropDuplicateReads keeps the first row of each (preset, message_id) before
// the unique index exists. It is the backfill for that index: the code
// already refused duplicates, so it normally deletes nothing. Rollback is
// DROP INDEX focus_read_message.
func dropDuplicateReads(path string) error {
	var rows []struct {
		Table int `json:"t"`
		Index int `json:"i"`
	}
	query := "SELECT (SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'focus_read') AS t, " +
		"(SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'focus_read_message') AS i"
	if err := sqliteQueryJSON(path, query, &rows); err != nil {
		return err
	}
	if len(rows) == 0 || rows[0].Table == 0 || rows[0].Index > 0 {
		return nil
	}
	return sqliteExec(path, "DELETE FROM focus_read WHERE id NOT IN (SELECT MIN(id) FROM focus_read GROUP BY preset, message_id)")
}

// addRead records one read. The unique index makes a repeat a no-op.
func addRead(dir, preset, messageID string) error {
	if err := ensureFocusDB(dir); err != nil {
		return err
	}
	return execSQL(dir, "INSERT OR IGNORE INTO focus_read(preset, message_id) VALUES ("+sqlQuote(preset)+", "+sqlQuote(messageID)+");\n")
}

func queryJSON(dbPath, sql string, dest any) error {
	_ = dbPath
	return sqliteQueryJSON(dbFile(focusDatabaseName), sql, dest)
}

// execSQL commits sql to the desk database and returns. The backup is not
// part of the write: wakeBackup tells nebula keep the file changed, and
// keep uploads a snapshot after this command has returned.
func execSQL(dbPath, sql string) error {
	_ = dbPath
	path := dbFile(focusDatabaseName)
	if err := sqliteExec(path, sql); err != nil {
		return err
	}
	wakeBackup(path)
	return nil
}
