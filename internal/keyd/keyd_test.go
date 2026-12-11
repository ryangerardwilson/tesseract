package keyd

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestNoArgsMatchesHelp(t *testing.T) {
	noArgs := runCLI(t, nil, nil, nil)
	helpArgs := runCLI(t, []string{"help"}, nil, nil)

	if noArgs.code != 0 {
		t.Fatalf("no args exit = %d, stderr = %s", noArgs.code, noArgs.stderr)
	}
	if noArgs.stdout != helpArgs.stdout {
		t.Fatalf("no args help did not match help command")
	}
}

func TestConfigAndApplyRefuseWithoutASource(t *testing.T) {
	for _, verb := range []string{"config", "apply"} {
		result := runCLI(t, []string{verb}, map[string]string{"EDITOR": "/usr/bin/true"}, &recordingExecutor{})
		if result.code == 0 || !strings.Contains(result.stderr, "km needs keyd/keyd.config from a tesseract checkout") {
			t.Fatalf("%s: exit = %d, stderr = %s", verb, result.code, result.stderr)
		}
	}
}

func TestConfigOpensTheCheckoutSource(t *testing.T) {
	source := filepath.Join(t.TempDir(), "keyd", "keyd.config")
	if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("[ids]\n*\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := &recordingExecutor{}
	result := runCLIWithOptions(t, []string{"config"}, map[string]string{"EDITOR": "vi"}, exe, func(r *Runner) {
		r.Source = source
	})
	if result.code != 0 {
		t.Fatalf("exit = %d, stderr = %s", result.code, result.stderr)
	}
	if want := []string{"vi", source}; !reflect.DeepEqual(exe.attachedArgs, want) {
		t.Fatalf("editor args = %q, want %q", exe.attachedArgs, want)
	}
}

func TestApplyRetriesReloadAfterSocketError(t *testing.T) {
	target := filepath.Join(t.TempDir(), "keyd", "keyd.config")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("[main]\ncontrol = oneshot(control)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := &recordingExecutor{
		lookPath: map[string]string{"pacman": "/usr/bin/pacman"},
		runResults: []CommandResult{
			{Code: 0},
			{Code: 1, Stderr: "failed to connect to /var/run/keyd.socket"},
			{Code: 0},
			{Code: 0},
		},
	}

	result := runCLIWithOptions(t, []string{"apply"}, nil, exe, func(r *Runner) {
		r.Source = target
		r.EUID = 0
		r.SocketExists = func(string) bool { return true }
		r.Sleep = func(time.Duration) {}
	})

	if result.code != 0 {
		t.Fatalf("exit = %d, stdout = %s, stderr = %s", result.code, result.stdout, result.stderr)
	}
	want := [][]string{
		{"pacman", "-Q", "keyd"},
		{"install", "-Dm644", target, systemConfig},
		{"systemctl", "enable", "--now", "keyd.service"},
		{"keyd", "reload"},
		{"systemctl", "restart", "keyd.service"},
		{"keyd", "reload"},
	}
	if !reflect.DeepEqual(exe.commands, want) {
		t.Fatalf("commands = %#v, want %#v", exe.commands, want)
	}
}

type cliResult struct {
	stdout string
	stderr string
	code   int
}

func runCLI(t *testing.T, args []string, env map[string]string, exe Executor) cliResult {
	t.Helper()
	return runCLIWithOptions(t, args, env, exe, nil)
}

func runCLIWithOptions(t *testing.T, args []string, env map[string]string, exe Executor, configure func(*Runner)) cliResult {
	t.Helper()
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	merged := envMap(os.Environ())
	for key, value := range env {
		merged[key] = value
	}
	if exe == nil {
		exe = shellExecutor{}
	}
	runner := Runner{
		Out:          &stdout,
		Err:          &stderr,
		In:           strings.NewReader(""),
		Exe:          exe,
		Env:          merged,
		EUID:         os.Geteuid(),
		SocketExists: fileExists,
		Sleep:        time.Sleep,
	}
	if configure != nil {
		configure(&runner)
	}
	code := runner.Run(args)
	return cliResult{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

type recordingExecutor struct {
	lookPath     map[string]string
	runResults   []CommandResult
	commands     [][]string
	attachedArgs []string
}

func (e *recordingExecutor) LookPath(name string, pathValue string) (string, error) {
	if path, ok := e.lookPath[name]; ok {
		return path, nil
	}
	return lookPath(name, pathValue)
}

func (e *recordingExecutor) Run(args []string, env map[string]string) CommandResult {
	e.commands = append(e.commands, append([]string{}, args...))
	if len(e.runResults) == 0 {
		return CommandResult{}
	}
	result := e.runResults[0]
	e.runResults = e.runResults[1:]
	return result
}

func (e *recordingExecutor) RunAttached(args []string, out io.Writer, errOut io.Writer, env map[string]string) int {
	e.commands = append(e.commands, append([]string{}, args...))
	e.attachedArgs = append([]string{}, args...)
	return 0
}
