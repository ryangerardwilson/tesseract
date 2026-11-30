package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/ryangerardwilson/tesseract/internal/display"
	"github.com/ryangerardwilson/tesseract/internal/space"
)

// isDisplayCommand reports whether argv is one of the external screen forms.
// They never touch tmux.
func isDisplayCommand(argv []string) bool {
	return argv[0] == "display"
}

func runDisplay(argv []string, out io.Writer, errOut io.Writer) int {
	if err := dispatchDisplay(argv, out, errOut); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

func dispatchDisplay(argv []string, out io.Writer, errOut io.Writer) error {
	if len(argv) < 2 || len(argv) > 3 || (len(argv) == 3) != (argv[1] == "pin") {
		return errors.New(display.Usage)
	}
	dir, err := display.RuntimeDir()
	if err != nil {
		return err
	}
	screen := display.Display{Run: space.Hyprctl, Dir: dir}
	switch argv[1] {
	case "watch":
		socket, err := display.EventSocket()
		if err != nil {
			return err
		}
		return screen.Watch(socket, display.Settle, errOut)
	case "status":
		status, err := screen.Status()
		if err != nil {
			return err
		}
		fmt.Fprintln(out, status)
		return nil
	case "pin":
		workspace, err := space.ParseWorkspace(argv[2])
		if err != nil {
			return err
		}
		status, err := screen.Toggle(workspace)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, status)
		return nil
	}
	return errors.New(display.Usage)
}
