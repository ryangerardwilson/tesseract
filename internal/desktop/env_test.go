package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stubOmarchy stands in for the omarchy CLI. It keeps the state the real
// commands keep under $HOME/.local/state/omarchy/current and logs every call,
// with the applying variable, to $STUB/omarchy.log.
const stubOmarchy = `#!/bin/bash
state="$HOME/.local/state/omarchy/current"
mkdir -p "$state"
echo "${TESSERACT_DESKTOP_APPLYING:-}|$*" >>"$STUB/omarchy.log"
[[ -e $XDG_RUNTIME_DIR/tesseract-desktop/applying ]] && echo "$*" >>"$STUB/locked.log"
# hooks runs the installed hooks of a type, as omarchy-hook does.
hooks() {
  local hook
  for hook in "$HOME/.config/omarchy/hooks/$1.d/"*; do
    [[ -f $hook ]] && bash "$hook" "$2"
  done
  return 0
}
fail="$STUB/fail-$1-$2"
if [[ -f $fail ]]; then cat "$fail"; exit 1; fi
case "$1 $2" in
"theme set")
  echo "$3" | tr '[:upper:]' '[:lower:]' | tr ' ' '-' >"$state/theme.name"
  [[ ! -f $STUB/theme-background ]] || ln -nsf "$STUB/theme-background" "$state/background"
  hooks theme-set "$3" ;;
"theme dir")
  if [[ -d $HOME/.config/omarchy/themes/$3 ]]; then echo "$HOME/.config/omarchy/themes/$3"; else echo "$STUB/omarchy-default/themes/$3"; fi ;;
"theme install")
  name=$(basename -- "$3" .git | sed -E 's/^omarchy-//; s/-theme$//')
  mkdir -p "$HOME/.config/omarchy/themes/$name"
  echo "$name" >"$state/theme.name"
  [[ ! -f $STUB/theme-background ]] || ln -nsf "$STUB/theme-background" "$state/background" ;;
"theme bg")
  [[ -f $4 ]] || { echo "File does not exist: $4" >&2; exit 1; }
  ln -nsf "$(realpath "$4")" "$state/background" ;;
"font current")
  cat "$STUB/font" 2>/dev/null ;;
"font list")
  cat "$STUB/fonts" 2>/dev/null ;;
"font set")
  grep -Fxqi -- "$3" "$STUB/fonts" 2>/dev/null || { echo "Font '$3' not found."; exit 1; }
  echo "$3" >"$STUB/font"
  hooks font-set "$3" ;;
"plugin list")
  cat "$STUB/plugins.json" 2>/dev/null || echo '[]' ;;
"plugin add")
  [[ ! -f $STUB/plugins-after-add.json ]] || cp "$STUB/plugins-after-add.json" "$STUB/plugins.json" ;;
"hook install")
  mkdir -p "$HOME/.config/omarchy/hooks/$3.d"
  cp -- "$4" "$HOME/.config/omarchy/hooks/$3.d/$(basename -- "$4")" ;;
esac
exit 0
`

// stubHyprctl reports a config error while tesseract.lua holds BROKEN.
const stubHyprctl = `#!/bin/bash
echo "${TESSERACT_DESKTOP_APPLYING:-}|$*" >>"$STUB/hyprctl.log"
if [[ $* == *configerrors* ]]; then
  if grep -q BROKEN "$HOME/.config/hypr/tesseract.lua" 2>/dev/null; then echo "tesseract.lua:1: BROKEN"; else printf '\n\n'; fi
fi
exit 0
`

// stubS3 keeps objects under $STUB/s3. $STUB/s3-get-error and
// $STUB/s3-put-error make get and put fail with their text.
const stubS3 = `#!/bin/bash
echo "$*" >>"$STUB/s3.log"
mkdir -p "$STUB/s3"
case "$1" in
get)
  if [[ -f $STUB/s3-get-error ]]; then cat "$STUB/s3-get-error"; exit 1; fi
  object="$STUB/s3/$(basename -- "$2")"
  [[ -f $object ]] || { echo "object not found"; exit 1; }
  cp -- "$object" "$3" ;;
put)
  if [[ -f $STUB/s3-put-error ]]; then cat "$STUB/s3-put-error"; exit 1; fi
  cp -- "$2" "$STUB/s3/$(basename -- "$3")" ;;
esac
exit 0
`

type testEnv struct {
	t       *testing.T
	home    string
	config  string
	runtime string
	stub    string
}

// newEnv points HOME, XDG_CONFIG_HOME, XDG_RUNTIME_DIR, and PATH into a
// temporary directory, with the stubs first on PATH.
func newEnv(t *testing.T) *testEnv {
	t.Helper()
	root := t.TempDir()
	env := &testEnv{
		t:       t,
		home:    filepath.Join(root, "home"),
		runtime: filepath.Join(root, "run"),
		stub:    filepath.Join(root, "stub"),
	}
	env.config = filepath.Join(env.home, ".config")
	bin := filepath.Join(root, "bin")
	for _, dir := range []string{env.config, env.runtime, env.stub, bin} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range map[string]string{"omarchy": stubOmarchy, "hyprctl": stubHyprctl, "s3": stubS3} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", env.home)
	t.Setenv("XDG_CONFIG_HOME", env.config)
	t.Setenv("XDG_RUNTIME_DIR", env.runtime)
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("STUB", env.stub)
	t.Setenv("SQLX_ROOT", "")
	t.Setenv("SQLX_RUNTIME", "")
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "test")
	os.Unsetenv(ApplyingEnv)
	return env
}

func (e *testEnv) write(path, text string) {
	e.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func (e *testEnv) read(path string) string {
	e.t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		e.t.Fatal(err)
	}
	return string(data)
}

// log is the stub's call log, one call per line.
func (e *testEnv) log(name string) []string {
	data, err := os.ReadFile(filepath.Join(e.stub, name+".log"))
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func (e *testEnv) dbPath() string {
	return filepath.Join(e.runtime, "tesseract-desktop", "tesseract-desktop.sqlite")
}

// liveLook seeds the state the Omarchy CLI reads for the live look.
func (e *testEnv) liveLook(theme, font, background string) {
	e.t.Helper()
	state := filepath.Join(e.home, ".local", "state", "omarchy", "current")
	e.write(filepath.Join(state, "theme.name"), theme+"\n")
	e.write(filepath.Join(e.stub, "font"), font+"\n")
	e.write(background, "image")
	_ = os.Remove(filepath.Join(state, "background"))
	if err := os.Symlink(background, filepath.Join(state, "background")); err != nil {
		e.t.Fatal(err)
	}
}

func (e *testEnv) run(argv ...string) (int, string, string) {
	e.t.Helper()
	var out, errOut strings.Builder
	code := Run(argv, &out, &errOut)
	return code, out.String(), errOut.String()
}

func (e *testEnv) mustRun(argv ...string) string {
	e.t.Helper()
	code, out, errOut := e.run(argv...)
	if code != 0 {
		e.t.Fatalf("%v exited %d\nstdout=%s\nstderr=%s", argv, code, out, errOut)
	}
	return out
}
