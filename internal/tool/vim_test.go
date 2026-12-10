package tool

import (
	"os"
	"strings"
	"testing"
)

func TestVimSnapshotAndApplyRestoresTheFiles(t *testing.T) {
	env := newEnv(t)
	env.write(".vimrc", "set nocompatible\n")
	env.write(".vimrc.d/10-core.vim", "set textwidth=79\n")

	if out := env.mustRun("vim", "snapshot"); !strings.Contains(out, "vim: 2 files\n") {
		t.Fatalf("snapshot: %q", out)
	}
	if err := os.Remove(env.path(".vimrc")); err != nil {
		t.Fatal(err)
	}
	env.write(".vimrc.d/10-core.vim", "set textwidth=0\n")

	out := env.mustRun("vim", "apply")
	if !strings.Contains(out, "vim: wrote "+env.path(".vimrc")+"\n") {
		t.Fatalf("apply: %q", out)
	}
	if got := env.read(".vimrc"); got != "set nocompatible\n" {
		t.Fatalf(".vimrc: %q", got)
	}
	if got := env.read(".vimrc.d/10-core.vim"); got != "set textwidth=79\n" {
		t.Fatalf("core: %q", got)
	}
	list := env.mustRun("vim", "list")
	if !strings.Contains(list, "vim\tfile\t.vimrc\n") || !strings.Contains(list, "vim\tfile\t.vimrc.d/10-core.vim\n") {
		t.Fatalf("list: %q", list)
	}
}

func TestVimApplyRefusesAnEmptyRecord(t *testing.T) {
	env := newEnv(t)
	code, _, errOut := env.run("vim", "apply")
	if code == 0 || !strings.Contains(errOut, "no record") {
		t.Fatalf("apply code %d err %q", code, errOut)
	}
}
