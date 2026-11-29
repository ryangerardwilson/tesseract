## 1. Spec

- [x] 1.1 Validate with `openspec validate manage-agent-tool-appearance --strict --no-interactive`

## 2. Record and splicing

- [x] 2.1 `internal/tool` keeps `tesseract-tools` through `internal/appdb` and publishes only when a row exists
- [x] 2.2 TOML owned keys and tables are spliced in place; JSON owned members are replaced by offset
- [x] 2.3 Fixtures with a decoy token outside the owned tables show apply does not move, copy, or print it

## 3. Commands

- [x] 3.1 `tesseract tool list|snapshot|apply|set|bind|unbind` route through `internal/cli`, and the desktop parser rejects them
- [x] 3.2 `architecture_test.go` gives `internal/tool` the row `internal/appdb` and `internal/cli` the import
- [x] 3.3 `env -u SQLX_ENGINE GOWORK=off go test ./...` passes
