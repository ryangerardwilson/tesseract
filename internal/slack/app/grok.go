package app

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The desk classifies with the real Grok. The first grok on the operator's
// PATH is c3po's account dispatcher, which starts c3po grok and, outside
// tmux, a session that prints nothing on stdout. These are the marks c3po's
// launcher skips for the same reason.
const (
	shimMarker    = "# c3po shim"
	wrapperMarker = "omarchy-agent-account-exec"
	dispatcherDir = "/omarchy/agent-accounts/bin/"
)

// grokBinary is the program classify runs for the configured Grok: a path
// that is a real program as given, otherwise the first executable of its
// name on path that is not a c3po shim, an account wrapper, or in Omarchy's
// dispatcher directory.
func grokBinary(name, path string) (string, error) {
	if strings.ContainsRune(name, '/') {
		if realProgram(name) {
			return name, nil
		}
		name = filepath.Base(name)
	}
	for _, dir := range filepath.SplitList(path) {
		if dir == "" {
			continue
		}
		if candidate := filepath.Join(dir, name); realProgram(candidate) {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("%s is not on PATH outside the c3po shims", name)
}

// realProgram reports whether path is an executable file that is not a
// c3po shim, an account wrapper, or a dispatcher.
func realProgram(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Mode()&0o111 == 0 || strings.Contains(filepath.ToSlash(path), dispatcherDir) {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	return !bytes.Contains(head[:n], []byte(shimMarker)) && !bytes.Contains(head[:n], []byte(wrapperMarker))
}
