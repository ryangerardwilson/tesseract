package desktop

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/ryangerardwilson/tesseract/internal/appdb"
)

// errHyprInGit answers register and unregister of a bind or layer rule.
// ~/.config/hypr/tesseract.lua is a whole file tesseract owns, so its source
// is hypr/tesseract.lua in the tesseract repo and install.sh installs it.
const errHyprInGit = "Hyprland binds and layer rules live in hypr/tesseract.lua in the tesseract repo; " +
	"edit it there, land it on origin/main, and install.sh installs it"

// Usage lists the desktop command shapes.
const Usage = "tesseract set theme <id> [--from <git-url>] | tesseract set font <name> | tesseract set background <path> | " +
	"tesseract register plugin <id> <source> | tesseract unregister plugin <id> | " +
	"tesseract list desktop | tesseract apply desktop | tesseract apply theme [<dir>] | tesseract snapshot desktop | tesseract restore desktop"

// IsCommand reports whether argv is a desktop command Run handles. None
// prepares or touches tmux. restore desktop ends with km apply, so
// internal/cli runs it through Restore.
func IsCommand(argv []string) bool {
	if len(argv) < 2 {
		return false
	}
	switch argv[0] {
	case "set", "register", "unregister":
		return true
	case "apply":
		return argv[1] == "desktop" || argv[1] == "theme"
	case "list", "snapshot":
		return argv[1] == "desktop"
	}
	return false
}

// Run runs one desktop command and returns its exit code.
func Run(argv []string, out io.Writer, errOut io.Writer) int {
	if err := dispatch(argv, out, errOut); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

func dispatch(argv []string, out io.Writer, errOut io.Writer) error {
	if len(argv) >= 2 && len(argv) <= 3 && argv[0] == "apply" && argv[1] == "theme" {
		src := defaultThemeSource
		if len(argv) == 3 {
			src = argv[2]
		}
		return applyThemeDir(src, out, errOut)
	}
	if len(argv) == 2 && argv[1] == "desktop" {
		switch argv[0] {
		case "list":
			return list(out)
		case "apply":
			return applyDesktop(out, errOut)
		case "snapshot":
			return snapshotLook(out, errOut)
		}
	}
	if len(argv) >= 3 && argv[0] == "set" {
		return setLook(argv, out, errOut)
	}
	if len(argv) >= 3 && argv[0] == "register" {
		return register(argv[1], argv[2], argv[3:], out, errOut)
	}
	if len(argv) == 3 && argv[0] == "unregister" {
		return unregister(argv[1], argv[2], out, errOut)
	}
	return usageError()
}

func usageError() error {
	return fmt.Errorf("valid desktop shape: %s", Usage)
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

// register writes a plugin row. A bind or layer rule is refused: its
// source is hypr/tesseract.lua in git.
func register(kind, key string, rest []string, out io.Writer, errOut io.Writer) error {
	if strings.TrimSpace(key) == "" || strings.ContainsAny(key, "\r\n") {
		return usageError()
	}
	switch kind {
	case "plugin":
		return registerPlugin(key, rest, out, errOut)
	case "bind", "layer":
		return fmt.Errorf("register %s: %s", kind, errHyprInGit)
	}
	return usageError()
}

func unregister(kind, key string, out io.Writer, errOut io.Writer) error {
	switch kind {
	case "plugin":
		return unregisterPlugin(key, out, errOut)
	case "bind", "layer":
		return fmt.Errorf("unregister %s: %s", kind, errHyprInGit)
	}
	return usageError()
}

// registerPlugin writes the plugin's id and source, a git URL or a local
// path. apply desktop enables it.
func registerPlugin(id string, rest []string, out io.Writer, errOut io.Writer) error {
	if len(rest) != 1 || strings.TrimSpace(rest[0]) == "" {
		return usageError()
	}
	source := rest[0]
	if !isGitURL(source) {
		abs, err := filepath.Abs(source)
		if err != nil {
			return err
		}
		source = abs
	}
	store, err := Open()
	if err != nil {
		return err
	}
	statement := "INSERT INTO shell_plugin (id, source) VALUES (" + appdb.Quote(id) + ", " + appdb.Quote(source) +
		") ON CONFLICT(id) DO UPDATE SET source = excluded.source"
	if err := store.write([]string{statement}, errOut); err != nil {
		return err
	}
	fmt.Fprintf(out, "registered plugin %s from %s; tesseract apply desktop enables it\n", id, source)
	return nil
}

func unregisterPlugin(id string, out io.Writer, errOut io.Writer) error {
	store, err := Open()
	if err != nil {
		return err
	}
	record, err := store.Load()
	if err != nil {
		return err
	}
	found := false
	for _, row := range record.Plugins {
		found = found || row.ID == id
	}
	if !found {
		return fmt.Errorf("the record has no plugin %s", id)
	}
	if err := store.write([]string{"DELETE FROM shell_plugin WHERE id = " + appdb.Quote(id)}, errOut); err != nil {
		return err
	}
	fmt.Fprintf(out, "unregistered plugin %s; Omarchy keeps it as it is\n", id)
	return nil
}

// snapshotLook reads the live theme, font, and background through Omarchy
// and writes them into the record. It is the bootstrap for a record that
// does not yet hold the look. No hook calls it.
func snapshotLook(out io.Writer, errOut io.Writer) error {
	theme, err := liveTheme()
	if err != nil {
		return err
	}
	font, err := liveFont()
	if err != nil {
		return err
	}
	background, err := liveBackground()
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
	statements := []string{
		setSettingSQL(settingTheme, theme),
		setSettingSQL(settingFont, font),
		setSettingSQL(settingBackground, background),
	}
	if record.Settings[settingTheme] != theme {
		statements = append(statements, deleteSettingSQL(settingThemeSource))
	}
	if err := store.write(statements, errOut); err != nil {
		return err
	}
	fmt.Fprintf(out, "recorded theme %s, font %s, background %s\n", theme, font, background)
	return nil
}
