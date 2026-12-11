// Package desktop keeps the operator's desktop record: the look Omarchy
// applies and the shell plugins. Hyprland binds and layer rules are not in
// it: ~/.config/hypr/tesseract.lua is a whole file tesseract owns, so its
// source is hypr/tesseract.lua in git, and install.sh installs it.
// The record lives in its own sqlite database, tesseract-desktop, kept by
// internal/appdb beside the session database. The record is the source of
// truth. A value Omarchy's menu changes is drift that apply puts back.
package desktop

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/ryangerardwilson/tesseract/internal/appdb"
)

const databaseName = "tesseract-desktop"

// desktop_setting holds one row per named value: theme, theme_source, font,
// and background. theme_source is the git URL omarchy theme install takes.
const settingModel = "model desktop_setting\n" +
	"  name text primary key\n" +
	"  value text not null\n"

// shell_plugin holds each Omarchy shell plugin and where it comes from: a
// git URL or a local path.
const pluginModel = "model shell_plugin\n" +
	"  id text primary key\n" +
	"  source text not null\n"

func models() string {
	return settingModel + "\n" + pluginModel
}

// movedToGit drops what the record held before those files moved into git:
// the hypr_override table, now hypr/tesseract.lua, and the keyd_config
// setting, now keyd/keyd.config. The same bytes are never kept in both.
var movedToGit = []string{
	"DROP TABLE IF EXISTS hypr_override",
	"DELETE FROM desktop_setting WHERE name = 'keyd_config'",
}

// Setting names.
const (
	settingTheme       = "theme"
	settingThemeSource = "theme_source"
	settingFont        = "font"
	settingBackground  = "background"
)

// Record is the whole desktop record.
type Record struct {
	Settings map[string]string
	Plugins  []Plugin
}

// Plugin is one shell_plugin row.
type Plugin struct {
	ID     string `json:"id"`
	Source string `json:"source"`
}

// Store is the opened tesseract-desktop database.
type Store struct {
	path string
}

// Open prepares the database. A missing local file is fetched from s3 first,
// and an s3 error other than not found fails without creating a file. A
// record that still holds the moved rows loses them, and the file is
// published again so the backup loses them too.
func Open() (*Store, error) {
	path := appdb.File(databaseName)
	if err := appdb.Prepare(path, databaseName, models()); err != nil {
		return nil, fmt.Errorf("open %s: %w", databaseName, err)
	}
	store := &Store{path: path}
	moved, err := store.holdsMoved()
	if err != nil {
		return nil, err
	}
	if moved {
		if err := store.write(movedToGit, os.Stderr); err != nil {
			return nil, err
		}
	}
	return store, nil
}

// holdsMoved reports whether the hypr_override table or a keyd_config row is
// still in the record.
func (s *Store) holdsMoved() (bool, error) {
	var rows []struct {
		N int `json:"n"`
	}
	query := "SELECT (SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'hypr_override') + " +
		"(SELECT COUNT(*) FROM desktop_setting WHERE name = 'keyd_config') AS n"
	if err := appdb.QueryJSON(s.path, query, &rows); err != nil {
		return false, err
	}
	return len(rows) > 0 && rows[0].N > 0, nil
}

// Load reads the whole record.
func (s *Store) Load() (Record, error) {
	record := Record{Settings: map[string]string{}}
	var settings []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	if err := appdb.QueryJSON(s.path, "SELECT name, value FROM desktop_setting ORDER BY name", &settings); err != nil {
		return record, err
	}
	for _, row := range settings {
		record.Settings[row.Name] = row.Value
	}
	if err := appdb.QueryJSON(s.path, "SELECT id, source FROM shell_plugin ORDER BY id", &record.Plugins); err != nil {
		return record, err
	}
	return record, nil
}

// write runs the statements in one transaction and then publishes the file.
// A failed put is reported on errOut and keeps the local write.
func (s *Store) write(statements []string, errOut io.Writer) error {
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
	query := "SELECT (SELECT COUNT(*) FROM desktop_setting) + (SELECT COUNT(*) FROM shell_plugin) AS n"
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

func setSettingSQL(name, value string) string {
	return "INSERT INTO desktop_setting (name, value) VALUES (" + appdb.Quote(name) + ", " + appdb.Quote(value) +
		") ON CONFLICT(name) DO UPDATE SET value = excluded.value"
}

func deleteSettingSQL(name string) string {
	return "DELETE FROM desktop_setting WHERE name = " + appdb.Quote(name)
}

// listLines is the record as list desktop prints it, one tab-separated row
// per line.
func listLines(record Record) []string {
	var lines []string
	names := make([]string, 0, len(record.Settings))
	for name := range record.Settings {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		lines = append(lines, "setting\t"+name+"\t"+record.Settings[name])
	}
	for _, row := range record.Plugins {
		lines = append(lines, "plugin\t"+row.ID+"\t"+row.Source)
	}
	return lines
}
