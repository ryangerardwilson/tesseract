// Package gitgate decides whether a source tree may be installed. A whole
// file tesseract owns is installed only from a git worktree whose HEAD is an
// ancestor of origin/main and whose source paths are clean. A copied tree
// with no git metadata is refused.
package gitgate

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// Main is the ref every installed commit must be an ancestor of.
const Main = "origin/main"

// Root is the top of the git worktree that holds dir.
func Root(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	out, err := git(abs, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("%s is not inside a git worktree; a copied tree is refused", abs)
	}
	return out, nil
}

// Check refuses dir unless it is inside a git worktree, paths, relative to
// dir, have no uncommitted or untracked change, and HEAD is an ancestor of
// origin/main. It returns the worktree root.
func Check(dir string, paths ...string) (string, error) {
	root, err := Root(dir)
	if err != nil {
		return "", err
	}
	abs, _ := filepath.Abs(dir)
	status, err := git(abs, append([]string{"status", "--porcelain", "--untracked-files=all", "--"}, paths...)...)
	if err != nil {
		return "", err
	}
	if status != "" {
		return "", fmt.Errorf("%s has uncommitted changes; commit them and land them on %s first:\n%s", abs, Main, status)
	}
	if err := OnMain(root, "HEAD"); err != nil {
		return "", err
	}
	return root, nil
}

// OnMain refuses a commit that origin/main does not contain.
func OnMain(root, commit string) error {
	if _, err := git(root, "rev-parse", "--verify", "--quiet", Main+"^{commit}"); err != nil {
		return fmt.Errorf("%s has no %s ref", root, Main)
	}
	cmd := exec.Command("git", "-C", root, "merge-base", "--is-ancestor", commit, Main)
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return fmt.Errorf("%s in %s is not on %s; land it on main first", commit, root, Main)
	}
	return fmt.Errorf("git merge-base %s %s: %w", commit, Main, err)
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(exit.Stderr)))
		}
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimRight(string(out), "\n"), nil
}
