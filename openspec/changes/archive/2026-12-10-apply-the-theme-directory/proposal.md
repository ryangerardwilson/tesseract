## Why

An edit of `theme/` reaches the screen only through `install.sh`, which copies `theme/` to `~/.config/omarchy/themes/tesseract`, and `omarchy theme set`, which copies that to `~/.local/state/omarchy/current/theme`, the copy Alacritty and the background read. A harnessed agent can edit `theme/` in its worktree but can run neither, and the operator should not reinstall tesseract to see one theme change.

## What Changes

- `tesseract apply theme [<dir>]` writes every file of a theme directory, `./theme` by default, onto `~/.config/omarchy/themes/tesseract` and, while tesseract is the live theme, onto `~/.local/state/omarchy/current/theme`.
- It runs neither `install.sh` nor `omarchy theme set`. The files `omarchy theme set` generated in the current copy stay.
- A background on screen that is one of the theme's files in the current copy is reloaded with `omarchy shell background setInstant <path>`, because `background set` of the same path does nothing.
- c3po stages this command in a harness Session with the Session's own `theme/` and the operator applies it outside the Session. That is c3po's change, not this one.

## Non-goals

- No change to `apply desktop`, the desktop record, or `install.sh`.
- No regeneration of the files `omarchy theme set` derives from `colors.toml`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `desktop`: `apply theme` writes a theme directory onto the installed and live copies.

## Impact

- Code: `internal/desktop` (`theme.go`, `command.go`), `internal/cli` help.
- Version: 2.2.0, a new command.
