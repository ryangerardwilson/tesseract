## 1. Record

- [x] 1.1 Add `internal/peer` with the `tesseract-peers` file and the `managed_session` model (id, name unique, kind work|root, created_at)
- [x] 1.2 Validate managed names: unique among live sessions, no whitespace, no trailing digit, not root or index

## 2. Row rule

- [x] 2.1 `tesseract manage session <name>` records the session, sets `@tesseract_managed` and `@tesseract_kind`, the hooks, and an even-horizontal row; refuses more than one window
- [x] 2.2 `tesseract add pane <session> [<dir>]` adds a pane at the right of the row
- [x] 2.3 `tesseract enforce row <session>` kills unstamped panes outside the row, joins stamped ones back, and re-lays the row
- [x] 2.4 Bindings refuse vertical splits, new windows, and break-pane in a managed session

## 3. Check

- [x] 3.1 Tests on a private tmux server: manage, add pane, a vertical split undone, a new window undone, a bad name refused (`GOWORK=off go test ./internal/peer ./internal/cli ./internal/assets .`)
- [x] 3.2 `openspec validate add-managed-sessions --strict --no-interactive`
