# Add the desktop record

## Why

Omarchy's menu is where the theme, font, and background change today, and nothing remembers what the operator chose. A reinstall or an Omarchy update leaves the operator to redo every visual choice by hand. Tesseract is to become the layer above Omarchy that owns those choices, and it needs a record to hold them before any command can configure the desktop through it.

## What Changes

- Lift the application sqlite helpers (`prepareAppDB`, `publishObject`, `restoreObject`, and the s3 helpers) from `internal/snapshot/localdb.go` into a new `internal/appdb` package. Session snapshots call it and keep their current behavior.
- Add the desktop record: a sqlite database `tesseract-desktop` at `$XDG_RUNTIME_DIR/tesseract-desktop/tesseract-desktop.sqlite`, backed up to `s3://backups/tesseract-desktop.sqlite`, separate from the session database `tesseract.sqlite`. Its tables are `desktop_setting`, `hypr_override`, and `shell_plugin`.
- Add `tesseract list desktop`, which prints the record.
- Add `tesseract snapshot desktop`, which reads the live theme, font, and background through the Omarchy CLI and the state files it documents and writes them into the record. It is the bootstrap command.
- Describe session snapshots as they work: a sqlite file the application owns, backed up through nebula s3.

## Non-goals

- No command in this change sets the look, edits Hyprland, or enables plugins.
- No hook calls `snapshot desktop`.
- Session snapshot behavior does not change.

## Impact

Capabilities: `desktop` (new), `tesseract` (the session snapshot requirement now describes the sqlite file and s3). Code: `internal/appdb`, `internal/desktop`, `internal/snapshot/localdb.go`, `internal/cli`, `architecture_test.go`, `openspec/config.yaml`, `AGENTS.md`.
