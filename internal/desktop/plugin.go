package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

type livePlugin struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
}

// livePlugins is omarchy plugin list --json by id.
func livePlugins() (map[string]livePlugin, error) {
	out, err := queryTool("omarchy", "plugin", "list", "--json")
	if err != nil {
		return nil, err
	}
	var rows []livePlugin
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		return nil, fmt.Errorf("omarchy plugin list --json: %w", err)
	}
	plugins := make(map[string]livePlugin, len(rows))
	for _, row := range rows {
		plugins[row.ID] = row
	}
	return plugins, nil
}

// applyPlugins enables every recorded plugin through Omarchy. A plugin
// Omarchy already knows is enabled with omarchy plugin enable. One it does
// not know is added from its git URL with omarchy plugin add --enable --yes.
// Tesseract never clones or edits a plugin checkout itself.
func applyPlugins(record Record, errOut io.Writer) error {
	if len(record.Plugins) == 0 {
		return nil
	}
	live, err := livePlugins()
	if err != nil {
		return err
	}
	var errs []error
	for _, plugin := range record.Plugins {
		if err := applyPlugin(plugin, live, errOut); err != nil {
			errs = append(errs, fmt.Errorf("plugin %s: %w", plugin.ID, err))
		}
	}
	return errors.Join(errs...)
}

func applyPlugin(plugin Plugin, live map[string]livePlugin, errOut io.Writer) error {
	if found, ok := live[plugin.ID]; ok {
		if found.Enabled {
			return nil
		}
		return runOmarchy(errOut, "plugin", "enable", plugin.ID)
	}
	if !isGitURL(plugin.Source) {
		return fmt.Errorf("not installed, and omarchy plugin add takes a git URL; install %s first", plugin.Source)
	}
	if err := runOmarchy(errOut, "plugin", "add", plugin.Source, "--enable", "--yes"); err != nil {
		return err
	}
	after, err := livePlugins()
	if err != nil {
		return err
	}
	if _, ok := after[plugin.ID]; !ok {
		return fmt.Errorf("omarchy plugin add %s added no plugin with this id", plugin.Source)
	}
	return nil
}
