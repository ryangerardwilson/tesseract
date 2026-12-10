package tool

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ryangerardwilson/tesseract/internal/appdb"
)

// vimRoots are the editor config tesseract owns. View, undo, and swap files
// under .vim stay local.
var vimRoots = []string{
	".vimrc",
	".vimrc.d",
	".config/vim",
	".vim/ftplugin",
	".vim/after",
	".vim/colors",
	".vim/plugin",
	".vim/syntax",
}

// File is one tool_file row.
type File struct {
	Tool string `json:"tool"`
	Path string `json:"path"`
	Body string `json:"body"`
}

func vimCommand(action string, out io.Writer, errOut io.Writer) error {
	switch action {
	case "list":
		return listVim(out)
	case "snapshot":
		return snapshotVim(out, errOut)
	case "apply":
		return applyVim(out)
	}
	return usageError()
}

func listVim(out io.Writer) error {
	files, err := loadVim()
	if err != nil {
		return err
	}
	for _, file := range files {
		fmt.Fprintf(out, "vim\tfile\t%s\n", file.Path)
	}
	return nil
}

func snapshotVim(out io.Writer, errOut io.Writer) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	files, err := readVim(home)
	if err != nil {
		return err
	}
	statements := []string{"DELETE FROM tool_file WHERE tool = " + appdb.Quote("vim")}
	for _, path := range sortedFilePaths(files) {
		statements = append(statements, insertFileSQL(path, files[path]))
	}
	store, err := Open()
	if err != nil {
		return err
	}
	if err := store.write(statements, errOut); err != nil {
		return err
	}
	fmt.Fprintf(out, "vim: %d files\n", len(files))
	return nil
}

func applyVim(out io.Writer) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	files, err := loadVim()
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("vim has no record; run tesseract tool vim snapshot first")
	}
	for _, file := range files {
		if !vimPath(file.Path) {
			return fmt.Errorf("vim record has a path outside the editor files: %s", file.Path)
		}
		target := filepath.Join(home, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, []byte(file.Body), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(out, "vim: wrote %s\n", target)
	}
	return nil
}

func loadVim() ([]File, error) {
	store, err := Open()
	if err != nil {
		return nil, err
	}
	var files []File
	err = appdb.QueryJSON(store.path, "SELECT tool, path, body FROM tool_file WHERE tool = 'vim' ORDER BY path", &files)
	return files, err
}

func readVim(home string) (map[string]string, error) {
	files := map[string]string{}
	for _, root := range vimRoots {
		abs := filepath.Join(home, root)
		info, err := os.Lstat(abs)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if !info.IsDir() {
			body, err := os.ReadFile(abs)
			if err != nil {
				return nil, err
			}
			files[root] = string(body)
			continue
		}
		err = filepath.WalkDir(abs, func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
				return err
			}
			rel, err := filepath.Rel(home, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if !vimPath(rel) {
				return nil
			}
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			files[rel] = string(body)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

func vimPath(rel string) bool {
	rel = filepath.ToSlash(filepath.Clean(rel))
	if strings.HasPrefix(rel, "/") || strings.Contains(rel, "..") {
		return false
	}
	switch {
	case rel == ".vimrc":
		return true
	case rel == ".vimrc.d" || strings.HasPrefix(rel, ".vimrc.d/"):
		return true
	case strings.HasPrefix(rel, ".vim/ftplugin/") || strings.HasPrefix(rel, ".vim/after/") || strings.HasPrefix(rel, ".vim/colors/") || strings.HasPrefix(rel, ".vim/plugin/") || strings.HasPrefix(rel, ".vim/syntax/"):
		return true
	case rel == ".config/vim" || strings.HasPrefix(rel, ".config/vim/"):
		return true
	}
	return false
}

func insertFileSQL(path, body string) string {
	return "INSERT INTO tool_file (tool, path, body) VALUES (" + appdb.Quote("vim") + ", " + appdb.Quote(path) + ", " + appdb.Quote(body) + ")"
}

func sortedFilePaths(files map[string]string) []string {
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}
