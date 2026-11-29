# Design

## Record

`tesseract-tools` holds two tables. `tool_setting` is one row per tool and name: `theme`, `vim_mode`, `terminal_theme`, and `prompt_bg` for Grok, `theme` and `tui` for Claude, `theme` for Codex. `tool_binding` is one row per tool, scope, and key: a Claude context and chord with its action as JSON (a string or `null`), or a Codex scope and action with its chords as a JSON array. Row ids keep file order, and an upsert keeps the id, so a rebind stays in place.

## Splicing

TOML is scanned line by line with the string, comment, and bracket state that a header or key depends on. Only owned keys are decoded. A key that exists is rewritten on its own lines. A missing key goes after the table's last key, and a missing table goes at the end of the file. An owned keymap table's key lines are replaced as a block; comments after its last key stay. JSON members are located with `encoding/json` token offsets, so only the owned member's value bytes change and the order and bytes of every other member stay.

## Ownership

Once a tool has rows, the record is the truth for its owned keys. `set`, `bind`, and `unbind` on a tool with no rows first read that tool's files into the record, so the first change never drops keys the file already had. A setting with no row is left alone. A Claude or Codex keymap is written from the rows; a missing keybindings file or keymap table is not created while there are no rows for it.

## Failure

Every file is planned before any write. `config.toml` and `settings.json` must exist, or the command errors and changes nothing. Only `pager.toml` and `keybindings.json` are created. A write goes to a temporary file beside the target and is renamed over it with the target's mode; a symlink is followed. Errors name the file and the owned key, never another line's text.

## Publishing

Every write runs in one transaction. Afterward the file is put to s3 when either table holds a row. A failed put is reported on stderr and keeps the local write. `SQLX_ROOT` keeps the file under its root and skips s3.
