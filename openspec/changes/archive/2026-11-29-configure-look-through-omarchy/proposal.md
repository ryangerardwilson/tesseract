# Configure the look through Omarchy

## Why

The operator sets the theme, font, and background from Omarchy's menu, and the record never learns of it. Tesseract is the layer above Omarchy: every visual change should go through it, be performed by the Omarchy CLI, and be stored as the request. The stored row is the source of truth, so a value the menu changes later is drift.

## What Changes

- `tesseract set theme <id> [--from <git-url>]` runs `omarchy theme set`, and only after it exits 0 writes the theme row. `--from` records the git URL `omarchy theme install` takes, and installs the theme from it when `omarchy theme dir` shows it is not installed.
- `tesseract set font <name>` runs `omarchy font set` and then writes the font row.
- `tesseract set background <path>` runs `omarchy theme bg set` and then writes the background row.
- `tesseract apply desktop` reads the live theme, font, and background and runs `omarchy theme set`, `omarchy font set`, or `omarchy theme bg set` only for a value that differs from its row.

## Non-goals

- Apply does not install a missing theme; `restore desktop` does.
- No hook is installed in this change.
- No Omarchy flag beyond what `omarchy theme --help` and `omarchy font --help` document is used.

## Impact

Capability: `desktop`. Code: `internal/desktop/look.go`, `internal/desktop/apply.go`, `internal/desktop/command.go`, `internal/cli` usage and help.
