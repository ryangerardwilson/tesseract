package app

import (
	"errors"
	"os"
	"path/filepath"
)

// The desk's names before it moved into tesseract. A missing database or
// board is filled from them once. Nothing under them is written or deleted,
// and the old s3 object stays where it is.
const (
	legacyDatabaseName = "rgw_slack_quickshell_plugin"
	legacyStateName    = "rgw-slack-quickshell-plugin"
)

// restoreFocus fills a missing desk database. A local database under the
// old name is copied and adopted as tesseract-slack. Otherwise nebula keep
// restores tesseract-slack, and when that backup is absent, the old backup,
// which is then published as tesseract-slack. It returns errNotFound when
// neither backup exists.
func restoreFocus(path string) error {
	gone, err := fileMissing(path)
	if err != nil || !gone {
		return err
	}
	if copied, err := copyLegacyFocus(path); err != nil || copied {
		return err
	}
	err = restoreObject(path, focusDatabaseName)
	if !errors.Is(err, errNotFound) {
		return err
	}
	// keep made an empty file for the absent backup. The old backup goes
	// in its place, and Restore leaves a present file alone.
	if info, err := os.Stat(path); err == nil && info.Size() > 0 {
		return errNotFound // another command already started on the fresh file
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := restoreObject(path, legacyDatabaseName); err != nil {
		return err
	}
	wakeBackup(path)
	return nil
}

// copyLegacyFocus copies a local database under the old name that holds
// desk rows into path and adopts the copy as tesseract-slack: keep uploads
// only a file it restored or was told to adopt. A failed adopt removes the
// copy so the next command tries again.
func copyLegacyFocus(path string) (bool, error) {
	old := dbFile(legacyDatabaseName)
	if !holdsFocus(old) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return false, err
	}
	tmp := path + ".legacy"
	_ = os.Remove(tmp)
	defer os.Remove(tmp)
	if err := sqliteExec(old, "VACUUM INTO "+sqlQuote(tmp)); err != nil {
		return false, err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return false, err
	}
	if err := os.Link(tmp, path); err != nil {
		if os.IsExist(err) {
			return true, nil // another command migrated it meanwhile
		}
		return false, err
	}
	if _, err := runKeep(markWait, "adopt", focusDatabaseName, path); err != nil && !errors.Is(err, errNoKeep) {
		_ = os.Remove(path)
		return false, err
	}
	return true, nil
}

// holdsFocus reports whether path is a desk database with at least one row.
func holdsFocus(path string) bool {
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return false
	}
	var rows []struct {
		N int `json:"n"`
	}
	query := "SELECT EXISTS (SELECT 1 FROM meta) OR EXISTS (SELECT 1 FROM focus_read) OR EXISTS (SELECT 1 FROM focus_team) AS n"
	if err := sqliteQueryJSON(path, query, &rows); err != nil {
		return false
	}
	return len(rows) == 1 && rows[0].N == 1
}

// copyLegacyBoard copies board.json from the old state directory into dir
// when dir has none. The board is a cache, so a failed copy is left for the
// next refresh to replace.
func copyLegacyBoard(dir string) {
	if _, err := os.Stat(boardPath(dir)); !os.IsNotExist(err) {
		return
	}
	raw, err := os.ReadFile(boardPath(filepath.Join(stateHome(), legacyStateName)))
	if err != nil {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	tmp := boardPath(dir) + ".legacy"
	defer os.Remove(tmp)
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return
	}
	// Link never replaces a board a refresh wrote meanwhile.
	_ = os.Link(tmp, boardPath(dir))
}
