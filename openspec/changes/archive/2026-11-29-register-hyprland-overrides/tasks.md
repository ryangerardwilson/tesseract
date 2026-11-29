## Tasks

- [x] Add `register bind`, `register layer`, `unregister bind`, and `unregister layer`, writing `hypr_override` rows only
- [x] Render `~/.config/hypr/tesseract.lua` with `o.rebind` and `hl.layer_rule` after reading Omarchy's helpers and this machine's `hyprland.lua`
- [x] Append the guarded require line to `hyprland.lua` once, in place
- [x] Reload through `omarchy restart hyprctl`, check `hyprctl configerrors`, and restore the previous file on errors
- [x] Hold the applying lock and set `TESSERACT_DESKTOP_APPLYING=1` on every Omarchy child
- [x] Cover rendering, the guard, rollback, the lock, a missing `hyprland.lua`, and an unfetchable record with stub omarchy, hyprctl, and s3 (`env -u SQLX_ENGINE GOWORK=off go test ./...`)
- [x] Update the usage and help, and the CLI test that lists them
- [x] Validate with `openspec validate register-hyprland-overrides --strict --no-interactive`
