package desktop

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// ApplyingEnv is set on every Omarchy child tesseract starts. The installed
// theme-set and font-set hooks exit at once when they see it, so a write
// tesseract makes is not chased back by its own hook.
const ApplyingEnv = "TESSERACT_DESKTOP_APPLYING"

// childEnv is this process's environment with ApplyingEnv set.
func childEnv() []string {
	return append(os.Environ(), ApplyingEnv+"=1")
}

// runOmarchy runs omarchy with the arguments and streams its output to
// errOut. Only a zero exit is success.
func runOmarchy(errOut io.Writer, args ...string) error {
	return runTool(errOut, "omarchy", args...)
}

func runTool(errOut io.Writer, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Env = childEnv()
	cmd.Stdout = errOut
	cmd.Stderr = errOut
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

// queryTool runs a read-only command and returns its stdout.
func queryTool(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Env = childEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return stdout.String(), fmt.Errorf("%s %s: %s", name, strings.Join(args, " "), msg)
	}
	return stdout.String(), nil
}

// omarchyState is ~/.local/state/omarchy/current, where omarchy theme set
// writes theme.name and omarchy theme bg set points the background link.
func omarchyState() string {
	return filepath.Join(os.Getenv("HOME"), ".local", "state", "omarchy", "current")
}

var themeTag = regexp.MustCompile(`<[^>]+>`)

// themeID is the name omarchy theme set stores for a theme: tags removed,
// lower case, and spaces as dashes.
func themeID(name string) string {
	name = themeTag.ReplaceAllString(name, "")
	return strings.ReplaceAll(strings.ToLower(name), " ", "-")
}

// liveTheme reads the theme.name state file omarchy theme current reads.
func liveTheme() (string, error) {
	data, err := os.ReadFile(filepath.Join(omarchyState(), "theme.name"))
	if err != nil {
		return "", fmt.Errorf("read the live theme: %w", err)
	}
	theme := strings.TrimSpace(string(data))
	if theme == "" {
		return "", fmt.Errorf("read the live theme: theme.name is empty")
	}
	return theme, nil
}

// liveFont is omarchy font current, the monospace family fontconfig picks.
func liveFont() (string, error) {
	out, err := queryTool("omarchy", "font", "current")
	if err != nil {
		return "", fmt.Errorf("read the live font: %w", err)
	}
	font := strings.TrimSpace(out)
	if font == "" {
		return "", fmt.Errorf("read the live font: omarchy font current printed nothing")
	}
	return font, nil
}

// liveBackground resolves the background link omarchy theme bg current
// reads.
func liveBackground() (string, error) {
	path, err := filepath.EvalSymlinks(filepath.Join(omarchyState(), "background"))
	if err != nil {
		return "", fmt.Errorf("read the live background: %w", err)
	}
	return path, nil
}
