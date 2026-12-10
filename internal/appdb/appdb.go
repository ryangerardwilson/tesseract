// Package appdb keeps an application's sqlite file under the runtime
// directory and backs it up to s3://backups/<name>.sqlite. The application
// owns the file. Nebula sql is the Postgres interface and is not called.
// Nebula s3, or a standalone s3 on PATH, carries the backup. SQLX_ROOT keeps
// the file under that root and skips s3.
package appdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Model is one table parsed from the model text Prepare applies.
type Model struct {
	name    string
	cols    []modelColumn
	indexes []string
	checks  []string
}

type modelColumn struct {
	name       string
	typ        string
	pk         bool
	notNull    bool
	def        string
	references string
	onDelete   string
}

// File is the sqlite path for the database name: under SQLX_ROOT/data,
// SQLX_RUNTIME, or $XDG_RUNTIME_DIR/<name>.
func File(name string) string {
	if root := os.Getenv("SQLX_ROOT"); root != "" {
		return filepath.Join(root, "data", name+".sqlite")
	}
	if v := os.Getenv("SQLX_RUNTIME"); v != "" {
		return filepath.Join(v, name+".sqlite")
	}
	base := os.Getenv("XDG_RUNTIME_DIR")
	if base == "" {
		base = filepath.Join("/dev/shm", fmt.Sprintf("%s-%d", name, os.Getuid()))
	} else {
		base = filepath.Join(base, name)
	}
	return filepath.Join(base, name+".sqlite")
}

// Prepare makes the file ready to use. A missing file is fetched from s3
// first. When s3 has no object a fresh file is created, and any other get
// error is returned before a file exists. The models are then applied.
func Prepare(path, name, models string) error {
	if root := os.Getenv("SQLX_ROOT"); root != "" {
		if err := os.MkdirAll(root, 0o700); err != nil {
			return err
		}
		if err := os.Chmod(root, 0o700); err != nil {
			return err
		}
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := RestoreObject(path, name); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			return err
		}
	}
	if err := ApplyModels(path, models); err != nil {
		return err
	}
	if err := writeSchemaFile(name, models); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

func writeSchemaFile(name, models string) error {
	root := os.Getenv("SQLX_ROOT")
	if root == "" {
		return nil
	}
	dir := filepath.Join(root, "orm")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, name), []byte(models), 0o600)
}

// ErrNotFound is RestoreObject's answer when s3 has no such object.
var ErrNotFound = errors.New("not found")

// RestoreObject fetches s3://backups/<name>.sqlite to path. It does nothing
// under SQLX_ROOT.
func RestoreObject(path, name string) error {
	if os.Getenv("SQLX_ROOT") != "" {
		return nil
	}
	bin, args, err := s3Args("get", "s3://backups/"+name+".sqlite", path)
	if err != nil {
		return err
	}
	msg, err := runS3(bin, args)
	if err == nil {
		return nil
	}
	if strings.Contains(msg, "not found") {
		return ErrNotFound
	}
	if strings.TrimSpace(msg) == "" {
		msg = err.Error()
	}
	return fmt.Errorf("s3 get s3://backups/%s.sqlite: %s", name, strings.TrimSpace(msg))
}

// PublishObject copies the file to s3://backups/<name>.sqlite. It does
// nothing under SQLX_ROOT. The error names a failed put. The local file is
// kept either way.
func PublishObject(path, name string) error {
	if os.Getenv("SQLX_ROOT") != "" || path == "" {
		return nil
	}
	if bin, args, err := s3Args("make", "bucket", "backups"); err == nil {
		_, _ = runS3(bin, args)
	}
	object := "s3://backups/" + name + ".sqlite"
	bin, args, err := s3Args("put", path, object)
	if err != nil {
		return fmt.Errorf("s3 put %s: %w", object, err)
	}
	if msg, err := runS3(bin, args); err != nil {
		if strings.TrimSpace(msg) == "" {
			msg = err.Error()
		}
		return fmt.Errorf("s3 put %s: %s", object, strings.TrimSpace(msg))
	}
	return nil
}

// PublishExisting copies each named database whose file exists to s3 and
// returns the names it copied. It stops at the first failed put and does
// nothing under SQLX_ROOT.
func PublishExisting(names ...string) ([]string, error) {
	if os.Getenv("SQLX_ROOT") != "" {
		return nil, nil
	}
	var copied []string
	for _, name := range names {
		path := File(name)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			continue
		}
		if err := PublishObject(path, name); err != nil {
			return copied, err
		}
		copied = append(copied, name)
	}
	return copied, nil
}

func runS3(bin string, args []string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func s3Args(action string, rest ...string) (string, []string, error) {
	if bin, err := exec.LookPath("s3"); err == nil {
		return bin, append([]string{action}, rest...), nil
	}
	bin, err := exec.LookPath("nebula")
	if err != nil {
		return "", nil, err
	}
	return bin, append([]string{"s3", action}, rest...), nil
}

func AdoptSQLite(dir, legacy, destPath string) error {
	oldPath := filepath.Join(dir, legacy+".sqlite")
	if _, err := os.Stat(oldPath); err != nil {
		return nil
	}
	if _, err := os.Stat(destPath); err == nil {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.Rename(oldPath, destPath)
}

func QueryJSON(path, sql string, dest any) error {
	raw, err := run(path, sql, true)
	if err != nil {
		return err
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if err := json.Unmarshal([]byte(raw), dest); err != nil {
		return fmt.Errorf("sqlite json: %w", err)
	}
	return nil
}

func Exec(path, sql string) error {
	_, err := run(path, sql, false)
	return err
}

func run(path, sql string, asJSON bool) (string, error) {
	bin := os.Getenv("SQLX_SQLITE")
	if bin == "" {
		bin = "/usr/bin/sqlite3"
	}
	// -bail stops at the first error, so a failed statement rolls back its
	// whole transaction instead of letting COMMIT keep the rest. SQLite
	// enforces foreign keys only on a connection that asks, and this sqlite3
	// skips stdin when -bail meets a SQL -cmd, so the pragma leads the script.
	args := []string{"-batch", "-bail", "-cmd", ".timeout 5000"}
	if asJSON {
		args = append(args, "-json")
	}
	args = append(args, path)
	cmd := exec.Command(bin, args...)
	cmd.Stdin = strings.NewReader("PRAGMA foreign_keys = ON;\n" + sql)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			msg = err.Error()
		}
		return stdout.String(), fmt.Errorf("%s", msg)
	}
	return stdout.String(), nil
}

func ApplyModels(path, text string) error {
	for _, model := range ParseModels(text) {
		if err := applyModel(path, model); err != nil {
			return err
		}
	}
	return nil
}

func applyModel(path string, model Model) error {
	exists, err := tableExists(path, model.name)
	if err != nil {
		return err
	}
	if !exists {
		if err := Exec(path, CreateSQL(model)); err != nil {
			return err
		}
	} else if err := addMissing(path, model); err != nil {
		return err
	}
	for _, index := range model.indexes {
		if index == "" {
			continue
		}
		if err := Exec(path, index); err != nil {
			return err
		}
	}
	return nil
}

func tableExists(path, name string) (bool, error) {
	var rows []struct {
		Name string `json:"name"`
	}
	err := QueryJSON(path, "SELECT name FROM sqlite_master WHERE type = 'table' AND name = "+Quote(name), &rows)
	if err != nil {
		return false, err
	}
	return len(rows) > 0, nil
}

func addMissing(path string, model Model) error {
	have, err := tableColumns(path, model.name)
	if err != nil {
		return err
	}
	for _, column := range model.cols {
		if have[column.name] || column.pk {
			continue
		}
		if err := Exec(path, "ALTER TABLE "+QuoteIdent(model.name)+" ADD COLUMN "+columnSQL(column)); err != nil {
			return err
		}
	}
	return nil
}

func tableColumns(path, table string) (map[string]bool, error) {
	var rows []struct {
		Name string `json:"name"`
	}
	if err := QueryJSON(path, "PRAGMA table_info("+QuoteIdent(table)+")", &rows); err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, row := range rows {
		out[row.Name] = true
	}
	return out, nil
}

func ParseModels(text string) []Model {
	var models []Model
	cur := -1
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "model":
			if len(fields) < 2 {
				continue
			}
			models = append(models, Model{name: fields[1]})
			cur = len(models) - 1
		case "index":
			if cur < 0 {
				continue
			}
			models[cur].indexes = append(models[cur].indexes, indexSQL(models[cur].name, fields))
		case "check":
			if cur < 0 {
				continue
			}
			models[cur].checks = append(models[cur].checks, strings.Join(fields[1:], " "))
		default:
			if cur < 0 || len(fields) < 2 {
				continue
			}
			models[cur].cols = append(models[cur].cols, parseColumn(fields))
		}
	}
	return models
}

func parseColumn(fields []string) modelColumn {
	column := modelColumn{name: fields[0], typ: fields[1]}
	for i := 2; i < len(fields); {
		switch fields[i] {
		case "primary":
			if i+1 < len(fields) && fields[i+1] == "key" {
				column.pk = true
				i += 2
				continue
			}
		case "not":
			if i+1 < len(fields) && fields[i+1] == "null" {
				column.notNull = true
				i += 2
				continue
			}
		case "default":
			column.def = strings.Join(fields[i+1:], " ")
			return column
		case "references":
			if i+1 < len(fields) {
				column.references = fields[i+1]
				i += 2
				continue
			}
		case "on":
			if i+2 < len(fields) && fields[i+1] == "delete" {
				column.onDelete = fields[i+2]
				i += 3
				continue
			}
		}
		i++
	}
	return column
}

func indexSQL(table string, fields []string) string {
	if len(fields) < 3 {
		return ""
	}
	name := fields[1]
	rest := fields[2:]
	unique := ""
	if rest[0] == "unique" {
		unique = "UNIQUE "
		rest = rest[1:]
	}
	if len(rest) == 0 {
		return ""
	}
	cols := make([]string, len(rest))
	for i, column := range rest {
		cols[i] = QuoteIdent(column)
	}
	return "CREATE " + unique + "INDEX IF NOT EXISTS " + QuoteIdent(name) + " ON " + QuoteIdent(table) + "(" + strings.Join(cols, ", ") + ")"
}

func CreateSQL(model Model) string {
	lines := make([]string, 0, len(model.cols)+len(model.checks))
	for _, column := range model.cols {
		lines = append(lines, "  "+columnSQL(column))
	}
	for _, check := range model.checks {
		lines = append(lines, "  CHECK "+check)
	}
	return "CREATE TABLE IF NOT EXISTS " + QuoteIdent(model.name) + " (\n" + strings.Join(lines, ",\n") + "\n)"
}

func columnSQL(column modelColumn) string {
	line := QuoteIdent(column.name) + " " + strings.ToUpper(column.typ)
	if column.pk {
		line += " PRIMARY KEY"
	}
	if column.notNull {
		line += " NOT NULL"
	}
	if column.def != "" {
		line += " DEFAULT " + column.def
	}
	if table, key, ok := strings.Cut(strings.TrimSuffix(column.references, ")"), "("); ok {
		line += " REFERENCES " + QuoteIdent(table) + "(" + QuoteIdent(key) + ")"
	}
	if column.onDelete != "" {
		line += " ON DELETE " + strings.ToUpper(column.onDelete)
	}
	return line
}

func QuoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func Quote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func UserVersion(path string) (int, error) {
	var rows []struct {
		Version int `json:"user_version"`
	}
	if err := QueryJSON(path, "PRAGMA user_version", &rows); err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return rows[0].Version, nil
}
