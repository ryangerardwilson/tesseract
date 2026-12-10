package reboot

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

const keptJSON = `[{"name":"c3po","state":"ok"},{"name":"crusade","state":"ok"}]`

// fake records every command and answers from replies, keyed by the joined
// command line. A missing reply succeeds with no output.
type fake struct {
	snapshotErr error
	replies     map[string]reply
	calls       []string
}

type reply struct {
	text string
	err  error
}

func (f *fake) system() System {
	return System{
		Snapshot: func() ([]string, error) {
			f.calls = append(f.calls, "snapshot")
			if f.snapshotErr != nil {
				return nil, f.snapshotErr
			}
			return []string{"tesseract"}, nil
		},
		Command: func(name string, args ...string) (string, error) {
			line := strings.Join(append([]string{name}, args...), " ")
			f.calls = append(f.calls, line)
			r := f.replies[line]
			return r.text, r.err
		},
	}
}

func run(f *fake) (int, string, string) {
	var out, errOut bytes.Buffer
	code := Run(f.system(), &out, &errOut)
	return code, out.String(), errOut.String()
}

func rebooted(f *fake) bool {
	for _, call := range f.calls {
		if call == "sync" || strings.HasPrefix(call, "systemctl") {
			return true
		}
	}
	return false
}

func TestSnapshotFailureDoesNotReboot(t *testing.T) {
	f := &fake{snapshotErr: errors.New("s3 put s3://backups/tesseract.sqlite: offline")}
	code, _, errOut := run(f)
	if code == 0 {
		t.Fatal("exit 0 after a failed snapshot")
	}
	if len(f.calls) != 1 || rebooted(f) {
		t.Fatalf("calls after a failed snapshot: %q", f.calls)
	}
	if !strings.Contains(errOut, "session snapshot") || !strings.Contains(errOut, "not rebooting") {
		t.Fatalf("stderr = %q", errOut)
	}
}

func TestLaggingKeepNameDoesNotReboot(t *testing.T) {
	f := &fake{replies: map[string]reply{
		"nebula keep flush --timeout " + FlushTimeout: {text: "nlp still unkept\n", err: errors.New("exit status 1")},
		"nebula keep status --json":                   {text: `[{"name":"c3po","state":"ok"},{"name":"nlp","state":"waiting"}]`},
	}}
	code, out, errOut := run(f)
	if code == 0 || rebooted(f) {
		t.Fatalf("code %d, calls %q", code, f.calls)
	}
	if !strings.Contains(errOut, "nlp") || strings.Contains(errOut, "c3po") {
		t.Fatalf("stderr should name only the lagging database: %q", errOut)
	}
	if out != "" {
		t.Fatalf("stdout = %q, want nothing saved reported", out)
	}
}

func TestFailedSweepDoesNotReboot(t *testing.T) {
	f := &fake{replies: map[string]reply{
		"nebula keep sweep": {text: "keep dir unreadable", err: errors.New("exit status 1")},
	}}
	code, _, errOut := run(f)
	if code == 0 || rebooted(f) || !strings.Contains(errOut, "keep dir unreadable") {
		t.Fatalf("code %d, calls %q, stderr %q", code, f.calls, errOut)
	}
}

func TestFailedFlushDoesNotRebootEvenWhenStatusIsOK(t *testing.T) {
	f := &fake{replies: map[string]reply{
		"nebula keep flush --timeout " + FlushTimeout: {text: "lock failed", err: errors.New("exit status 1")},
		"nebula keep status --json":                   {text: keptJSON},
	}}
	code, _, errOut := run(f)
	if code == 0 || rebooted(f) || !strings.Contains(errOut, "lock failed") {
		t.Fatalf("code %d, calls %q, stderr %q", code, f.calls, errOut)
	}
}

func TestCleanSaveSyncsThenReboots(t *testing.T) {
	f := &fake{replies: map[string]reply{
		"nebula keep status --json": {text: keptJSON},
	}}
	code, out, errOut := run(f)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	want := []string{
		"snapshot",
		"nebula keep sweep",
		"nebula keep flush --timeout " + FlushTimeout,
		"nebula keep status --json",
		"sync",
		"systemctl reboot",
	}
	if strings.Join(f.calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls = %q, want %q", f.calls, want)
	}
	if out != "tesseract reboot: saved session snapshot, uploaded tesseract, kept c3po, crusade\n" {
		t.Fatalf("stdout = %q", out)
	}
}

func TestRefusedRebootExitsNonZero(t *testing.T) {
	f := &fake{replies: map[string]reply{
		"nebula keep status --json": {text: keptJSON},
		"systemctl reboot":          {text: "Access denied", err: errors.New("exit status 1")},
	}}
	code, _, errOut := run(f)
	if code == 0 {
		t.Fatal("exit 0 after systemctl reboot was refused")
	}
	if !strings.Contains(errOut, "refused: Access denied") {
		t.Fatalf("stderr = %q", errOut)
	}
}
