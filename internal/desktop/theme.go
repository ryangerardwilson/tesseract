package desktop

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"github.com/ryangerardwilson/tesseract/internal/gitgate"
)

// themeName is the Omarchy theme tesseract ships.
const themeName = "tesseract"

// defaultThemeSource is the theme directory apply theme reads when argv
// names none: theme/ in the working directory, a tesseract checkout.
const defaultThemeSource = "theme"

// installedTheme is where install.sh copies theme/ and omarchy theme set
// reads it from.
func installedTheme() string {
	return filepath.Join(os.Getenv("HOME"), ".config", "omarchy", "themes", themeName)
}

// currentTheme is omarchy theme set's copy of the live theme, which
// Alacritty and the background read.
func currentTheme() string {
	return filepath.Join(omarchyState(), "theme")
}

// applyThemeDir writes every file of the theme directory src onto the
// installed theme and, while tesseract is the live theme, onto Omarchy's
// current copy. Files the destinations hold that src does not, such as the
// ones omarchy theme set generates, are left as they are. It does not run
// install.sh or omarchy theme set. A background on screen that is a file
// of the current copy is reloaded with background setInstant, since
// background set of the same path does nothing. src must sit in a git
// worktree whose HEAD is an ancestor of origin/main and whose copy of src is
// clean; a copied directory with no git metadata is refused.
func applyThemeDir(src string, out io.Writer, errOut io.Writer) error {
	files, err := themeFiles(src)
	if err != nil {
		return err
	}
	if _, err := gitgate.Check(src, "."); err != nil {
		return fmt.Errorf("apply theme: %w", err)
	}
	release, err := acquireLock()
	if err != nil {
		return err
	}
	defer release()
	dests := []string{installedTheme()}
	if live, err := liveTheme(); err == nil && live == themeName {
		dests = append(dests, currentTheme())
	} else {
		fmt.Fprintf(out, "the live theme is not %s; %s is left as it is\n", themeName, currentTheme())
	}
	for _, dest := range dests {
		changed, err := writeThemeFiles(src, dest, files)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "wrote %s (%d of %d files changed)\n", dest, changed, len(files))
	}
	if len(dests) < 2 {
		return nil
	}
	return reloadBackground(files, out, errOut)
}

// themeFiles are the regular files under src, relative to it, sorted. src
// must be a directory with a colors.toml. A symlink or any other kind of
// file is refused, and .git is skipped.
func themeFiles(src string) ([]string, error) {
	info, err := os.Stat(src)
	if err != nil {
		return nil, fmt.Errorf("theme directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("theme directory %s is not a directory", src)
	}
	if _, err := os.Stat(filepath.Join(src, "colors.toml")); err != nil {
		return nil, fmt.Errorf("%s is not a theme: %w", src, err)
	}
	var files []string
	err = filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		switch {
		case d.IsDir() && d.Name() == ".git":
			return filepath.SkipDir
		case d.IsDir():
			return nil
		case !d.Type().IsRegular():
			return fmt.Errorf("theme file %s is not a regular file", path)
		}
		files = append(files, rel)
		return nil
	})
	sort.Strings(files)
	return files, err
}

// writeThemeFiles writes each file onto dest with its mode, by a rename in
// its directory, and returns how many differed. A file whose bytes and mode
// already match is not rewritten, so a reader watching it sees no change.
func writeThemeFiles(src, dest string, files []string) (int, error) {
	changed := 0
	for _, rel := range files {
		from := filepath.Join(src, rel)
		info, err := os.Stat(from)
		if err != nil {
			return changed, err
		}
		body, err := os.ReadFile(from)
		if err != nil {
			return changed, err
		}
		to := filepath.Join(dest, rel)
		if sameThemeFile(to, body, info.Mode().Perm()) {
			continue
		}
		if err := replaceFile(to, body, info.Mode().Perm()); err != nil {
			return changed, err
		}
		changed++
	}
	return changed, nil
}

func sameThemeFile(path string, body []byte, perm fs.FileMode) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != perm {
		return false
	}
	have, err := os.ReadFile(path)
	return err == nil && bytes.Equal(have, body)
}

// replaceFile replaces path with body and perm by a rename in its
// directory, which it makes when it is missing.
func replaceFile(path string, body []byte, perm fs.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tesseract-theme-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(body)
	if err == nil {
		err = tmp.Chmod(perm)
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// reloadBackground reloads the background on screen when it is one of the
// theme's files in the current copy.
func reloadBackground(files []string, out io.Writer, errOut io.Writer) error {
	live, err := liveBackground()
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	current, err := filepath.EvalSymlinks(currentTheme())
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(current, live)
	if err != nil || !filepath.IsLocal(rel) || !slices.Contains(files, rel) {
		return nil
	}
	if err := runOmarchy(errOut, "shell", "background", "setInstant", live); err != nil {
		return err
	}
	fmt.Fprintf(out, "reloaded background %s\n", live)
	return nil
}
