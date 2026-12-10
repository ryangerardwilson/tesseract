package peer

import (
	"bytes"
	"fmt"
	"os/exec"
	"sort"
	"strings"

	"github.com/ryangerardwilson/tesseract/internal/tmux"
)

// c3po runs one c3po command with the API's environment and returns its
// stdout. Tesseract never reads c3po's sqlite: every peer, link, message,
// and root request question goes through this CLI. C3PO_BIN in the API's
// environment overrides the binary.
func c3po(api *tmux.API, args ...string) (string, error) {
	bin := api.Env["C3PO_BIN"]
	if bin == "" {
		bin = "c3po"
		if path, err := lookPath(api, "c3po"); err == nil {
			bin = path
		}
	}
	cmd := exec.Command(bin, args...)
	cmd.Env = envList(api)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return stdout.String(), fmt.Errorf("c3po %s: %s", strings.Join(args, " "), msg)
	}
	return stdout.String(), nil
}

// lookPath finds name on the API's PATH.
func lookPath(api *tmux.API, name string) (string, error) {
	for _, dir := range strings.Split(api.Env["PATH"], ":") {
		if dir == "" {
			continue
		}
		path := dir + "/" + name
		if p, err := exec.LookPath(path); err == nil {
			return p, nil
		}
	}
	return "", exec.ErrNotFound
}

func envList(api *tmux.API) []string {
	out := make([]string, 0, len(api.Env))
	for k, v := range api.Env {
		out = append(out, k+"="+v)
	}
	sort.Strings(out)
	return out
}
