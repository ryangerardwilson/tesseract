package desktop

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// settingKeydConfig is the text of ~/.config/km/keyd.config at the last
// successful km apply. internal/cli records it, since keyd stays free of
// module imports.
const settingKeydConfig = "keyd_config"

// errStop marks a restore step after which nothing else may run.
var errStop = errors.New("restore stopped")

// Restored is what restore desktop leaves for the keyd step internal/cli
// runs last.
type Restored struct {
	// KeydConfig is the recorded keyd config, or empty when none is recorded.
	KeydConfig string
	// Failed joins the steps that failed while the restore went on.
	Failed error
}

// restoreSteps rebuild a new machine from the record, in order: theme
// install then set, font, background, plugins, Hyprland, then the hooks that
// keep it there.
var restoreSteps = []step{
	{name: "theme", run: restoreTheme},
	{name: "font", run: restoreFont},
	{name: "background", run: applyBackground},
	{name: "plugins", run: applyPlugins},
	{name: "hyprland", run: applyHyprland},
	{name: "hooks", run: installHooks},
}

// Restore makes a new machine match the record. A record it cannot open, a
// held lock, or a recorded font that is not installed returns an error, and
// nothing after it runs. Any other failed step is reported in Failed after
// the remaining steps ran.
func Restore(out io.Writer, errOut io.Writer) (Restored, error) {
	store, err := Open()
	if err != nil {
		return Restored{}, err
	}
	record, err := store.Load()
	if err != nil {
		return Restored{}, err
	}
	release, err := acquireLock()
	if err != nil {
		return Restored{}, err
	}
	defer release()
	var failed []string
	for _, s := range restoreSteps {
		err := s.run(record, errOut)
		if errors.Is(err, errStop) {
			return Restored{}, fmt.Errorf("%s: %w", s.name, err)
		}
		if err != nil {
			fmt.Fprintf(errOut, "%s: %v\n", s.name, err)
			failed = append(failed, s.name)
		}
	}
	restored := Restored{KeydConfig: record.Settings[settingKeydConfig]}
	if len(failed) > 0 {
		restored.Failed = fmt.Errorf("the desktop does not match the record: %s failed", strings.Join(failed, ", "))
		return restored, nil
	}
	fmt.Fprintln(out, "the desktop matches the record")
	return restored, nil
}

func restoreTheme(record Record, errOut io.Writer) error {
	id := record.Settings[settingTheme]
	if id == "" {
		return nil
	}
	return ensureTheme(id, record.Settings[settingThemeSource], errOut)
}

// restoreFont stops the restore when omarchy font list does not hold the
// recorded font. Which package ships a font is not guessed.
func restoreFont(record Record, errOut io.Writer) error {
	font := record.Settings[settingFont]
	if font == "" {
		return nil
	}
	out, err := queryTool("omarchy", "font", "list")
	if err != nil {
		return fmt.Errorf("%w: %v", errStop, err)
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.EqualFold(strings.TrimSpace(line), font) {
			return applyFont(record, errOut)
		}
	}
	return fmt.Errorf("%w: the recorded font %q is not installed; install it, then run tesseract restore desktop again", errStop, font)
}

// RecordKeydConfig stores the keyd config text after a successful km apply.
func RecordKeydConfig(text string, errOut io.Writer) error {
	store, err := Open()
	if err != nil {
		return err
	}
	return store.write([]string{setSettingSQL(settingKeydConfig, text)}, errOut)
}
