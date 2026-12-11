package tesseract_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// releaseRepo is a checkout of push_release_upgrade.sh whose origin, a
// GitHub URL, resolves to a local bare repository holding main.
func releaseRepo(t *testing.T) (work, bare string, env []string) {
	t.Helper()
	root := t.TempDir()
	bare = filepath.Join(root, "remote.git")
	work = filepath.Join(root, "work")
	bin := filepath.Join(root, "bin")
	for _, dir := range []string{work, bin} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeExecutable(t, filepath.Join(bin, "go"), "#!/usr/bin/env bash\necho fake go \"$@\"\nexit 1\n")
	writeExecutable(t, filepath.Join(bin, "gh"), "#!/usr/bin/env bash\necho fake gh \"$@\"\nexit 1\n")
	env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
		"PATH="+bin+":/usr/bin:/bin")
	script, err := os.ReadFile("push_release_upgrade.sh")
	if err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(work, "push_release_upgrade.sh"), string(script))
	url := "https://github.com/example/tesseract.git"
	for _, args := range [][]string{
		{"init", "-q", "--bare", bare},
		{"-C", work, "init", "-q", "-b", "main"},
		{"-C", work, "remote", "add", "origin", url},
		{"-C", work, "config", "url." + bare + ".insteadOf", url},
		{"-C", work, "add", "-A"},
		{"-C", work, "commit", "-qm", "release script"},
		{"-C", work, "push", "-q", "origin", "main"},
	} {
		gitIn(t, env, args...)
	}
	return work, bare, env
}

func gitIn(t *testing.T, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func runRelease(t *testing.T, work string, env []string) (string, error) {
	t.Helper()
	cmd := exec.Command("/usr/bin/bash", filepath.Join(work, "push_release_upgrade.sh"))
	cmd.Dir = work
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestReleaseRefusesACommitThatIsNotOriginMain(t *testing.T) {
	work, bare, env := releaseRepo(t)
	gitIn(t, env, "-C", work, "checkout", "-q", "-b", "task")
	gitIn(t, env, "-C", work, "commit", "-q", "--allow-empty", "-m", "task work")

	out, err := runRelease(t, work, env)

	if err == nil || !strings.Contains(out, "is not origin/main") {
		t.Fatalf("err = %v\n%s", err, out)
	}
	if strings.Contains(out, "Running tests") {
		t.Fatalf("a task branch went on to release:\n%s", out)
	}
	if tags := gitIn(t, env, "--git-dir", bare, "tag"); tags != "" {
		t.Fatalf("tags were pushed: %q", tags)
	}
}

func TestReleaseRefusesADirtyTree(t *testing.T) {
	work, _, env := releaseRepo(t)
	if err := os.WriteFile(filepath.Join(work, "extra"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := runRelease(t, work, env)

	if err == nil || !strings.Contains(out, "untracked files") {
		t.Fatalf("err = %v\n%s", err, out)
	}
}

func TestReleaseGoesOnFromOriginMain(t *testing.T) {
	work, bare, env := releaseRepo(t)

	out, err := runRelease(t, work, env)

	if err == nil || !strings.Contains(out, "Running tests...") || !strings.Contains(out, "fake go test ./...") {
		t.Fatalf("origin/main did not pass the gate: %v\n%s", err, out)
	}
	if tags := gitIn(t, env, "--git-dir", bare, "tag"); tags != "" {
		t.Fatalf("tags were pushed: %q", tags)
	}
}
