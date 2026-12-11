package gitgate

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// repo is a worktree with src/a committed and origin/main at HEAD.
func repo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "main")
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "a"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-qm", "a")
	run(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	return dir
}

func TestCheckPassesACleanCommitOnMain(t *testing.T) {
	dir := repo(t)
	root, err := Check(filepath.Join(dir, "src"), ".")
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := filepath.EvalSymlinks(dir); root != want && root != dir {
		t.Fatalf("root = %q, want %q", root, dir)
	}
}

func TestCheckRefusesACopyWithoutGit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	if _, err := Check(dir, "."); err == nil || !strings.Contains(err.Error(), "not inside a git worktree") {
		t.Fatalf("err = %v", err)
	}
}

func TestCheckRefusesADirtyPath(t *testing.T) {
	dir := repo(t)
	if err := os.WriteFile(filepath.Join(dir, "src", "b"), []byte("b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(filepath.Join(dir, "src"), "."); err == nil || !strings.Contains(err.Error(), "uncommitted") {
		t.Fatalf("err = %v", err)
	}
	if _, err := Check(dir, "other"); err != nil {
		t.Fatalf("a change outside the paths refused: %v", err)
	}
}

func TestCheckRefusesACommitNotOnMain(t *testing.T) {
	dir := repo(t)
	run(t, dir, "commit", "-q", "--allow-empty", "-m", "ahead")
	if _, err := Check(dir, "src"); err == nil || !strings.Contains(err.Error(), "not on origin/main") {
		t.Fatalf("err = %v", err)
	}
	run(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	run(t, dir, "reset", "-q", "--hard", "HEAD~1")
	if _, err := Check(dir, "src"); err != nil {
		t.Fatalf("an ancestor of origin/main refused: %v", err)
	}
}

func TestCheckRefusesAMissingMainRef(t *testing.T) {
	dir := repo(t)
	run(t, dir, "update-ref", "-d", "refs/remotes/origin/main")
	if _, err := Check(dir, "src"); err == nil || !strings.Contains(err.Error(), "no origin/main") {
		t.Fatalf("err = %v", err)
	}
}
