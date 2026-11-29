package desktop

import (
	_ "embed"
	"io"
	"os"
	"path/filepath"
)

// hookScript is the one script installed for every hook type. It runs
// tesseract apply desktop unless tesseract itself is applying.
//
//go:embed hooks/tesseract-desktop
var hookScript string

const hookName = "tesseract-desktop"

// hookTypes are the Omarchy hooks that run the script: omarchy update runs
// post-update, omarchy theme set runs theme-set, and omarchy font set runs
// font-set.
var hookTypes = []string{"post-update", "theme-set", "font-set"}

// hookPath is where omarchy hook install puts the script for a hook type.
func hookPath(hookType string) string {
	return filepath.Join(os.Getenv("HOME"), ".config", "omarchy", "hooks", hookType+".d", hookName)
}

// installHooks installs the script with omarchy hook install for each hook
// type whose installed copy is missing or differs.
func installHooks(_ Record, errOut io.Writer) error {
	staged := ""
	for _, hookType := range hookTypes {
		if data, err := os.ReadFile(hookPath(hookType)); err == nil && string(data) == hookScript {
			continue
		}
		if staged == "" {
			dir := filepath.Join(runtimeDir(), "hook")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return err
			}
			staged = filepath.Join(dir, hookName)
			if err := os.WriteFile(staged, []byte(hookScript), 0o700); err != nil {
				return err
			}
		}
		if err := runOmarchy(errOut, "hook", "install", hookType, staged); err != nil {
			return err
		}
	}
	return nil
}
