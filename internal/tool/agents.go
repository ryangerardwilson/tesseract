package tool

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// agent is one tool: how its owned keys are read into rows and written back.
type agent struct {
	snapshot func(home string) (state, error)
	plan     func(home string, st state) ([]fileWrite, error)
	settings map[string]settingWord
}

// settingWord maps a set word to its row name and checks the value.
type settingWord struct {
	name  string
	value func(string) (string, error)
}

// fileWrite is a planned write of one tool file.
type fileWrite struct {
	tool string
	path string
	data []byte
}

// tomlOwned is one owned TOML key and the row that holds it.
type tomlOwned struct {
	row   string
	table string
	key   string
	bool  bool
}

var toolNames = []string{"grok", "claude", "codex"}

var agents = map[string]agent{
	"grok": {
		snapshot: snapshotGrok,
		plan:     planGrok,
		settings: map[string]settingWord{
			"theme":     {"theme", nonEmpty},
			"vim":       {"vim_mode", onOff},
			"prompt-bg": {"prompt_bg", nonEmpty},
		},
	},
	"claude": {
		snapshot: snapshotClaude,
		plan:     planClaude,
		settings: map[string]settingWord{"theme": {"theme", nonEmpty}, "tui": {"tui", nonEmpty}},
	},
	"codex": {
		snapshot: snapshotCodex,
		plan:     planCodex,
		settings: map[string]settingWord{"theme": {"theme", nonEmpty}},
	},
}

const (
	grokConfig     = ".grok/config.toml"
	grokPager      = ".grok/pager.toml"
	claudeSettings = ".claude/settings.json"
	codexConfig    = ".codex/config.toml"
)

var grokConfigKeys = []tomlOwned{
	{row: "theme", table: tablePath("ui"), key: "theme"},
	{row: "vim_mode", table: tablePath("ui"), key: "vim_mode", bool: true},
	{row: "terminal_theme", table: tablePath("features"), key: "terminal_theme", bool: true},
}

var grokPagerKeys = []tomlOwned{
	{row: "prompt_bg", table: tablePath("scrollback", "blocks", "prompt"), key: "bg"},
}

var codexConfigKeys = []tomlOwned{{row: "theme", table: "", key: "theme"}}

// codexScopes are the keymap tables tesseract owns, [tui.keymap.<scope>].
var codexScopes = []string{"global", "composer", "pager"}

// claudeOwned are the keys tesseract owns inside settings.json, a file
// Claude also writes. ~/.claude/keybindings.json is a whole file tesseract
// owns, so its source is claude/keybindings.json in git and install.sh
// installs it; no tool command reads or writes it.
var claudeOwned = []string{"theme", "tui"}

func nonEmpty(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("value is empty")
	}
	return value, nil
}

func onOff(value string) (string, error) {
	switch value {
	case "on":
		return "true", nil
	case "off":
		return "false", nil
	}
	return "", fmt.Errorf("vim takes on or off")
}

// readFile reads a tool file. A missing required file is an error that names
// it; a missing optional file is nil with no error.
func readFile(path string, required bool) ([]byte, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && !required {
		return nil, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%s does not exist", path)
	}
	return data, err
}

func snapshotTOML(path string, required bool, owned []tomlOwned, st *state) (*tomlDoc, error) {
	data, err := readFile(path, required)
	if err != nil || data == nil {
		return nil, err
	}
	doc, err := parseTOML(string(data))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, key := range owned {
		raw, ok, err := doc.lookup(key.table, key.key)
		if err != nil || !ok {
			if err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			continue
		}
		value, err := ownedValue(raw, key.bool)
		if err != nil {
			return nil, fmt.Errorf("%s [%s] %s: %w", path, displayPath(key.table), key.key, err)
		}
		st.settings[key.row] = value
	}
	return doc, nil
}

func ownedValue(raw string, isBool bool) (string, error) {
	value, err := parseValue(raw)
	if err != nil {
		return "", err
	}
	switch v := value.(type) {
	case bool:
		if isBool {
			return tomlBool(v), nil
		}
	case string:
		if !isBool {
			return v, nil
		}
	}
	if isBool {
		return "", fmt.Errorf("expected a bool")
	}
	return "", fmt.Errorf("expected a string")
}

// planTOML sets each owned key that has a row. data nil is a new file.
func planTOML(path string, data []byte, owned []tomlOwned, st state) ([]byte, error) {
	doc, err := parseTOML(string(data))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, key := range owned {
		value, ok := st.settings[key.row]
		if !ok {
			continue
		}
		literal := tomlString(value)
		if key.bool {
			literal = tomlBool(value == "true")
		}
		if err := doc.set(key.table, key.key, literal); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	return []byte(doc.String()), nil
}

func hasRow(st state, owned []tomlOwned) bool {
	for _, key := range owned {
		if _, ok := st.settings[key.row]; ok {
			return true
		}
	}
	return false
}

// changed adds a write when the planned bytes differ from the file.
func changed(writes []fileWrite, tool, path string, old, data []byte) []fileWrite {
	if old != nil && string(old) == string(data) {
		return writes
	}
	return append(writes, fileWrite{tool: tool, path: path, data: data})
}

func snapshotGrok(home string) (state, error) {
	st := state{settings: map[string]string{}}
	if _, err := snapshotTOML(filepath.Join(home, grokConfig), true, grokConfigKeys, &st); err != nil {
		return st, err
	}
	_, err := snapshotTOML(filepath.Join(home, grokPager), false, grokPagerKeys, &st)
	return st, err
}

func planGrok(home string, st state) ([]fileWrite, error) {
	config := filepath.Join(home, grokConfig)
	old, err := readFile(config, true)
	if err != nil {
		return nil, err
	}
	data, err := planTOML(config, old, grokConfigKeys, st)
	if err != nil {
		return nil, err
	}
	writes := changed(nil, "grok", config, old, data)
	if !hasRow(st, grokPagerKeys) {
		return writes, nil
	}
	pager := filepath.Join(home, grokPager)
	old, err = readFile(pager, false)
	if err != nil {
		return nil, err
	}
	data, err = planTOML(pager, old, grokPagerKeys, st)
	if err != nil {
		return nil, err
	}
	return changed(writes, "grok", pager, old, data), nil
}

func snapshotCodex(home string) (state, error) {
	st := state{settings: map[string]string{}}
	path := filepath.Join(home, codexConfig)
	doc, err := snapshotTOML(path, true, codexConfigKeys, &st)
	if err != nil {
		return st, err
	}
	for _, scope := range codexScopes {
		rows, err := codexKeymap(doc, scope)
		if err != nil {
			return st, fmt.Errorf("%s: %w", path, err)
		}
		st.bindings = append(st.bindings, rows...)
	}
	return st, nil
}

// codexKeymap reads [tui.keymap.<scope>]: each action and its chords.
func codexKeymap(doc *tomlDoc, scope string) ([]Binding, error) {
	table := tablePath("tui", "keymap", scope)
	section, err := doc.section(table)
	if err != nil || section == nil {
		return nil, err
	}
	var rows []Binding
	for i := range section.keys {
		key := &section.keys[i]
		if strings.Contains(key.name, "\x1f") {
			return nil, fmt.Errorf("[%s] holds a dotted key", displayPath(table))
		}
		value, err := parseValue(doc.rawValue(key))
		if err != nil {
			return nil, fmt.Errorf("[%s] %s: %w", displayPath(table), key.name, err)
		}
		chords, ok := value.([]string)
		if s, isString := value.(string); isString {
			chords, ok = []string{s}, true
		}
		if !ok {
			return nil, fmt.Errorf("[%s] %s: expected a chord or a list of chords", displayPath(table), key.name)
		}
		rows = append(rows, Binding{Tool: "codex", Scope: scope, Key: key.name, Value: chordsJSON(chords)})
	}
	return rows, nil
}

func chordsJSON(chords []string) string {
	data, _ := json.Marshal(chords)
	return string(data)
}

func planCodex(home string, st state) ([]fileWrite, error) {
	path := filepath.Join(home, codexConfig)
	old, err := readFile(path, true)
	if err != nil {
		return nil, err
	}
	data, err := planTOML(path, old, codexConfigKeys, st)
	if err != nil {
		return nil, err
	}
	doc, err := parseTOML(string(data))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, scope := range codexScopes {
		keys, err := codexKeys(st, scope)
		if err != nil {
			return nil, err
		}
		if err := doc.replaceTable(tablePath("tui", "keymap", scope), keys); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	return changed(nil, "codex", path, old, []byte(doc.String())), nil
}

func codexKeys(st state, scope string) ([]tableKey, error) {
	var keys []tableKey
	for _, row := range st.bindings {
		if row.Scope != scope {
			continue
		}
		var chords []string
		if err := json.Unmarshal([]byte(row.Value), &chords); err != nil {
			return nil, fmt.Errorf("codex %s %s: the recorded chords are not a list", scope, row.Key)
		}
		keys = append(keys, tableKey{name: row.Key, literal: tomlStrings(chords)})
	}
	return keys, nil
}

func snapshotClaude(home string) (state, error) {
	st := state{settings: map[string]string{}}
	path := filepath.Join(home, claudeSettings)
	data, err := readFile(path, true)
	if err != nil {
		return st, err
	}
	obj, err := parseJSONObject(data)
	if err != nil {
		return st, fmt.Errorf("%s: %w", path, err)
	}
	for _, key := range claudeOwned {
		raw, err := obj.value(key)
		if err != nil || raw == nil {
			if err != nil {
				return st, fmt.Errorf("%s: %w", path, err)
			}
			continue
		}
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return st, fmt.Errorf("%s %s: expected a string", path, key)
		}
		st.settings[key] = value
	}
	return st, nil
}

func planClaude(home string, st state) ([]fileWrite, error) {
	path := filepath.Join(home, claudeSettings)
	old, err := readFile(path, true)
	if err != nil {
		return nil, err
	}
	obj, err := parseJSONObject(old)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, key := range claudeOwned {
		value, ok := st.settings[key]
		if !ok {
			continue
		}
		if err := obj.set(key, func(string) string { return jsonString(value) }); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	return changed(nil, "claude", path, old, obj.data), nil
}
