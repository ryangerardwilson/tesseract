package desktop

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// guardLine is the one line apply adds to the end of hyprland.lua. It loads
// tesseract.lua, which install.sh installs from hypr/tesseract.lua in git,
// only while that file exists.
const guardLine = `if package.searchpath("hypr.tesseract", package.path) then require("hypr.tesseract") end`

// hyprDir is the directory Omarchy's Lua bootstrap puts on package.path as
// hypr.*.
func hyprDir() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(base, "hypr")
}

func hasGuard(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == guardLine {
			return true
		}
	}
	return false
}

// applyHyprland appends the guard line to hyprland.lua when it is missing
// and then reloads Hyprland. It never writes tesseract.lua: that file's
// source is in git, not the record. An entry that already holds the guard
// is left alone and nothing reloads.
func applyHyprland(_ Record, errOut io.Writer) error {
	entry := filepath.Join(hyprDir(), "hyprland.lua")
	entryText, err := os.ReadFile(entry)
	if err != nil {
		return fmt.Errorf("read %s: %w; tesseract does not create it", entry, err)
	}
	if hasGuard(string(entryText)) {
		return nil
	}
	if err := appendGuard(entry, string(entryText)); err != nil {
		return err
	}
	problems, err := reloadHyprland(errOut)
	if err != nil {
		return fmt.Errorf("hyprland reload: %w", err)
	}
	if problems != "" {
		return fmt.Errorf("hyprland reports config errors after the guard line was added:\n%s", problems)
	}
	return nil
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
