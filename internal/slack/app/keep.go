package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// nebula keep owns the durable copy of the desk database at
// s3://backups/tesseract-slack.sqlite. The desk commits locally, says "this
// file changed", and returns; keep's worker uploads a consistent snapshot
// later. A missing file at startup comes back through keep restore; see
// restoreFocus in migrate.go.

const (
	markWait    = 5 * time.Second  // local only: a record and a lock
	restoreWait = 90 * time.Second // one download over SSH
)

// errNoKeep is a binary that was given no nebula to call, such as a test
// binary.
var errNoKeep = errors.New("no nebula keep in tests")

// Nebula is the nebula binary keep runs. The entry point resolves it once
// and passes it to Run. Missing says why this machine has none and fails
// the first keep call. The zero Nebula, which a test binary has, calls no
// nebula.
type Nebula struct {
	Path    string
	Missing error
}

// keepNebula is the nebula Run was given.
var keepNebula Nebula

// wakeBackup tells nebula keep the database changed. A failed mark leaves
// the commit in place; keep's sweep and status show the copy lagging.
// Tests replace it.
var wakeBackup = func(path string) {
	_, _ = runKeep(markWait, "mark", focusDatabaseName, path)
}

// runKeep runs one nebula keep verb and returns its stdout. NEBULA_BIN, when
// set, names the nebula to run in place of the one Run was given.
func runKeep(wait time.Duration, verb, name, path string) (string, error) {
	if os.Getenv("SQLX_ROOT") != "" || path == "" {
		return "", errNoKeep
	}
	bin := os.Getenv("NEBULA_BIN")
	if bin == "" {
		if keepNebula.Missing != nil {
			return "", keepNebula.Missing
		}
		bin = keepNebula.Path
	}
	if bin == "" {
		return "", errNoKeep
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "keep", verb, name, path)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		text := strings.TrimSpace(stderr.String())
		if text == "" {
			text = err.Error()
		}
		return "", fmt.Errorf("nebula keep %s %s: %s", verb, name, text)
	}
	return strings.TrimSpace(string(out)), nil
}
