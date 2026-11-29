package desktop

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// runtimeDir is where the record and the applying lock live.
func runtimeDir() string {
	if base := os.Getenv("XDG_RUNTIME_DIR"); base != "" {
		return filepath.Join(base, databaseName)
	}
	return filepath.Join("/dev/shm", fmt.Sprintf("%s-%d", databaseName, os.Getuid()))
}

// LockPath is the file apply holds while it changes the desktop. The
// installed hooks exit at once while it exists.
func LockPath() string {
	return filepath.Join(runtimeDir(), "applying")
}

// acquireLock creates the lock file with this process id. A lock left by a
// process that is gone is taken over.
func acquireLock() (func(), error) {
	path := LockPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	for attempt := 0; attempt < 2; attempt++ {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			_, writeErr := fmt.Fprintf(f, "%d\n", os.Getpid())
			closeErr := f.Close()
			if writeErr != nil || closeErr != nil {
				os.Remove(path)
				return nil, errors.Join(writeErr, closeErr)
			}
			return func() { os.Remove(path) }, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		if !lockIsStale(path) {
			return nil, fmt.Errorf("another tesseract is applying the desktop (%s)", path)
		}
		os.Remove(path)
	}
	return nil, fmt.Errorf("could not take %s", path)
}

func lockIsStale(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return errors.Is(err, os.ErrNotExist)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return true
	}
	return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}

type step struct {
	name string
	run  func(Record, io.Writer) error
}

// applySteps make the machine match the record, in order.
// Theme comes before background: omarchy theme set picks the theme's own
// background, and the recorded one goes back on top.
var applySteps = []step{
	{name: "hooks", run: installHooks},
	{name: "theme", run: applyTheme},
	{name: "font", run: applyFont},
	{name: "background", run: applyBackground},
	{name: "plugins", run: applyPlugins},
	{name: "hyprland", run: applyHyprland},
}

// applyDesktop opens the record before it touches anything, so a record it
// cannot read leaves tesseract.lua as it is. Every step runs; a failed step
// is reported and fails the command.
func applyDesktop(out io.Writer, errOut io.Writer) error {
	store, err := Open()
	if err != nil {
		return err
	}
	record, err := store.Load()
	if err != nil {
		return err
	}
	release, err := acquireLock()
	if err != nil {
		return err
	}
	defer release()
	if err := runSteps(applySteps, record, errOut); err != nil {
		return err
	}
	fmt.Fprintln(out, "the desktop matches the record")
	return nil
}

func runSteps(steps []step, record Record, errOut io.Writer) error {
	var failed []string
	for _, s := range steps {
		if err := s.run(record, errOut); err != nil {
			fmt.Fprintf(errOut, "%s: %v\n", s.name, err)
			failed = append(failed, s.name)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("the desktop does not match the record: %s failed", strings.Join(failed, ", "))
	}
	return nil
}
