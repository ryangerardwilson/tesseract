// Package tool keeps the agent tool record: the theme and key settings of
// Grok, Claude, and Codex that tesseract owns in each tool's own files. The
// record lives in its own sqlite database, tesseract-tools, kept by
// internal/appdb. It is not the desktop record and runs no Omarchy command.
// Apply writes only the owned keys and leaves every other byte of a file as
// it was; no other key of those files is read into the record.
package tool

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Usage lists the tool command shapes.
const Usage = "tesseract tool list | tesseract tool snapshot [grok|claude|codex] | tesseract tool apply [grok|claude|codex] | " +
	"tesseract tool vim list | tesseract tool vim snapshot | tesseract tool vim apply | " +
	"tesseract tool set grok theme <name> | tesseract tool set grok vim on|off | tesseract tool set grok prompt-bg <value> | " +
	"tesseract tool set claude theme <name> | tesseract tool set claude tui <name> | tesseract tool set codex theme <name> | " +
	"tesseract tool bind claude <context> <chord> <action> | tesseract tool bind codex <scope> <action> <chord>[,<chord>...] | " +
	"tesseract tool unbind claude <context> <chord> | tesseract tool unbind codex <scope> <action>"

// Run runs one tool command, argv after the word tool, and returns its exit
// code.
func Run(argv []string, out io.Writer, errOut io.Writer) int {
	if err := dispatch(argv, out, errOut); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

func dispatch(argv []string, out io.Writer, errOut io.Writer) error {
	if len(argv) == 0 {
		return usageError()
	}
	switch verb, args := argv[0], argv[1:]; {
	case verb == "list" && len(args) == 0:
		return list(out)
	case verb == "vim" && len(args) == 1 && (args[0] == "list" || args[0] == "snapshot" || args[0] == "apply"):
		return vimCommand(args[0], out, errOut)
	case verb == "snapshot" && len(args) <= 1:
		names, err := named(args)
		if err != nil {
			return err
		}
		return snapshot(names, out, errOut)
	case verb == "apply" && len(args) <= 1:
		names, err := named(args)
		if err != nil {
			return err
		}
		return apply(names, len(args) == 1, out, errOut)
	case verb == "set" && len(args) == 3:
		return set(args[0], args[1], args[2], out, errOut)
	case verb == "bind" && len(args) == 4:
		return bind(args, out, errOut)
	case verb == "unbind" && len(args) == 3:
		return unbind(args, out, errOut)
	}
	return usageError()
}

func usageError() error {
	return fmt.Errorf("valid tool shape: %s", Usage)
}

// named is the tools a snapshot or apply covers: the one named, or all three.
func named(args []string) ([]string, error) {
	if len(args) == 0 {
		return toolNames, nil
	}
	if _, ok := agents[args[0]]; !ok {
		return nil, fmt.Errorf("unknown tool %q; valid tools: %s", args[0], strings.Join(toolNames, ", "))
	}
	return args, nil
}

func list(out io.Writer) error {
	store, err := Open()
	if err != nil {
		return err
	}
	record, err := store.Load()
	if err != nil {
		return err
	}
	for _, line := range listLines(record) {
		fmt.Fprintln(out, line)
	}
	return nil
}

// listLines is the record as list prints it: per tool, settings by name,
// then bindings in file order.
func listLines(record Record) []string {
	var lines []string
	for _, name := range toolNames {
		st := record.state(name)
		for _, key := range sortedNames(st.settings) {
			lines = append(lines, strings.Join([]string{name, "setting", key, printable(st.settings[key])}, "\t"))
		}
		for _, row := range st.bindings {
			lines = append(lines, strings.Join([]string{name, "bind", printable(row.Scope), printable(row.Key), bindingText(row)}, "\t"))
		}
	}
	return lines
}

// bindingText is a claude action, null, or a codex comma-separated chord
// list.
func bindingText(row Binding) string {
	if row.Tool == "codex" {
		var chords []string
		_ = json.Unmarshal([]byte(row.Value), &chords)
		return printable(strings.Join(chords, ","))
	}
	var action *string
	if err := json.Unmarshal([]byte(row.Value), &action); err != nil || action == nil {
		return "null"
	}
	return printable(*action)
}

// printable quotes a value that holds a tab, a newline, or another control
// character, so each row stays one line.
func printable(s string) string {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return strconv.Quote(s)
		}
	}
	return s
}

func sortedNames(settings map[string]string) []string {
	names := make([]string, 0, len(settings))
	for name := range settings {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// snapshot reads the owned keys of each named tool and replaces its rows.
// Every file is read before the record changes.
func snapshot(names []string, out io.Writer, errOut io.Writer) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	var statements []string
	var summary []string
	for _, name := range names {
		st, err := agents[name].snapshot(home)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		statements = append(statements, replaceSQL(name, st)...)
		summary = append(summary, fmt.Sprintf("%s: %d settings, %d bindings", name, len(st.settings), len(st.bindings)))
	}
	store, err := Open()
	if err != nil {
		return err
	}
	if err := store.write(statements, errOut); err != nil {
		return err
	}
	for _, line := range summary {
		fmt.Fprintln(out, line)
	}
	return nil
}

// apply writes each named tool's rows into its files. Every file is planned
// before any is written. A tool with no rows is skipped, or is an error when
// it was named.
func apply(names []string, explicit bool, out io.Writer, errOut io.Writer) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	store, err := Open()
	if err != nil {
		return err
	}
	record, err := store.Load()
	if err != nil {
		return err
	}
	var writes []fileWrite
	var applied []string
	for _, name := range names {
		st := record.state(name)
		if st.empty() {
			if explicit {
				return fmt.Errorf("%s has no record; run tesseract tool snapshot %s first", name, name)
			}
			fmt.Fprintf(errOut, "%s: no record; skipped\n", name)
			continue
		}
		planned, err := agents[name].plan(home, st)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		writes = append(writes, planned...)
		applied = append(applied, name)
	}
	return commit(applied, writes, out)
}

// change runs one set, bind, or unbind. A tool with no rows yet is read from
// its files first, so the first change keeps what the files hold. The files
// are planned before the record is written, and written after.
func change(name string, edit func(st *state) ([]string, error), out io.Writer, errOut io.Writer) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	store, err := Open()
	if err != nil {
		return err
	}
	record, err := store.Load()
	if err != nil {
		return err
	}
	st := record.state(name)
	var statements []string
	if st.empty() {
		if st, err = agents[name].snapshot(home); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		statements = replaceSQL(name, st)
	}
	more, err := edit(&st)
	if err != nil {
		return err
	}
	writes, err := agents[name].plan(home, st)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if err := store.write(append(statements, more...), errOut); err != nil {
		return err
	}
	return commit([]string{name}, writes, out)
}

func set(name, word, value string, out io.Writer, errOut io.Writer) error {
	a, ok := agents[name]
	if !ok {
		return usageError()
	}
	setting, ok := a.settings[word]
	if !ok {
		return usageError()
	}
	value, err := setting.value(value)
	if err != nil {
		return fmt.Errorf("%s %s: %w", name, word, err)
	}
	return change(name, func(st *state) ([]string, error) {
		st.settings[setting.name] = value
		return []string{setSettingSQL(name, setting.name, value)}, nil
	}, out, errOut)
}

func bind(args []string, out io.Writer, errOut io.Writer) error {
	row, err := bindingRow(args)
	if err != nil {
		return err
	}
	return change(row.Tool, func(st *state) ([]string, error) {
		for i := range st.bindings {
			if st.bindings[i].Scope == row.Scope && st.bindings[i].Key == row.Key {
				st.bindings[i].Value = row.Value
				return []string{setBindingSQL(row)}, nil
			}
		}
		st.bindings = append(st.bindings, row)
		return []string{setBindingSQL(row)}, nil
	}, out, errOut)
}

// bindingRow is the row a bind writes. A claude action of null unbinds the
// chord's default; a codex chord list is comma-separated.
func bindingRow(args []string) (Binding, error) {
	switch args[0] {
	case "claude":
		if args[1] == "" || args[2] == "" || args[3] == "" {
			return Binding{}, fmt.Errorf("claude bind takes a context, a chord, and an action")
		}
		value := jsonString(args[3])
		if args[3] == "null" {
			value = "null"
		}
		return Binding{Tool: "claude", Scope: args[1], Key: args[2], Value: value}, nil
	case "codex":
		if err := codexScope(args[1]); err != nil {
			return Binding{}, err
		}
		if args[2] == "" {
			return Binding{}, fmt.Errorf("codex bind takes an action")
		}
		chords := strings.Split(args[3], ",")
		for i, chord := range chords {
			if chords[i] = strings.TrimSpace(chord); chords[i] == "" {
				return Binding{}, fmt.Errorf("codex bind: empty chord in %q", args[3])
			}
		}
		return Binding{Tool: "codex", Scope: args[1], Key: args[2], Value: chordsJSON(chords)}, nil
	}
	return Binding{}, usageError()
}

func codexScope(scope string) error {
	for _, known := range codexScopes {
		if scope == known {
			return nil
		}
	}
	return fmt.Errorf("unknown codex scope %q; valid scopes: %s", scope, strings.Join(codexScopes, ", "))
}

func unbind(args []string, out io.Writer, errOut io.Writer) error {
	name, scope, key := args[0], args[1], args[2]
	switch name {
	case "claude":
	case "codex":
		if err := codexScope(scope); err != nil {
			return err
		}
	default:
		return usageError()
	}
	return change(name, func(st *state) ([]string, error) {
		for i, row := range st.bindings {
			if row.Scope == scope && row.Key == key {
				st.bindings = append(st.bindings[:i:i], st.bindings[i+1:]...)
				return []string{deleteBindingSQL(name, scope, key)}, nil
			}
		}
		return nil, fmt.Errorf("%s has no binding %s %s", name, scope, key)
	}, out, errOut)
}

// commit writes the planned files and names each one.
func commit(names []string, writes []fileWrite, out io.Writer) error {
	wrote := map[string]bool{}
	for _, w := range writes {
		if err := writeFile(w.path, w.data); err != nil {
			return fmt.Errorf("%s: %w", w.tool, err)
		}
		wrote[w.tool] = true
		fmt.Fprintf(out, "%s: wrote %s\n", w.tool, w.path)
	}
	for _, name := range names {
		if !wrote[name] {
			fmt.Fprintf(out, "%s: up to date\n", name)
		}
	}
	return nil
}

// writeFile replaces a file through a temporary file beside it, keeping its
// mode. A symlink is followed, so its target is the file written.
func writeFile(path string, data []byte) error {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tesseract-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
