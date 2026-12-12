package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// grokPath lays out a c3po shim, an Omarchy dispatcher, and an account
// wrapper ahead of a real grok, each logging to ran, and a fake tmux that
// logs every call. It returns the PATH, the shim, and the two logs.
func grokPath(t *testing.T) (path, shim, ran, tmuxLog string) {
	t.Helper()
	dir := t.TempDir()
	ran, tmuxLog = filepath.Join(dir, "ran"), filepath.Join(dir, "tmux.log")
	shims := filepath.Join(dir, "shims")
	dispatch := filepath.Join(dir, ".local", "state", "omarchy", "agent-accounts", "bin")
	wrappers := filepath.Join(dir, "wrappers")
	real := filepath.Join(dir, "real")
	files := map[string]string{
		filepath.Join(shims, "grok"):    "#!/bin/sh\n# c3po shim\necho shim >> " + ran + "\nexec tmux new-session -d -s grok\n",
		filepath.Join(dispatch, "grok"): "#!/bin/sh\necho dispatcher >> " + ran + "\nexec tmux new-session -d\n",
		filepath.Join(wrappers, "grok"): "#!/bin/sh\necho wrapper >> " + ran + "\nexec omarchy-agent-account-exec grok \"$@\"\n",
		filepath.Join(real, "grok"):     "#!/bin/sh\necho real >> " + ran + "\nprintf '%s\\n' '{\"dms\":[\"D1:1.0\"],\"tagged\":[],\"aware\":[]}'\n",
		filepath.Join(real, "tmux"):     "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + tmuxLog + "\n",
	}
	for file, body := range files {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return shims + ":" + dispatch + ":" + wrappers + ":" + real + ":/usr/bin:/bin", filepath.Join(shims, "grok"), ran, tmuxLog
}

// classifyWith runs classify with the configured grok and returns the
// classification and what ran.
func classifyWith(t *testing.T, grok, ran string) (classification, string, error) {
	t.Helper()
	_ = os.Remove(ran)
	deps := Deps{Grok: grok, StateDir: t.TempDir()}
	class, err := classify(context.Background(), deps, account{Preset: "1", Name: "default"}, "U1", nil)
	b, _ := os.ReadFile(ran)
	return class, string(b), err
}

// The classifier runs the real grok past a c3po shim, a dispatcher, and an
// account wrapper earlier on PATH, and takes its JSON from stdout. None of
// those runs, so no tmux session is made.
func TestClassifyRunsTheRealGrokPastTheShims(t *testing.T) {
	path, _, ran, tmuxLog := grokPath(t)
	t.Setenv("PATH", path)
	class, got, err := classifyWith(t, "grok", ran)
	if err != nil || got != "real\n" || len(class.DMs) != 1 || class.DMs[0] != "D1:1.0" {
		t.Fatalf("class %+v, ran %q, %v", class, got, err)
	}
	if _, err := os.Stat(tmuxLog); !os.IsNotExist(err) {
		t.Fatal("a tmux command ran")
	}
}

// A configured path to a shim is skipped and grok is looked up on PATH; a
// configured real program is used as given; with no real grok left the
// refresh fails and runs nothing.
func TestAConfiguredGrokPathIsCheckedToo(t *testing.T) {
	path, shim, ran, tmuxLog := grokPath(t)
	t.Setenv("PATH", path)
	if _, got, err := classifyWith(t, shim, ran); err != nil || got != "real\n" {
		t.Fatalf("a shim path: ran %q, %v", got, err)
	}
	own := filepath.Join(t.TempDir(), "my-grok")
	if err := os.WriteFile(own, []byte("#!/bin/sh\necho own >> "+ran+"\necho '{}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, got, err := classifyWith(t, own, ran); err != nil || got != "own\n" {
		t.Fatalf("a real path: ran %q, %v", got, err)
	}
	t.Setenv("PATH", filepath.Dir(shim))
	if _, got, err := classifyWith(t, "grok", ran); err == nil || got != "" {
		t.Fatalf("only a shim on PATH: ran %q, %v", got, err)
	}
	if _, err := os.Stat(tmuxLog); !os.IsNotExist(err) {
		t.Fatal("a tmux command ran")
	}
}
