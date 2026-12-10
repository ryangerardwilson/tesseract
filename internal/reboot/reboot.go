// Package reboot is tesseract reboot: save the sessions, wait for every kept
// database to reach its copy, then reboot. A failed step stops it before the
// reboot.
package reboot

import (
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/ryangerardwilson/tesseract/internal/appdb"
	"github.com/ryangerardwilson/tesseract/internal/snapshot"
	"github.com/ryangerardwilson/tesseract/internal/tmux"
)

// FlushTimeout is how long nebula keep flush may take. Keep's own 20s default
// is too short for these uploads.
const FlushTimeout = "10m"

// ownDatabases are the sqlite files tesseract keeps under $XDG_RUNTIME_DIR.
// They go to s3 through appdb, not through keep, so the reboot uploads them
// itself and stops when a put fails.
var ownDatabases = []string{"tesseract", "tesseract-peers", "tesseract-desktop", "tesseract-tools"}

// System is everything the reboot touches. Tests replace it.
type System struct {
	// Snapshot saves the session record and returns the databases it uploaded.
	Snapshot func() ([]string, error)
	// Command runs an external command and returns its combined output.
	Command func(name string, args ...string) (string, error)
}

// Local is the live system: the tmux session snapshot, nebula, sync, and
// systemctl.
func Local(api *tmux.API) System {
	return System{
		Snapshot: func() ([]string, error) {
			if _, err := snapshot.WriteRuntimeSnapshotIfNonempty(api, nil); err != nil {
				return nil, err
			}
			return appdb.PublishExisting(ownDatabases...)
		},
		Command: func(name string, args ...string) (string, error) {
			out, err := exec.Command(name, args...).CombinedOutput()
			return string(out), err
		},
	}
}

type keepRow struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

// Run saves, then reboots, and returns the exit status. Nothing reboots
// unless every save step succeeded.
func Run(sys System, out, errOut io.Writer) int {
	uploaded, err := sys.Snapshot()
	if err != nil {
		return refuse(errOut, "session snapshot: %v", err)
	}
	if text, err := sys.Command("nebula", "keep", "sweep"); err != nil {
		return refuse(errOut, "nebula keep sweep: %s", reason(text, err))
	}
	flushText, flushErr := sys.Command("nebula", "keep", "flush", "--timeout", FlushTimeout)
	kept, lagging, err := keepStatus(sys)
	if err != nil {
		return refuse(errOut, "nebula keep status: %v", err)
	}
	if len(lagging) > 0 {
		return refuse(errOut, "still unkept after %s: %s", FlushTimeout, strings.Join(lagging, ", "))
	}
	if flushErr != nil {
		return refuse(errOut, "nebula keep flush: %s", reason(flushText, flushErr))
	}
	fmt.Fprintf(out, "tesseract reboot: saved session snapshot, uploaded %s, kept %s\n", list(uploaded), list(kept))
	if text, err := sys.Command("sync"); err != nil {
		return refuse(errOut, "sync: %s", reason(text, err))
	}
	if text, err := sys.Command("systemctl", "reboot"); err != nil {
		fmt.Fprintf(errOut, "tesseract reboot: systemctl reboot refused: %s; the save above stands\n", reason(text, err))
		return 1
	}
	return 0
}

// keepStatus reads nebula keep status and splits the names into kept and
// lagging.
func keepStatus(sys System) (kept, lagging []string, err error) {
	text, err := sys.Command("nebula", "keep", "status", "--json")
	if err != nil {
		return nil, nil, fmt.Errorf("%s", reason(text, err))
	}
	var rows []keepRow
	if err := json.Unmarshal([]byte(text), &rows); err != nil {
		return nil, nil, fmt.Errorf("unreadable output: %w", err)
	}
	for _, row := range rows {
		if row.State == "ok" {
			kept = append(kept, row.Name)
		} else {
			lagging = append(lagging, row.Name)
		}
	}
	return kept, lagging, nil
}

func refuse(errOut io.Writer, format string, args ...any) int {
	fmt.Fprintf(errOut, "tesseract reboot: %s; not rebooting\n", fmt.Sprintf(format, args...))
	return 1
}

func reason(text string, err error) string {
	if text = strings.TrimSpace(text); text != "" {
		return text
	}
	return err.Error()
}

func list(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}
