//go:build linux && (amd64 || arm64)

package tool

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

// Landlock from linux/landlock.h. The syscall numbers are the same on amd64
// and arm64.
const (
	sysLandlockCreateRuleset     = 444
	sysLandlockAddRule           = 445
	sysLandlockRestrictSelf      = 446
	landlockCreateRulesetVersion = 1
	landlockRulePathBeneath      = 1
	prSetNoNewPrivs              = 38

	// landlockWrite is every ABI 1 right that changes a file or a directory:
	// write, remove, and make of each node type.
	landlockWrite    = 1<<1 | 1<<4 | 1<<5 | 1<<6 | 1<<7 | 1<<8 | 1<<9 | 1<<10 | 1<<11 | 1<<12
	landlockTruncate = 1 << 14

	// sandboxWritable names the one directory the sandboxed helper may write.
	sandboxWritable = "TESSERACT_TOOL_SANDBOX_WRITABLE"
)

// agentSettings is every file tesseract tool writes.
var agentSettings = []string{grokConfig, grokPager, claudeSettings, claudeKeys, codexConfig}

// The harness holds the agent settings files read-only inside a sandbox and
// tesseract tool writes them from outside. A Landlock sandbox stays open in a
// child process while the operator runs set and apply.
func TestOperatorWritesSettingsWhileASandboxHoldsThemReadOnly(t *testing.T) {
	if _, err := landlockABI(); err != nil {
		t.Skipf("Landlock is not available: %v", err)
	}
	env := newEnv(t)
	env.mustRun("snapshot")
	stdout, stdin, wait := startSandboxedAgent(t, env.runtime)

	if want := "claude: wrote " + env.path(claudeSettings) + "\n"; env.mustRun("set", "claude", "theme", "light") != want {
		t.Fatalf("set claude theme did not write %s", claudeSettings)
	}
	light := replaceOnce(t, claudeSettingsFixture, `"theme": "dark"`, `"theme": "light"`)
	if got := env.read(claudeSettings); got != light {
		t.Fatalf("settings.json after set:\n%s\nwant:\n%s", got, light)
	}
	env.write(claudeSettings, claudeSettingsFixture)
	env.mustRun("apply", "claude")
	if got := env.read(claudeSettings); got != light {
		t.Fatalf("settings.json after apply claude:\n%s\nwant:\n%s", got, light)
	}
	env.write(codexConfig, replaceOnce(t, codexConfigFixture, `theme = "mono-dark"`, `theme = "drifted"`))
	if want := "codex: wrote " + env.path(codexConfig) + "\n"; env.mustRun("apply", "codex") != want {
		t.Fatalf("apply codex did not write %s", codexConfig)
	}
	if got := env.read(codexConfig); got != codexConfigFixture {
		t.Fatalf("config.toml after apply codex:\n%s\nwant:\n%s", got, codexConfigFixture)
	}

	stdin.Close()
	rest, _ := io.ReadAll(stdout)
	if err := wait(); err != nil {
		t.Fatalf("sandboxed agent: %v\n%s", err, rest)
	}
}

// startSandboxedAgent runs TestSandboxedAgentCannotWriteSettings in a child
// and returns once its writes have failed. The sandbox stays open until stdin
// is closed.
func startSandboxedAgent(t *testing.T, writable string) (io.Reader, io.WriteCloser, func() error) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, "-test.run=^TestSandboxedAgentCannotWriteSettings$")
	cmd.Env = append(os.Environ(), sandboxWritable+"="+writable)
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	reader := bufio.NewReader(stdout)
	var seen strings.Builder
	for {
		line, err := reader.ReadString('\n')
		seen.WriteString(line)
		if line == "held\n" {
			return reader, stdin, cmd.Wait
		}
		if err != nil {
			_ = cmd.Wait()
			t.Fatalf("sandboxed agent stopped before its writes failed:\n%s", seen.String())
		}
	}
}

// TestSandboxedAgentCannotWriteSettings is the agent inside the sandbox. It
// runs only as the child the operator test starts.
func TestSandboxedAgentCannotWriteSettings(t *testing.T) {
	writable := os.Getenv(sandboxWritable)
	if writable == "" {
		t.Skip("runs inside the sandbox TestOperatorWritesSettingsWhileASandboxHoldsThemReadOnly starts")
	}
	// Landlock confines the calling thread. The thread stays locked, so the
	// writes below run on it and it is never handed to another goroutine.
	runtime.LockOSThread()
	if err := restrictWrites(writable); err != nil {
		t.Fatalf("enter the sandbox: %v", err)
	}
	if err := os.WriteFile(filepath.Join(writable, "scratch"), []byte("ok\n"), 0o600); err != nil {
		t.Fatalf("the writable directory refused a write: %v", err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range agentSettings {
		path := filepath.Join(home, rel)
		before, beforeErr := os.ReadFile(path)
		direct := os.WriteFile(path, []byte("{}\n"), 0o600)
		replaced := writeFile(path, []byte("{}\n"))
		for _, err := range []error{direct, replaced} {
			if !errors.Is(err, fs.ErrPermission) {
				t.Errorf("write %s inside the sandbox: %v, want permission denied", rel, err)
			}
		}
		after, afterErr := os.ReadFile(path)
		if string(after) != string(before) || (beforeErr == nil) != (afterErr == nil) {
			t.Errorf("%s changed inside the sandbox", rel)
		}
	}
	if t.Failed() {
		return
	}
	fmt.Println("held")
	_, _ = io.Copy(io.Discard, os.Stdin)
}

func landlockABI() (int, error) {
	abi, _, errno := syscall.Syscall(sysLandlockCreateRuleset, 0, 0, landlockCreateRulesetVersion)
	if errno != 0 {
		return 0, errno
	}
	return int(abi), nil
}

// restrictWrites confines the calling thread so that it writes only beneath
// writable. Reads stay open everywhere.
func restrictWrites(writable string) error {
	abi, err := landlockABI()
	if err != nil {
		return err
	}
	handled := uint64(landlockWrite)
	if abi >= 3 {
		handled |= landlockTruncate
	}
	attr := struct{ handledAccessFS uint64 }{handled}
	ruleset, _, errno := syscall.Syscall(sysLandlockCreateRuleset, uintptr(unsafe.Pointer(&attr)), unsafe.Sizeof(attr), 0)
	if errno != 0 {
		return fmt.Errorf("landlock_create_ruleset: %w", errno)
	}
	defer syscall.Close(int(ruleset))
	dir, err := os.Open(writable)
	if err != nil {
		return err
	}
	defer dir.Close()
	// struct landlock_path_beneath_attr is packed: a u64 and an s32.
	rule := struct {
		allowedAccess uint64
		parentFD      int32
	}{handled, int32(dir.Fd())}
	if _, _, errno := syscall.Syscall(sysLandlockAddRule, ruleset, landlockRulePathBeneath, uintptr(unsafe.Pointer(&rule))); errno != 0 {
		return fmt.Errorf("landlock_add_rule: %w", errno)
	}
	if _, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, prSetNoNewPrivs, 1, 0); errno != 0 {
		return fmt.Errorf("prctl(PR_SET_NO_NEW_PRIVS): %w", errno)
	}
	if _, _, errno := syscall.Syscall(sysLandlockRestrictSelf, ruleset, 0, 0); errno != 0 {
		return fmt.Errorf("landlock_restrict_self: %w", errno)
	}
	return nil
}
