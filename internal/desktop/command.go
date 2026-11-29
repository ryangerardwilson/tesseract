package desktop

import (
	"fmt"
	"io"
)

// IsCommand reports whether argv is a desktop command, which never prepares
// or touches tmux.
func IsCommand(argv []string) bool {
	if len(argv) < 2 {
		return false
	}
	switch argv[0] {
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
	if len(argv) == 2 && argv[0] == "list" && argv[1] == "desktop" {
		return list(out)
	}
	if len(argv) == 2 && argv[0] == "snapshot" && argv[1] == "desktop" {
		return snapshotLook(out, errOut)
	}
	return fmt.Errorf("valid desktop shape: tesseract list desktop | tesseract snapshot desktop")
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
