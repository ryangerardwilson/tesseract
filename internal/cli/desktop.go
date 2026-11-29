package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ryangerardwilson/tesseract/internal/desktop"
	"github.com/ryangerardwilson/tesseract/internal/keyd"
)

// restoreDesktop rebuilds a new machine from the desktop record, then runs
// km apply last. The recorded keyd config is written only when
// ~/.config/km/keyd.config is absent.
func restoreDesktop(out io.Writer, errOut io.Writer) int {
	restored, err := desktop.Restore(out, errOut)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	code := 0
	if restored.Failed != nil {
		fmt.Fprintln(errOut, restored.Failed)
		code = 1
	}
	runner := keyd.NewRunner(out, errOut, os.Stdin)
	path := runner.ConfigPath()
	_, statErr := os.Stat(path)
	switch {
	case statErr == nil:
	case !errors.Is(statErr, os.ErrNotExist):
		fmt.Fprintln(errOut, statErr)
		return 1
	case restored.KeydConfig == "":
		fmt.Fprintln(errOut, "keyd: no config is recorded and none is on disk; km apply skipped")
		return code
	default:
		if err := writeKeydConfig(path, restored.KeydConfig); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
	}
	if rc := applyKM(runner, errOut); rc != 0 {
		return rc
	}
	return code
}

func writeKeydConfig(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(text), 0o644)
}

// applyKM runs km apply and, after it returns 0, records the installed
// config in the desktop record. A failed record is reported and keeps the
// exit code of km apply.
func applyKM(runner keyd.Runner, errOut io.Writer) int {
	if rc := runner.Run([]string{"apply"}); rc != 0 {
		return rc
	}
	text, err := os.ReadFile(runner.ConfigPath())
	if err == nil {
		err = desktop.RecordKeydConfig(string(text), errOut)
	}
	if err != nil {
		fmt.Fprintf(errOut, "keyd config was applied but not recorded: %v\n", err)
	}
	return 0
}
