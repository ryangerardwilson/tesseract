## 1. Ask

- [x] 1.1 `grant link ... ask` passes `ask` to c3po
- [x] 1.2 `ask peer` types the line only into a pane with an agent, waits while it is working or in a mode, joins waiting asks, and `__deliver ask` types them later
- [x] 1.3 `tesseract help` and the README describe `ask peer` and ask links
- [x] 1.4 `internal/version/version.go` is 0.5.0

## 2. Check

- [x] 2.1 Tests on a private tmux server: a shell pane is refused and unchanged, a stand-in agent receives the line, copy mode holds two asks that are typed as one line once it ends, and an ask link is granted by address (`GOWORK=off go test ./...`)
- [x] 2.2 `openspec validate add-peer-ask --strict`
