package tool

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/ryangerardwilson/tesseract/internal/appdb"
)

const databaseName = "tesseract-tools"

// tool_setting holds one row per tool and name: theme, vim_mode,
// terminal_theme, and prompt_bg for grok, theme and tui for claude, and
// theme for codex.
const settingModel = "model tool_setting\n" +
	"  id integer primary key\n" +
	"  tool text not null\n" +
	"  name text not null\n" +
	"  value text not null\n" +
	"  check (tool in ('grok', 'claude', 'codex'))\n" +
	"  index tool_setting_name unique tool name\n"

// tool_binding holds one row per codex scope and action, with the chords as
// a JSON array. The id keeps file order. The check still admits claude so an
// older file opens; Open deletes those rows, since claude/keybindings.json in
// git is the source.
const bindingModel = "model tool_binding\n" +
	"  id integer primary key\n" +
	"  tool text not null\n" +
	"  scope text not null\n" +
	"  key text not null\n" +
	"  value text not null\n" +
	"  check (tool in ('claude', 'codex'))\n" +
	"  index tool_binding_key unique tool scope key\n"

// tool_file holds one Vim file. The path is relative to the home directory.
const fileModel = "model tool_file\n" +
	"  tool text not null\n" +
	"  path text not null\n" +
	"  body text not null\n" +
	"  check (tool in ('vim'))\n" +
	"  index tool_file_path unique tool path\n"

// Record is the whole tool record.
type Record struct {
	Settings []Setting
	Bindings []Binding
}

// Setting is one tool_setting row.
type Setting struct {
	Tool  string `json:"tool"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Binding is one tool_binding row. Value is JSON.
type Binding struct {
	Tool  string `json:"tool"`
	Scope string `json:"scope"`
	Key   string `json:"key"`
	Value string `json:"value"`
}

// state is one tool's rows.
type state struct {
	settings map[string]string
	bindings []Binding
}

func (r Record) state(tool string) state {
	st := state{settings: map[string]string{}}
	for _, row := range r.Settings {
		if row.Tool == tool {
			st.settings[row.Name] = row.Value
		}
	}
	for _, row := range r.Bindings {
		if row.Tool == tool {
			st.bindings = append(st.bindings, row)
		}
	}
	return st
}

func (st state) empty() bool {
	return len(st.settings) == 0 && len(st.bindings) == 0
}

// Store is the opened tesseract-tools database.
type Store struct {
	path string
}

// Open prepares the database. A missing local file is fetched from s3 first.
// Claude binding rows left from before keybindings.json moved into git are
// deleted, and the file is published again so the backup loses them too.
func Open() (*Store, error) {
	path := appdb.File(databaseName)
	if err := appdb.Prepare(path, databaseName, settingModel+"\n"+bindingModel+"\n"+fileModel); err != nil {
		return nil, fmt.Errorf("open %s: %w", databaseName, err)
	}
	store := &Store{path: path}
	var rows []struct {
		N int `json:"n"`
	}
	if err := appdb.QueryJSON(path, "SELECT COUNT(*) AS n FROM tool_binding WHERE tool = 'claude'", &rows); err != nil {
		return nil, err
	}
	if len(rows) > 0 && rows[0].N > 0 {
		if err := store.write([]string{"DELETE FROM tool_binding WHERE tool = 'claude'"}, os.Stderr); err != nil {
			return nil, err
		}
	}
	return store, nil
}

// Load reads the whole record, settings by tool and name, bindings in id
// order.
func (s *Store) Load() (Record, error) {
	var record Record
	if err := appdb.QueryJSON(s.path, "SELECT tool, name, value FROM tool_setting ORDER BY tool, name", &record.Settings); err != nil {
		return record, err
	}
	err := appdb.QueryJSON(s.path, "SELECT tool, scope, key, value FROM tool_binding ORDER BY id", &record.Bindings)
	return record, err
}

// write runs the statements in one transaction and then publishes the file.
// A failed put is reported on errOut and keeps the local write.
func (s *Store) write(statements []string, errOut io.Writer) error {
	if len(statements) == 0 {
		return nil
	}
	sql := "BEGIN IMMEDIATE;\n" + strings.Join(statements, ";\n") + ";\nCOMMIT;\n"
	if err := appdb.Exec(s.path, sql); err != nil {
		return err
	}
	s.publish(errOut)
	return nil
}

// publish copies the file to s3 when the record holds at least one row.
func (s *Store) publish(errOut io.Writer) {
	var rows []struct {
		N int `json:"n"`
	}
	query := "SELECT (SELECT COUNT(*) FROM tool_setting) + (SELECT COUNT(*) FROM tool_binding) + (SELECT COUNT(*) FROM tool_file) AS n"
	if err := appdb.QueryJSON(s.path, query, &rows); err != nil {
		fmt.Fprintln(errOut, err)
		return
	}
	if len(rows) == 0 || rows[0].N == 0 {
		return
	}
	if err := appdb.PublishObject(s.path, databaseName); err != nil {
		fmt.Fprintln(errOut, err)
	}
}

// replaceSQL replaces every row of tool with st.
func replaceSQL(tool string, st state) []string {
	statements := []string{
		"DELETE FROM tool_setting WHERE tool = " + appdb.Quote(tool),
		"DELETE FROM tool_binding WHERE tool = " + appdb.Quote(tool),
	}
	for _, name := range sortedNames(st.settings) {
		statements = append(statements, setSettingSQL(tool, name, st.settings[name]))
	}
	for _, row := range st.bindings {
		statements = append(statements, setBindingSQL(row))
	}
	return statements
}

func setSettingSQL(tool, name, value string) string {
	return "INSERT INTO tool_setting (tool, name, value) VALUES (" + appdb.Quote(tool) + ", " + appdb.Quote(name) + ", " +
		appdb.Quote(value) + ") ON CONFLICT(tool, name) DO UPDATE SET value = excluded.value"
}

// setBindingSQL keeps an existing row's id, so a rebound key keeps its place.
func setBindingSQL(row Binding) string {
	return "INSERT INTO tool_binding (tool, scope, key, value) VALUES (" + appdb.Quote(row.Tool) + ", " + appdb.Quote(row.Scope) + ", " +
		appdb.Quote(row.Key) + ", " + appdb.Quote(row.Value) + ") ON CONFLICT(tool, scope, key) DO UPDATE SET value = excluded.value"
}

func deleteBindingSQL(tool, scope, key string) string {
	return "DELETE FROM tool_binding WHERE tool = " + appdb.Quote(tool) + " AND scope = " + appdb.Quote(scope) + " AND key = " + appdb.Quote(key)
}
