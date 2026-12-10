## 1. View

- [x] 1.1 `tesseract list peers [--json]` joining live addresses with `c3po harness peer status --json`

## 2. Check

- [x] 2.1 Test on a private tmux server with a fake c3po (`GOWORK=off go test ./internal/peer ./internal/cli`)
- [x] 2.2 `openspec validate add-peer-view --strict --no-interactive`
