package tool

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSnapshotReadsOnlyTheOwnedKeys(t *testing.T) {
	env := newEnv(t)

	out := env.mustRun("snapshot")

	if want := "grok: 3 settings, 0 bindings\nclaude: 2 settings, 6 bindings\ncodex: 1 settings, 4 bindings\n"; out != want {
		t.Fatalf("snapshot printed %q, want %q", out, want)
	}
	got := strings.Split(strings.TrimSpace(env.mustRun("list")), "\n")
	want := []string{
		"grok\tsetting\tterminal_theme\ttrue",
		"grok\tsetting\ttheme\tterminal",
		"grok\tsetting\tvim_mode\ttrue",
		"claude\tsetting\ttheme\tdark",
		"claude\tsetting\ttui\tfullscreen",
		"claude\tbind\tGlobal\tctrl+q\tapp:exit",
		"claude\tbind\tGlobal\tctrl+o\tnull",
		"claude\tbind\tGlobal\ttab\tapp:toggleTranscript",
		"claude\tbind\tTranscript\tspace\ttranscript:exit",
		"claude\tbind\tTranscript\tctrl+k\tscroll:lineUp",
		"claude\tbind\tTranscript\t\"\\n\"\tscroll:lineDown",
		"codex\tsetting\ttheme\tmono-dark",
		"codex\tbind\tglobal\topen_transcript\ttab,ctrl-i",
		"codex\tbind\tcomposer\tqueue\t",
		"codex\tbind\tpager\tclose_transcript\tspace,tab",
		"codex\tbind\tpager\tscroll_up\tup,k",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("list:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	env.noDecoyInRecord()
	if _, err := os.Stat(filepath.Join(env.runtime, "tesseract-desktop")); !os.IsNotExist(err) {
		t.Fatalf("snapshot touched the desktop record: %v", err)
	}
	if calls := env.log("omarchy"); calls != nil {
		t.Fatalf("snapshot ran omarchy: %v", calls)
	}
}

func TestApplyAfterSnapshotKeepsEveryByte(t *testing.T) {
	env := newEnv(t)
	env.mustRun("snapshot")

	out := env.mustRun("apply")

	if want := "grok: up to date\nclaude: up to date\ncodex: up to date\n"; out != want {
		t.Fatalf("apply printed %q, want %q", out, want)
	}
	for rel, want := range map[string]string{grokConfig: grokConfigFixture, claudeSettings: claudeSettingsFixture, claudeKeys: claudeKeysFixture, codexConfig: codexConfigFixture} {
		if got := env.read(rel); got != want {
			t.Errorf("%s changed:\n%s", rel, got)
		}
	}
}

func TestSetGrokVimChangesOnlyThatLine(t *testing.T) {
	env := newEnv(t)

	out := env.mustRun("set", "grok", "vim", "off")

	if want := "grok: wrote " + env.path(grokConfig) + "\n"; out != want {
		t.Fatalf("set printed %q, want %q", out, want)
	}
	if got, want := env.read(grokConfig), replaceOnce(t, grokConfigFixture, "vim_mode = true\n", "vim_mode = false\n"); got != want {
		t.Fatalf("config.toml:\n%s\nwant:\n%s", got, want)
	}
	if _, err := os.Stat(env.path(grokPager)); !os.IsNotExist(err) {
		t.Fatalf("set vim created pager.toml: %v", err)
	}
	if info, _ := os.Stat(env.path(grokConfig)); info.Mode().Perm() != 0o600 {
		t.Fatalf("config.toml mode is %v, want 0600", info.Mode().Perm())
	}
	env.noDecoyInRecord()
}

func TestSetGrokVimKeepsUnifiedChannelTable(t *testing.T) {
	env := newEnv(t)
	const unified = `[cli]
channel = "unified"
installer = "internal"

[ui]
vim_mode = true
max_thoughts_width = 120
theme = "terminal"

[features]
terminal_theme = true

[cli.channels.unified]
binary = "agent-host"
sources = [
    { url = "https://x.ai/cli/unified", auth = "anonymous" },
    { url = "https://storage.googleapis.com/grok-build-public-artifacts/cli/unified", auth = "anonymous" },
]
`
	env.write(grokConfig, unified)

	env.mustRun("set", "grok", "vim", "off")

	want := strings.Replace(unified, "vim_mode = true\n", "vim_mode = false\n", 1)
	if got := env.read(grokConfig); got != want {
		t.Fatalf("config.toml:\n%s\nwant:\n%s", got, want)
	}
}

func TestSetGrokThemeKeepsTheLineComment(t *testing.T) {
	env := newEnv(t)

	env.mustRun("set", "grok", "theme", "tokyo")

	want := replaceOnce(t, grokConfigFixture, `theme = "terminal" # the TUI theme`, `theme = "tokyo" # the TUI theme`)
	if got := env.read(grokConfig); got != want {
		t.Fatalf("config.toml:\n%s\nwant:\n%s", got, want)
	}
}

func TestSetGrokPromptBackgroundCreatesThePagerFile(t *testing.T) {
	env := newEnv(t)

	env.mustRun("set", "grok", "prompt-bg", "#101010")

	if got, want := env.read(grokPager), "[scrollback.blocks.prompt]\nbg = \"#101010\"\n"; got != want {
		t.Fatalf("pager.toml = %q, want %q", got, want)
	}
	if got := env.read(grokConfig); got != grokConfigFixture {
		t.Fatalf("config.toml changed:\n%s", got)
	}
}

func TestSetGrokPromptBackgroundKeepsTheRestOfThePagerFile(t *testing.T) {
	env := newEnv(t)
	pager := "[scrollback]\nwrap = true\n\n[scrollback.blocks.prompt]\nbg = \"none\"\nfg = \"red\"\n"
	env.write(grokPager, pager)

	env.mustRun("set", "grok", "prompt-bg", "#202020")

	if got, want := env.read(grokPager), replaceOnce(t, pager, `bg = "none"`, `bg = "#202020"`); got != want {
		t.Fatalf("pager.toml = %q, want %q", got, want)
	}
}

func TestSetClaudeThemeKeepsTheOtherKeysAndTheirOrder(t *testing.T) {
	env := newEnv(t)

	env.mustRun("set", "claude", "theme", "light")

	if got, want := env.read(claudeSettings), replaceOnce(t, claudeSettingsFixture, `"theme": "dark"`, `"theme": "light"`); got != want {
		t.Fatalf("settings.json:\n%s\nwant:\n%s", got, want)
	}
	if got := env.read(claudeKeys); got != claudeKeysFixture {
		t.Fatalf("keybindings.json changed:\n%s", got)
	}
}

func TestSetClaudeTUIAddsAMissingKeyAtTheEnd(t *testing.T) {
	env := newEnv(t)
	settings := replaceOnce(t, claudeSettingsFixture, "  \"tui\": \"fullscreen\",\n", "")
	env.write(claudeSettings, settings)

	env.mustRun("set", "claude", "tui", "default")

	want := replaceOnce(t, settings, "  \"theme\": \"dark\"\n}", "  \"theme\": \"dark\",\n  \"tui\": \"default\"\n}")
	if got := env.read(claudeSettings); got != want {
		t.Fatalf("settings.json:\n%s\nwant:\n%s", got, want)
	}
}

func TestBindClaudeAppendsTheChordAndKeepsTheOrder(t *testing.T) {
	env := newEnv(t)

	env.mustRun("bind", "claude", "Global", "ctrl+t", "app:toggleTodos")
	env.mustRun("bind", "claude", "Global", "ctrl+q", "null")

	want := replaceOnce(t, claudeKeysFixture, `"tab": "app:toggleTranscript"`, "\"tab\": \"app:toggleTranscript\",\n        \"ctrl+t\": \"app:toggleTodos\"")
	want = replaceOnce(t, want, `"ctrl+q": "app:exit"`, `"ctrl+q": null`)
	if got := env.read(claudeKeys); got != want {
		t.Fatalf("keybindings.json:\n%s\nwant:\n%s", got, want)
	}
	if got := env.read(claudeSettings); got != claudeSettingsFixture {
		t.Fatalf("settings.json changed:\n%s", got)
	}
}

func TestBindClaudeCreatesAMissingKeybindingsFile(t *testing.T) {
	env := newEnv(t)
	if err := os.Remove(env.path(claudeKeys)); err != nil {
		t.Fatal(err)
	}

	env.mustRun("bind", "claude", "Chat", "ctrl+s", "chat:submit")

	want := "{\n" +
		"  \"$schema\": \"https://www.schemastore.org/claude-code-keybindings.json\",\n" +
		"  \"$docs\": \"https://code.claude.com/docs/en/keybindings\",\n" +
		"  \"bindings\": [\n" +
		"    {\n" +
		"      \"context\": \"Chat\",\n" +
		"      \"bindings\": {\n" +
		"        \"ctrl+s\": \"chat:submit\"\n" +
		"      }\n" +
		"    }\n" +
		"  ]\n" +
		"}\n"
	if got := env.read(claudeKeys); got != want {
		t.Fatalf("keybindings.json:\n%s\nwant:\n%s", got, want)
	}
}

func TestBindAndUnbindCodexTouchOnlyTheKeymapTables(t *testing.T) {
	env := newEnv(t)
	before := decoyLines(codexConfigFixture)

	env.mustRun("bind", "codex", "pager", "scroll_up", "up,k,ctrl-k")
	env.mustRun("bind", "codex", "pager", "page_down", "page-down")
	env.mustRun("unbind", "codex", "composer", "queue")

	want := replaceOnce(t, codexConfigFixture, "scroll_up = [\n  \"up\", # arrow\n  \"k\",\n]\n", "scroll_up = [\"up\", \"k\", \"ctrl-k\"]\npage_down = [\"page-down\"]\n")
	want = replaceOnce(t, want, "queue = []\n", "")
	got := env.read(codexConfig)
	if got != want {
		t.Fatalf("config.toml:\n%s\nwant:\n%s", got, want)
	}
	if after := decoyLines(got); !reflect.DeepEqual(after, before) {
		t.Fatalf("decoy lines moved from %v to %v", before, after)
	}
	env.noDecoyInRecord()
}

func TestSetCodexThemeLeavesTheMultilineStringAlone(t *testing.T) {
	env := newEnv(t)

	env.mustRun("set", "codex", "theme", "ansi")

	want := replaceOnce(t, codexConfigFixture, "theme = \"mono-dark\"\nmodel", "theme = \"ansi\"\nmodel")
	if got := env.read(codexConfig); got != want {
		t.Fatalf("config.toml:\n%s\nwant:\n%s", got, want)
	}
}

func TestCodexKeymapTableIsAddedWhenMissing(t *testing.T) {
	env := newEnv(t)
	config := "theme = \"mono-dark\"\n\n[model_providers.ZAI]\nexperimental_bearer_token = \"decoy-token-0000\"\n"
	env.write(codexConfig, config)

	env.mustRun("bind", "codex", "global", "open_transcript", "tab")

	if got, want := env.read(codexConfig), config+"\n[tui.keymap.global]\nopen_transcript = [\"tab\"]\n"; got != want {
		t.Fatalf("config.toml = %q, want %q", got, want)
	}
}

func TestAMissingRequiredFileChangesNothing(t *testing.T) {
	env := newEnv(t)
	env.mustRun("snapshot")
	grok := replaceOnce(t, grokConfigFixture, "vim_mode = true", "vim_mode = false")
	env.write(grokConfig, grok)
	if err := os.Remove(env.path(claudeSettings)); err != nil {
		t.Fatal(err)
	}

	code, _, errOut := env.run("apply")

	if code == 0 || !strings.Contains(errOut, claudeSettings) {
		t.Fatalf("apply exited %d with %q, want a failure naming settings.json", code, errOut)
	}
	if got := env.read(grokConfig); got != grok {
		t.Fatalf("apply wrote grok config before failing:\n%s", got)
	}
	if _, err := os.Stat(env.path(claudeSettings)); !os.IsNotExist(err) {
		t.Fatalf("apply created settings.json: %v", err)
	}
}

func TestSetWithAMissingConfigWritesNoRow(t *testing.T) {
	env := newEnv(t)
	if err := os.Remove(env.path(codexConfig)); err != nil {
		t.Fatal(err)
	}

	code, _, errOut := env.run("set", "codex", "theme", "ansi")

	if code == 0 || !strings.Contains(errOut, codexConfig) {
		t.Fatalf("set exited %d with %q, want a failure naming config.toml", code, errOut)
	}
	if out := env.mustRun("list"); out != "" {
		t.Fatalf("the record holds rows after a failed set:\n%s", out)
	}
	if _, err := os.Stat(env.path(codexConfig)); !os.IsNotExist(err) {
		t.Fatalf("set created config.toml: %v", err)
	}
}

func TestApplyOfANamedToolWithNoRecordFails(t *testing.T) {
	env := newEnv(t)

	code, _, errOut := env.run("apply", "codex")

	if code == 0 || !strings.Contains(errOut, "tesseract tool snapshot codex") {
		t.Fatalf("apply exited %d with %q", code, errOut)
	}
	if got := env.read(codexConfig); got != codexConfigFixture {
		t.Fatalf("config.toml changed:\n%s", got)
	}
}

func TestAFailedPutKeepsTheWrite(t *testing.T) {
	env := newEnv(t)
	env.write("../stub/s3-put-error", "bucket is read-only")

	code, _, errOut := env.run("set", "grok", "theme", "tokyo")

	if code != 0 {
		t.Fatalf("set exited %d: %s", code, errOut)
	}
	if !strings.Contains(errOut, "s3 put s3://backups/tesseract-tools.sqlite") {
		t.Fatalf("stderr does not name the failed put: %q", errOut)
	}
	if out := env.mustRun("list"); !strings.Contains(out, "grok\tsetting\ttheme\ttokyo") {
		t.Fatalf("the row is gone after a failed put:\n%s", out)
	}
}

func TestAnEmptyRecordIsNotPublished(t *testing.T) {
	env := newEnv(t)

	if out := env.mustRun("list"); out != "" {
		t.Fatalf("list printed %q", out)
	}
	for _, call := range env.log("s3") {
		if strings.HasPrefix(call, "put") {
			t.Fatalf("an empty record was put: %v", env.log("s3"))
		}
	}
}

func TestAWritePublishesTheRecord(t *testing.T) {
	env := newEnv(t)

	env.mustRun("set", "codex", "theme", "ansi")

	if _, err := os.Stat(filepath.Join(env.stub, "s3", "tesseract-tools.sqlite")); err != nil {
		t.Fatalf("the record was not published: %v", err)
	}
	env.noDecoyInRecord()
}

func TestSQLXRootSkipsS3(t *testing.T) {
	env := newEnv(t)
	root := filepath.Join(t.TempDir(), "sqlx")
	t.Setenv("SQLX_ROOT", root)

	env.mustRun("set", "grok", "vim", "off")

	if _, err := os.Stat(filepath.Join(root, "data", "tesseract-tools.sqlite")); err != nil {
		t.Fatalf("the record is not under SQLX_ROOT: %v", err)
	}
	if calls := env.log("s3"); calls != nil {
		t.Fatalf("s3 was called under SQLX_ROOT: %v", calls)
	}
}

func TestRejectedShapes(t *testing.T) {
	env := newEnv(t)
	for _, argv := range [][]string{
		{},
		{"list", "grok"},
		{"snapshot", "omarchy"},
		{"set", "grok", "vim", "maybe"},
		{"set", "grok", "tui", "x"},
		{"set", "codex", "vim", "on"},
		{"bind", "grok", "Global", "ctrl+q", "app:exit"},
		{"bind", "codex", "editor", "quit", "q"},
		{"bind", "codex", "pager", "quit", "q,,x"},
		{"unbind", "codex", "pager", "nothing_bound"},
	} {
		if code, _, _ := env.run(argv...); code == 0 {
			t.Errorf("%v exited 0", argv)
		}
	}
	if got := env.read(codexConfig); got != codexConfigFixture {
		t.Fatalf("a rejected command wrote config.toml:\n%s", got)
	}
}
