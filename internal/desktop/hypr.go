package desktop

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// guardLine is the one line apply adds to the end of hyprland.lua. It loads
// the rendered overrides only while tesseract.lua exists.
const guardLine = `if package.searchpath("hypr.tesseract", package.path) then require("hypr.tesseract") end`

const luaHeader = "-- Rendered by tesseract apply desktop from the tesseract-desktop record.\n" +
	"-- Change it with tesseract register and unregister; apply replaces this file.\n"

// hyprDir is the directory Omarchy's Lua bootstrap puts on package.path as
// hypr.*.
func hyprDir() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(base, "hypr")
}

var ruleKey = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

var luaNumber = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// parseRule checks layer rule words, each key=value, and returns the Lua
// fields hl.layer_rule takes after its match.
func parseRule(words []string) ([]string, error) {
	if len(words) == 0 {
		return nil, fmt.Errorf("a layer rule needs at least one key=value")
	}
	fields := make([]string, 0, len(words))
	for _, word := range words {
		key, value, ok := strings.Cut(word, "=")
		if !ok || !ruleKey.MatchString(key) || key == "match" || value == "" || strings.ContainsAny(value, " \t\r\n") {
			return nil, fmt.Errorf("layer rule %q is not key=value", word)
		}
		fields = append(fields, key+" = "+luaValue(value))
	}
	return fields, nil
}

func luaValue(value string) string {
	if value == "true" || value == "false" || luaNumber.MatchString(value) {
		return value
	}
	return luaQuote(value)
}

// luaQuote is a Lua string literal for value.
func luaQuote(value string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(value); i++ {
		c := value[i]
		switch {
		case c == '\\' || c == '"':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c == '\n':
			b.WriteString(`\n`)
		case c < 0x20 || c == 0x7f:
			fmt.Fprintf(&b, `\%03d`, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// renderLua is tesseract.lua for the override rows: o.rebind for each bind
// and hl.layer_rule for each layer.
func renderLua(overrides []Override) (string, error) {
	var b strings.Builder
	b.WriteString(luaHeader)
	for _, row := range overrides {
		switch row.Kind {
		case "bind":
			fmt.Fprintf(&b, "o.rebind(%s, %s, %s)\n", luaQuote(row.Key), luaQuote("tesseract"), luaQuote(row.Value))
		case "layer":
			fields, err := parseRule(strings.Fields(row.Value))
			if err != nil {
				return "", fmt.Errorf("layer %s: %w", row.Key, err)
			}
			fmt.Fprintf(&b, "hl.layer_rule({ match = { namespace = %s }, %s })\n", luaQuote(row.Key), strings.Join(fields, ", "))
		default:
			return "", fmt.Errorf("unknown override kind %q", row.Kind)
		}
	}
	return b.String(), nil
}

func hasGuard(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == guardLine {
			return true
		}
	}
	return false
}

// applyHyprland renders tesseract.lua and reloads Hyprland when the file or
// the guard changes. When hyprctl configerrors reports anything, the previous
// tesseract.lua comes back and Hyprland reloads again.
func applyHyprland(record Record, errOut io.Writer) error {
	dir := hyprDir()
	entry := filepath.Join(dir, "hyprland.lua")
	target := filepath.Join(dir, "tesseract.lua")
	entryText, err := os.ReadFile(entry)
	if err != nil {
		return fmt.Errorf("read %s: %w; tesseract does not create it", entry, err)
	}
	rendered, err := renderLua(record.Overrides)
	if err != nil {
		return err
	}
	previous, err := os.ReadFile(target)
	hadPrevious := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	needGuard := !hasGuard(string(entryText))
	if hadPrevious && string(previous) == rendered && !needGuard {
		return nil
	}
	if err := writeFile(target, rendered); err != nil {
		return err
	}
	if needGuard {
		if err := appendGuard(entry, string(entryText)); err != nil {
			return err
		}
	}
	problems, err := reloadHyprland(errOut)
	if err == nil && problems == "" {
		return nil
	}
	if restoreErr := restoreLua(target, previous, hadPrevious); restoreErr != nil {
		return fmt.Errorf("restore %s: %w", target, restoreErr)
	}
	if _, reloadErr := reloadHyprland(errOut); reloadErr != nil {
		fmt.Fprintln(errOut, reloadErr)
	}
	if err != nil {
		return fmt.Errorf("hyprland reload: %w; the previous tesseract.lua is back", err)
	}
	return fmt.Errorf("hyprland rejected tesseract.lua; the previous file is back:\n%s", problems)
}

// reloadHyprland runs omarchy restart hyprctl, then returns what hyprctl
// configerrors reports.
func reloadHyprland(errOut io.Writer) (string, error) {
	if err := runOmarchy(errOut, "restart", "hyprctl"); err != nil {
		return "", err
	}
	args := []string{"configerrors"}
	if os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") == "" {
		args = []string{"--instance", "0", "configerrors"}
	}
	out, err := queryTool("hyprctl", args...)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func restoreLua(target string, previous []byte, hadPrevious bool) error {
	if !hadPrevious {
		err := os.Remove(target)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return writeFile(target, string(previous))
}

// appendGuard appends in place, so a hyprland.lua that is a link into a
// dotfiles checkout stays a link.
func appendGuard(entry, text string) error {
	line := guardLine + "\n"
	if text != "" && !strings.HasSuffix(text, "\n") {
		line = "\n" + line
	}
	f, err := os.OpenFile(entry, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(line); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// writeFile replaces path through a temporary file in the same directory,
// keeping the mode of a file already there.
func writeFile(path, text string) error {
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(text); err != nil {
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
