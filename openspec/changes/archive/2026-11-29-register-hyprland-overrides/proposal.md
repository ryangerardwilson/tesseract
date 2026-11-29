# Register Hyprland overrides

## Why

The operator's own binds and layer rules live in hand-edited Lua beside Omarchy's defaults. Nothing records them, so a new machine or a lost file loses them, and an edit that Hyprland rejects stays live until someone notices.

## What Changes

- `tesseract register bind <chord> <command...>` and `tesseract register layer <namespace> <rule...>` write a `hypr_override` row. They do not edit live Hyprland files.
- `tesseract unregister bind <chord>` and `tesseract unregister layer <namespace>` remove the row.
- `tesseract apply desktop` renders `~/.config/hypr/tesseract.lua` from the rows with Omarchy's `o.rebind` helper and `hl.layer_rule`, adds one guarded `require` line to the end of `hyprland.lua` when it is missing, reloads through `omarchy restart hyprctl`, and checks `hyprctl configerrors`. A non-empty answer restores the previous `tesseract.lua` and reloads again.
- Apply sets `TESSERACT_DESKTOP_APPLYING=1` on every Omarchy child and holds `$XDG_RUNTIME_DIR/tesseract-desktop/applying` while it runs.

## Non-goals

- No `bindings.conf` or `hyprland.conf` mirror is rendered.
- Existing binds and layer rules in `bindings.lua` and `hyprland.lua` are not removed or moved.
- Apply does not run `km apply`.

## Impact

Capability: `desktop`. Code: `internal/desktop/hypr.go`, `internal/desktop/apply.go`, `internal/desktop/command.go`, `internal/cli` usage and help.
