## Tasks

- [x] Read `omarchy hook --help`, `omarchy hook install --help`, and how `omarchy theme set` and `omarchy font set` run their hooks
- [x] Ship `internal/desktop/hooks/tesseract-desktop`, guarded by `TESSERACT_DESKTOP_APPLYING` and the applying lock
- [x] Install it through `omarchy hook install` for `post-update`, `theme-set`, and `font-set` from `apply desktop`, only when missing or changed
- [x] Cover the install, the guards, and a menu change set back without a loop, with HOME and XDG_CONFIG_HOME in a temporary directory (`env -u SQLX_ENGINE GOWORK=off go test ./...`)
- [x] Validate with `openspec validate reapply-after-omarchy-update --strict --no-interactive`
