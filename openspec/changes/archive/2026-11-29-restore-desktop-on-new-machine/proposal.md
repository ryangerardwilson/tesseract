# Restore the desktop on a new machine

## Why

A new machine starts with Omarchy's defaults. The record already holds the theme and where it installs from, the font, the background, the plugins, the Hyprland overrides, and (with this change) the keyd config, but nothing rebuilds the machine from it in the right order.

## What Changes

- `tesseract restore desktop` fetches the record from s3 when the local file is missing, then, in order: installs the theme from its recorded source with `omarchy theme install` when it is not installed and sets it, sets the font, sets the background, enables plugins, renders Hyprland and reloads, installs the hooks, and runs `km apply` last.
- Restore stops when the recorded font is not in `omarchy font list`. It does not guess a package.
- `internal/cli` records `~/.config/km/keyd.config` in the desktop record after `km apply` returns 0. Restore writes that file from the record only when it is absent.
- `keyd.Runner` exposes `ConfigPath`. The keyd package keeps an empty allowed-import list.

## Non-goals

- Restore does not bring back secrets, the session sqlite, compositor state, windows, workspaces, `monitors.lua`, Omarchy toggles, plugin or theme source bytes, image bytes, or `apps.json`.
- Restore does not overwrite an existing `keyd.config`.
- A missing background image is reported, not fetched.

## Impact

Capabilities: `desktop`, `tesseract` (km apply records its config). Code: `internal/desktop/restore.go`, `internal/cli/desktop.go`, `internal/cli/cli.go`, `internal/keyd/keyd.go`, `README.md`.
