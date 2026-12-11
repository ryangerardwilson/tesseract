package tool

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stubS3 keeps objects under $STUB/s3 and logs each call. $STUB/s3-put-error
// makes put fail with its text.
const stubS3 = `#!/bin/bash
echo "$*" >>"$STUB/s3.log"
mkdir -p "$STUB/s3"
case "$1" in
get)
  object="$STUB/s3/$(basename -- "$2")"
  [[ -f $object ]] || { echo "object not found"; exit 1; }
  cp -- "$object" "$3" ;;
put)
  if [[ -f $STUB/s3-put-error ]]; then cat "$STUB/s3-put-error"; exit 1; fi
  cp -- "$2" "$STUB/s3/$(basename -- "$3")" ;;
esac
exit 0
`

// stubOmarchy fails the test run if anything calls it.
const stubOmarchy = `#!/bin/bash
echo "$*" >>"$STUB/omarchy.log"
exit 1
`

// The fixtures hold a decoy token or hash outside every owned key. No test
// may find it in the record or the output, or see it move.
const decoy = "decoy-token-0000"

const grokConfigFixture = `[cli]
default_model = "grok-4"

[ui]
vim_mode = true
max_thoughts_width = 120
theme = "terminal" # the TUI theme

[features]
terminal_theme = true

[mcp_servers.seedhi-baat]
command = "seedhi-baat"
env = { API_TOKEN = "decoy-token-0000" }

[plugins]
enabled = ["a", "b"]
`

const claudeSettingsFixture = `{
  "permissions": {
    "allow": ["Bash(ls:*)"]
  },
  "model": "opus",
  "hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "echo decoy-token-0000"}]}]},
  "tui": "fullscreen",
  "enabledPlugins": {"x@y": true},
  "theme": "dark"
}
`

// claudeKeysPath is the keybindings file install.sh installs from git. No
// tool command reads or writes it; the tests keep one in place to prove it.
const claudeKeysPath = ".claude/keybindings.json"

const claudeKeysFixture = `{
  "$schema": "https://www.schemastore.org/claude-code-keybindings.json",
  "$docs": "https://code.claude.com/docs/en/keybindings",
  "bindings": [
    {
      "context": "Global",
      "bindings": {
        "ctrl+q": "app:exit",
        "ctrl+o": null,
        "tab": "app:toggleTranscript"
      }
    },
    {
      "context": "Transcript",
      "bindings": {
        "space": "transcript:exit",
        "ctrl+k": "scroll:lineUp",
        "\n": "scroll:lineDown"
      }
    }
  ]
}
`

const codexConfigFixture = `theme = "mono-dark"
model = "gpt-5"
developer_instructions = """
[tui.keymap.pager]
theme = "inside a string"
"""

[model_providers.ZAI]
name = "zai"
experimental_bearer_token = "decoy-token-0000"

[tui]
notifications = true

[hooks.state."/x/hooks.json:pre_tool_use:0:0"]
trusted_hash = "decoy-token-0000"

[tui.keymap.global]
open_transcript = ["tab", "ctrl-i"]

[tui.keymap.composer]
queue = []

# pager keys
[tui.keymap.pager]
close_transcript = ["space", "tab"]
scroll_up = [
  "up", # arrow
  "k",
]

[mcp_servers.figma]
url = "https://example.invalid"
`

type testEnv struct {
	t       *testing.T
	home    string
	runtime string
	stub    string
}

// newEnv points HOME, XDG_RUNTIME_DIR, and PATH into a temporary directory,
// with the s3 and omarchy stubs first on PATH, and writes the fixtures.
func newEnv(t *testing.T) *testEnv {
	t.Helper()
	root := t.TempDir()
	env := &testEnv{
		t:       t,
		home:    filepath.Join(root, "home"),
		runtime: filepath.Join(root, "run"),
		stub:    filepath.Join(root, "stub"),
	}
	bin := filepath.Join(root, "bin")
	for _, dir := range []string{env.home, env.runtime, env.stub, bin} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range map[string]string{"s3": stubS3, "omarchy": stubOmarchy} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", env.home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(env.home, ".config"))
	t.Setenv("XDG_RUNTIME_DIR", env.runtime)
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("STUB", env.stub)
	t.Setenv("SQLX_ROOT", "")
	t.Setenv("SQLX_RUNTIME", "")
	env.write(grokConfig, grokConfigFixture)
	env.write(claudeSettings, claudeSettingsFixture)
	env.write(claudeKeysPath, claudeKeysFixture)
	env.write(codexConfig, codexConfigFixture)
	return env
}

func (e *testEnv) path(rel string) string {
	return filepath.Join(e.home, rel)
}

func (e *testEnv) write(rel, text string) {
	e.t.Helper()
	path := e.path(rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		e.t.Fatal(err)
	}
}

func (e *testEnv) read(rel string) string {
	e.t.Helper()
	data, err := os.ReadFile(e.path(rel))
	if err != nil {
		e.t.Fatal(err)
	}
	return string(data)
}

func (e *testEnv) dbPath() string {
	return filepath.Join(e.runtime, "tesseract-tools", "tesseract-tools.sqlite")
}

// log is the stub's call log, one call per line.
func (e *testEnv) log(name string) []string {
	data, err := os.ReadFile(filepath.Join(e.stub, name+".log"))
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func (e *testEnv) run(argv ...string) (int, string, string) {
	e.t.Helper()
	var out, errOut strings.Builder
	code := Run(argv, &out, &errOut)
	for _, text := range []string{out.String(), errOut.String()} {
		if strings.Contains(text, decoy) {
			e.t.Fatalf("%v printed the decoy:\n%s", argv, text)
		}
	}
	return code, out.String(), errOut.String()
}

func (e *testEnv) mustRun(argv ...string) string {
	e.t.Helper()
	code, out, errOut := e.run(argv...)
	if code != 0 {
		e.t.Fatalf("%v exited %d\nstdout=%s\nstderr=%s", argv, code, out, errOut)
	}
	return out
}

// noDecoyInRecord checks the sqlite file and the published object.
func (e *testEnv) noDecoyInRecord() {
	e.t.Helper()
	for _, path := range []string{e.dbPath(), filepath.Join(e.stub, "s3", "tesseract-tools.sqlite")} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if strings.Contains(string(data), decoy) {
			e.t.Fatalf("%s holds the decoy", path)
		}
	}
}

// decoyLines is the line number of each decoy line in a file.
func decoyLines(text string) []int {
	var at []int
	for i, line := range strings.Split(text, "\n") {
		if strings.Contains(line, decoy) {
			at = append(at, i)
		}
	}
	return at
}

func replaceOnce(t *testing.T, text, old, new string) string {
	t.Helper()
	if strings.Count(text, old) != 1 {
		t.Fatalf("fixture holds %q %d times", old, strings.Count(text, old))
	}
	return strings.Replace(text, old, new, 1)
}
