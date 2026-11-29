package desktop

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// isGitURL reports whether source is a URL git clones: a scheme URL or the
// scp form user@host:path.
func isGitURL(source string) bool {
	if strings.Contains(source, "://") {
		return true
	}
	at := strings.Index(source, "@")
	colon := strings.Index(source, ":")
	slash := strings.Index(source, "/")
	return at > 0 && colon > at && (slash < 0 || colon < slash)
}

// themeInstalled asks omarchy theme dir where the theme lives and reports
// whether that directory exists.
func themeInstalled(id string) (bool, error) {
	out, err := queryTool("omarchy", "theme", "dir", id)
	if err != nil {
		return false, err
	}
	dir := strings.TrimSpace(out)
	if dir == "" {
		return false, nil
	}
	info, err := os.Stat(dir)
	return err == nil && info.IsDir(), nil
}

// ensureTheme makes the live theme id. A theme that is not installed is
// installed from source with omarchy theme install, which sets it too. The
// theme is set when the live theme still differs.
func ensureTheme(id, source string, errOut io.Writer) error {
	if source != "" {
		installed, err := themeInstalled(id)
		if err != nil {
			return err
		}
		if !installed {
			if err := runOmarchy(errOut, "theme", "install", source); err != nil {
				return err
			}
		}
	}
	if live, err := liveTheme(); err == nil && live == id {
		return nil
	}
	return runOmarchy(errOut, "theme", "set", id)
}

func applyTheme(record Record, errOut io.Writer) error {
	id := record.Settings[settingTheme]
	if id == "" {
		return nil
	}
	if live, err := liveTheme(); err == nil && live == id {
		return nil
	}
	return runOmarchy(errOut, "theme", "set", id)
}

func applyFont(record Record, errOut io.Writer) error {
	font := record.Settings[settingFont]
	if font == "" {
		return nil
	}
	if live, err := liveFont(); err == nil && strings.EqualFold(live, font) {
		return nil
	}
	return runOmarchy(errOut, "font", "set", font)
}

func applyBackground(record Record, errOut io.Writer) error {
	background := record.Settings[settingBackground]
	if background == "" {
		return nil
	}
	if live, err := liveBackground(); err == nil && sameFile(live, background) {
		return nil
	}
	return runOmarchy(errOut, "theme", "bg", "set", background)
}

func sameFile(a, b string) bool {
	resolved, err := filepath.EvalSymlinks(b)
	return err == nil && resolved == a
}

// setLook runs the Omarchy command for one look value and writes the row only
// after that command exits 0.
func setLook(argv []string, out io.Writer, errOut io.Writer) error {
	kind, value := argv[1], argv[2]
	if strings.TrimSpace(value) == "" {
		return usageError()
	}
	store, err := Open()
	if err != nil {
		return err
	}
	record, err := store.Load()
	if err != nil {
		return err
	}
	var statements []string
	switch {
	case kind == "theme" && (len(argv) == 3 || len(argv) == 5 && argv[3] == "--from"):
		statements, err = setTheme(record, value, argv[3:], errOut)
	case kind == "font" && len(argv) == 3:
		statements, err = []string{setSettingSQL(settingFont, value)}, runOmarchy(errOut, "font", "set", value)
	case kind == "background" && len(argv) == 3:
		statements, err = setBackground(value, errOut)
	default:
		return usageError()
	}
	if err != nil {
		return err
	}
	if err := store.write(statements, errOut); err != nil {
		return err
	}
	fmt.Fprintf(out, "set %s %s\n", kind, value)
	return nil
}

func setTheme(record Record, name string, from []string, errOut io.Writer) ([]string, error) {
	id := themeID(name)
	source := ""
	if len(from) == 2 {
		source = from[1]
		if !isGitURL(source) {
			return nil, fmt.Errorf("--from takes a git URL, not %q", source)
		}
	}
	if source == "" {
		if err := runOmarchy(errOut, "theme", "set", name); err != nil {
			return nil, err
		}
	} else if err := ensureTheme(id, source, errOut); err != nil {
		return nil, err
	}
	statements := []string{setSettingSQL(settingTheme, id)}
	switch {
	case source != "":
		statements = append(statements, setSettingSQL(settingThemeSource, source))
	case record.Settings[settingTheme] != id:
		statements = append(statements, deleteSettingSQL(settingThemeSource))
	}
	return statements, nil
}

func setBackground(path string, errOut io.Writer) ([]string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := runOmarchy(errOut, "theme", "bg", "set", abs); err != nil {
		return nil, err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	return []string{setSettingSQL(settingBackground, abs)}, nil
}
