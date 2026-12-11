package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"

	"github.com/ryangerardwilson/tesseract/internal/desktop"
	"github.com/ryangerardwilson/tesseract/internal/gitgate"
	"github.com/ryangerardwilson/tesseract/internal/keyd"
)

// restoreDesktop rebuilds a new machine from the desktop record, then runs
// km apply last from the working directory's checkout. The record holds no
// keyd config, and restore writes none.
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
	if rc := applyKM(keyd.NewRunner(out, errOut, os.Stdin), ".", errOut); rc != 0 {
		return rc
	}
	return code
}

// keydSource is keyd/keyd.config of the git worktree that holds dir. With
// gate, the worktree's HEAD must be an ancestor of origin/main and the file
// must be committed.
func keydSource(dir string, gate bool) (string, error) {
	root, err := gitgate.Root(dir)
	if err != nil {
		return "", err
	}
	if gate {
		if root, err = gitgate.Check(root, keyd.SourcePath); err != nil {
			return "", err
		}
	}
	source := filepath.Join(root, keyd.SourcePath)
	if _, err := os.Stat(source); err != nil {
		return "", fmt.Errorf("%s is not a tesseract checkout: %w", root, err)
	}
	return source, nil
}

// configKM opens the checkout's keyd/keyd.config in the editor.
func configKM(runner keyd.Runner, dir string, errOut io.Writer) int {
	source, err := keydSource(dir, false)
	if err != nil {
		fmt.Fprintf(errOut, "km config: %v\n", err)
		return 1
	}
	runner.Source = source
	return runner.Run([]string{"config"})
}

// applyKM installs the checkout's keyd/keyd.config only from a clean commit
// on origin/main.
func applyKM(runner keyd.Runner, dir string, errOut io.Writer) int {
	source, err := keydSource(dir, true)
	if err != nil {
		fmt.Fprintf(errOut, "km apply: %v\n", err)
		return 1
	}
	runner.Source = source
	return runner.Run([]string{"apply"})
}

// writeCommit prints the commit the binary was built from, for install.sh
// from <file>. A binary built from a modified tree, or with no VCS stamp,
// prints nothing, and install.sh refuses it.
func writeCommit(out io.Writer) error {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return nil
	}
	revision, modified := "", false
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			modified = setting.Value == "true"
		}
	}
	if revision == "" || modified {
		return nil
	}
	_, err := fmt.Fprintln(out, revision)
	return err
}
