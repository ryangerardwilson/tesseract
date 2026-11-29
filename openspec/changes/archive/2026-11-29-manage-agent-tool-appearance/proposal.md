## Why

The Grok, Claude, and Codex TUI themes and key bindings are edited by hand in each tool's own file. Nothing records them, so a new machine starts without them and a stray edit is lost. They are not Omarchy settings, so they do not belong in `tesseract set theme` or the desktop record.

## What Changes

- A new command family, `tesseract tool ...`, lists, snapshots, applies, sets, binds, and unbinds the theme and key settings of Grok, Claude, and Codex.
- The values live in a new sqlite database, `tesseract-tools`, at `$XDG_RUNTIME_DIR/tesseract-tools/tesseract-tools.sqlite`, backed up to `s3://backups/tesseract-tools.sqlite`.
- `apply` writes only the keys tesseract owns in each tool's file and leaves every other byte alone. It never reads Codex's other tables.
- `tesseract set theme` stays the Omarchy theme. The desktop parser rejects the tool commands, and desktop code does not know about tools.

## Scope

- Grok: `~/.grok/config.toml` `[ui] theme`, `[ui] vim_mode`, `[features] terminal_theme`, and `~/.grok/pager.toml` `[scrollback.blocks.prompt] bg`.
- Claude: `~/.claude/settings.json` `theme` and `tui`, and the whole `~/.claude/keybindings.json` keymap.
- Codex: `~/.codex/config.toml` top-level `theme` and the tables `[tui.keymap.global]`, `[tui.keymap.composer]`, and `[tui.keymap.pager]`.

## Non-goals

- Grok has no keybindings file and its transcript line scroll cannot be remapped; `vim_mode` is its only key setting.
- No other key in those files is read into the record or written: not Grok's MCP servers, plugins, or marketplace; not Claude's permissions, hooks, model, or plugins; not Codex's providers, tokens, or hook state.
- The home repository keeps tracking `~/.grok/config.toml`, `~/.claude/settings.json`, and `~/.claude/keybindings.json` in this pass. Codex config stays untracked.
- No TOML module is added. Owned keys and tables are spliced in place.

## Capabilities

### New Capabilities

- `agent-tools`: the agent tool record and the `tesseract tool` commands.

### Modified Capabilities

## Impact

Classification: CLI and local config. New package `internal/tool`, which imports only `internal/appdb`. `internal/cli` routes `tool` to it. Rollback is removing the package and the route; tool files keep whatever apply last wrote.
