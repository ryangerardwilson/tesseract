## Tasks

- [x] Add `desktop.Restore`: theme install then set, font, background, plugins, Hyprland, and hooks, stopping on a missing font or an unreadable record
- [x] Record `keyd.config` in `internal/cli` after `keyd.Runner.Run` returns 0, through an exported `ConfigPath`; keep keyd's allowed-import list empty
- [x] Add `tesseract restore desktop` in `internal/cli`, writing `keyd.config` only when absent and running `km apply` last
- [x] Cover the order, an installed theme, a missing font, an unreadable record, an existing `keyd.config`, and the km apply record with stub omarchy, hyprctl, s3, sudo, and pacman (`env -u SQLX_ENGINE GOWORK=off go test ./...`)
- [x] Update the usage, help, README, and the CLI test that lists them
- [x] Validate with `openspec validate restore-desktop-on-new-machine --strict --no-interactive`
