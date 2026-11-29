## Tasks

- [x] Lift the sqlite and s3 helpers from `internal/snapshot/localdb.go` into `internal/appdb`; session snapshots call it and ignore a failed put as before (`GOWORK=off go test ./internal/snapshot ./internal/appdb`)
- [x] Add the `tesseract-desktop` database with `desktop_setting`, `hypr_override`, and `shell_plugin`, publishing after a write that leaves a row and reporting a failed put on stderr
- [x] Add `tesseract list desktop` and `tesseract snapshot desktop` beside the existing commands, without preparing tmux, and update the usage and help
- [x] Give `internal/appdb` and `internal/desktop` rows in `architecture_test.go`
- [x] Cover s3 fetch, not found, a failed get, a failed put, SQLX_ROOT, and the snapshot with stub omarchy and s3 on a temporary PATH (`env -u SQLX_ENGINE GOWORK=off go test ./...`)
- [x] Describe session snapshots as a sqlite file backed up through nebula s3 in `openspec/config.yaml`, `AGENTS.md`, and the tesseract spec
- [x] Validate with `openspec validate add-desktop-record --strict --no-interactive`
