// Package desktop keeps the operator's desktop record: the look Omarchy
// applies, the Hyprland overrides tesseract renders, and the shell plugins.
// The record lives in its own sqlite database, tesseract-desktop, kept by
// internal/appdb beside the session database. The record is the source of
// truth. A value Omarchy's menu changes is drift that apply puts back.
package desktop

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/ryangerardwilson/tesseract/internal/appdb"
)

const databaseName = "tesseract-desktop"

// desktop_setting holds one row per named value: theme, theme_source, font,
// background, and keyd_config. theme_source is the git URL omarchy theme
// install takes.
const settingModel = "model desktop_setting\n" +
	"  name text primary key\n" +
	"  value text not null\n"

// hypr_override holds the binds and layer rules apply renders into
// ~/.config/hypr/tesseract.lua. key is the chord or the layer namespace.
const overrideModel = "model hypr_override\n" +
	"  id integer primary key\n" +
	"  kind text not null\n" +
	"  key text not null\n" +
	"  value text not null\n" +
	"  check (kind in ('bind', 'layer'))\n" +
	"  index hypr_override_key unique kind key\n"

// shell_plugin holds each Omarchy shell plugin and where it comes from: a
// git URL or a local path.
const pluginModel = "model shell_plugin\n" +
	"  id text primary key\n" +
	"  source text not null\n"

func models() string {
	return settingModel + "\n" + overrideModel + "\n" + pluginModel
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
	Settings  map[string]string
	Overrides []Override
	Plugins   []Plugin
}

// Override is one hypr_override row.
type Override struct {
	Kind  string `json:"kind"`
	Key   string `json:"key"`
	Value string `json:"value"`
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
// and an s3 error other than not found fails without creating a file.
func Open() (*Store, error) {
	path := appdb.File(databaseName)
	if err := appdb.Prepare(path, databaseName, models()); err != nil {
		return nil, fmt.Errorf("open %s: %w", databaseName, err)
	}
	return &Store{path: path}, nil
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
	if err := appdb.QueryJSON(s.path, "SELECT kind, key, value FROM hypr_override ORDER BY kind, id", &record.Overrides); err != nil {
		return record, err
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
	query := "SELECT (SELECT COUNT(*) FROM desktop_setting) + (SELECT COUNT(*) FROM hypr_override) + (SELECT COUNT(*) FROM shell_plugin) AS n"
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
		value := record.Settings[name]
		if name == settingKeydConfig {
			value = fmt.Sprintf("%d bytes", len(value))
		}
		lines = append(lines, "setting\t"+name+"\t"+value)
	}
	for _, row := range record.Overrides {
		lines = append(lines, row.Kind+"\t"+row.Key+"\t"+row.Value)
	}
	for _, row := range record.Plugins {
		lines = append(lines, "plugin\t"+row.ID+"\t"+row.Source)
	}
	return lines
}
