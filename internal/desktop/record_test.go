package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSnapshotDesktopRecordsTheLiveLook(t *testing.T) {
	env := newEnv(t)
	background := filepath.Join(env.home, "Pictures", "sky.png")
	env.liveLook("tokyo-night", "JetBrainsMono Nerd Font", background)

	env.mustRun("snapshot", "desktop")

	got := env.mustRun("list", "desktop")
	want := "setting\tbackground\t" + background + "\n" +
		"setting\tfont\tJetBrainsMono Nerd Font\n" +
		"setting\ttheme\ttokyo-night\n"
	if got != want {
		t.Fatalf("list desktop = %q, want %q", got, want)
	}
	if _, err := os.Stat(env.dbPath()); err != nil {
		t.Fatalf("record is not at %s: %v", env.dbPath(), err)
	}
	if _, err := os.Stat(filepath.Join(env.runtime, "tesseract", "tesseract.sqlite")); !os.IsNotExist(err) {
		t.Fatalf("desktop commands touched the session database: %v", err)
	}
	if !containsLine(env.log("s3"), "put "+env.dbPath()+" s3://backups/tesseract-desktop.sqlite") {
		t.Fatalf("record was not published: %q", env.log("s3"))
	}
	for _, line := range env.log("omarchy") {
		if !strings.HasPrefix(line, "1|") {
			t.Fatalf("omarchy ran without %s: %q", ApplyingEnv, line)
		}
	}
}

func TestEmptyRecordIsNotPublished(t *testing.T) {
	env := newEnv(t)

	if got := env.mustRun("list", "desktop"); got != "" {
		t.Fatalf("empty record listed %q", got)
	}
	for _, line := range env.log("s3") {
		if strings.HasPrefix(line, "put ") {
			t.Fatalf("empty record was published: %q", line)
		}
	}
}

func TestMissingRecordIsFetchedFromS3(t *testing.T) {
	env := newEnv(t)
	env.liveLook("nord", "Hack", filepath.Join(env.home, "bg.png"))
	env.mustRun("snapshot", "desktop")
	if err := os.Remove(env.dbPath()); err != nil {
		t.Fatal(err)
	}

	got := env.mustRun("list", "desktop")

	if !strings.Contains(got, "setting\ttheme\tnord\n") {
		t.Fatalf("record was not fetched from s3: %q", got)
	}
	if !containsLine(env.log("s3"), "get s3://backups/tesseract-desktop.sqlite "+env.dbPath()) {
		t.Fatalf("s3 get was not called: %q", env.log("s3"))
	}
}

func TestS3GetErrorFailsWithoutCreatingTheRecord(t *testing.T) {
	env := newEnv(t)
	env.write(filepath.Join(env.stub, "s3-get-error"), "connection refused\n")

	code, _, errOut := env.run("list", "desktop")

	if code == 0 || !strings.Contains(errOut, "connection refused") {
		t.Fatalf("code=%d stderr=%q, want a failed get", code, errOut)
	}
	if _, err := os.Stat(env.dbPath()); !os.IsNotExist(err) {
		t.Fatalf("a failed get created the record: %v", err)
	}
}

func TestFailedPutIsReportedAndKeepsTheLocalWrite(t *testing.T) {
	env := newEnv(t)
	env.liveLook("nord", "Hack", filepath.Join(env.home, "bg.png"))
	env.write(filepath.Join(env.stub, "s3-put-error"), "bucket is read-only\n")

	code, _, errOut := env.run("snapshot", "desktop")

	if code != 0 {
		t.Fatalf("a failed put failed the write: code=%d stderr=%q", code, errOut)
	}
	if !strings.Contains(errOut, "s3 put s3://backups/tesseract-desktop.sqlite: bucket is read-only") {
		t.Fatalf("failed put was not reported: %q", errOut)
	}
	if got := env.mustRun("list", "desktop"); !strings.Contains(got, "setting\ttheme\tnord\n") {
		t.Fatalf("local write was rolled back: %q", got)
	}
}

func TestSQLXRootSkipsS3(t *testing.T) {
	env := newEnv(t)
	root := filepath.Join(t.TempDir(), "sqlx")
	t.Setenv("SQLX_ROOT", root)
	env.liveLook("nord", "Hack", filepath.Join(env.home, "bg.png"))

	env.mustRun("snapshot", "desktop")

	if lines := env.log("s3"); len(lines) != 0 {
		t.Fatalf("SQLX_ROOT reached s3: %q", lines)
	}
	if _, err := os.Stat(filepath.Join(root, "data", "tesseract-desktop.sqlite")); err != nil {
		t.Fatalf("SQLX_ROOT was ignored: %v", err)
	}
}

func TestSnapshotDesktopNeedsEveryLiveValue(t *testing.T) {
	env := newEnv(t)
	env.liveLook("nord", "Hack", filepath.Join(env.home, "bg.png"))
	if err := os.Remove(filepath.Join(env.stub, "font")); err != nil {
		t.Fatal(err)
	}

	code, _, errOut := env.run("snapshot", "desktop")

	if code == 0 || !strings.Contains(errOut, "live font") {
		t.Fatalf("code=%d stderr=%q, want a missing font", code, errOut)
	}
	if _, err := os.Stat(env.dbPath()); !os.IsNotExist(err) {
		t.Fatalf("a failed snapshot opened the record: %v", err)
	}
}

func containsLine(lines []string, want string) bool {
	for _, line := range lines {
		if line == want {
			return true
		}
	}
	return false
}
