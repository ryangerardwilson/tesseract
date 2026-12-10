package appdb

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const model = "model note\n  id integer primary key\n  body text not null\n"

// stubS3 answers get with $S3_GET and exit 1 when it is set, and put with
// $S3_PUT and exit 1 when it is set.
const stubS3 = `#!/bin/bash
echo "$*" >>"$S3_LOG"
case "$1" in
get) [[ -z $S3_GET ]] || { echo "$S3_GET"; exit 1; } ;;
put) [[ -z $S3_PUT ]] || { echo "$S3_PUT"; exit 1; } ;;
esac
exit 0
`

func stubPath(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "s3"), []byte(stubS3), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	t.Setenv("S3_LOG", filepath.Join(dir, "s3.log"))
	t.Setenv("SQLX_ROOT", "")
	t.Setenv("SQLX_RUNTIME", "")
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	return filepath.Join(dir, "s3.log")
}

func TestPrepareCreatesAFreshFileWhenS3HasNone(t *testing.T) {
	stubPath(t)
	t.Setenv("S3_GET", "object not found")
	path := File("demo")

	if err := Prepare(path, "demo", model); err != nil {
		t.Fatal(err)
	}
	if err := Exec(path, "INSERT INTO note (body) VALUES ('kept')"); err != nil {
		t.Fatal(err)
	}
}

func TestPrepareStopsBeforeCreatingAFileOnAnotherGetError(t *testing.T) {
	stubPath(t)
	t.Setenv("S3_GET", "connection refused")
	path := File("demo")

	err := Prepare(path, "demo", model)

	if err == nil || !strings.Contains(err.Error(), "s3 get s3://backups/demo.sqlite: connection refused") {
		t.Fatalf("Prepare error = %v", err)
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Fatalf("a failed get created %s: %v", path, statErr)
	}
}

func TestPublishObjectReturnsAFailedPut(t *testing.T) {
	stubPath(t)
	t.Setenv("S3_PUT", "access denied")
	path := filepath.Join(t.TempDir(), "demo.sqlite")

	err := PublishObject(path, "demo")

	if err == nil || err.Error() != "s3 put s3://backups/demo.sqlite: access denied" {
		t.Fatalf("PublishObject error = %v", err)
	}
}

func TestSQLXRootSkipsS3(t *testing.T) {
	log := stubPath(t)
	root := t.TempDir()
	t.Setenv("SQLX_ROOT", root)
	path := File("demo")

	if err := Prepare(path, "demo", model); err != nil {
		t.Fatal(err)
	}
	if err := PublishObject(path, "demo"); err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(root, "data", "demo.sqlite") {
		t.Fatalf("File = %s", path)
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Fatalf("SQLX_ROOT reached s3: %v", err)
	}
}

func TestPublishExistingSkipsMissingFilesAndStopsAtAFailedPut(t *testing.T) {
	log := stubPath(t)
	for _, name := range []string{"one", "two"} {
		path := File(name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	copied, err := PublishExisting("one", "missing", "two")
	if err != nil || strings.Join(copied, ",") != "one,two" {
		t.Fatalf("PublishExisting = %q, %v", copied, err)
	}
	if data, _ := os.ReadFile(log); strings.Contains(string(data), "missing") {
		t.Fatalf("a missing file was put: %s", data)
	}

	t.Setenv("S3_PUT", "access denied")
	copied, err = PublishExisting("one", "two")
	if err == nil || len(copied) != 0 {
		t.Fatalf("PublishExisting after a failed put = %q, %v", copied, err)
	}
}
