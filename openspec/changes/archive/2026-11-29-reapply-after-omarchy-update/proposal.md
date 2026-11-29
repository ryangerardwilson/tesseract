# Reapply after an Omarchy update

## Why

`omarchy update` can reset the theme, font, background, or Hyprland files, and Omarchy's menu can change the theme or font without tesseract. Either leaves the machine away from the record until the operator remembers to run `tesseract apply desktop`.

## What Changes

- Ship one hook script, `internal/desktop/hooks/tesseract-desktop`, that runs `tesseract apply desktop`.
- `tesseract apply desktop` installs it through `omarchy hook install` as a `post-update`, `theme-set`, and `font-set` hook when the installed copy is missing or differs.
- `omarchy update` already runs `omarchy-hook post-update`, so the record is applied after every update. A theme or font picked in the menu is set back to the row.
- The script exits 0 at once when `TESSERACT_DESKTOP_APPLYING` is set or the applying lock file exists, so apply does not chase its own write.

## Non-goals

- No hook snapshots the menu into the record, and no hook calls `snapshot desktop`.
- There is no background hook type.
- Hooks are installed only by the operator's `apply desktop`, never by a test against the real home.

## Impact

Capability: `desktop`. Code: `internal/desktop/hooks.go`, `internal/desktop/hooks/tesseract-desktop`, `internal/desktop/apply.go`, `internal/cli` help.
