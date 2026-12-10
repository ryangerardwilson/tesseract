## 1. Root session

- [x] 1.1 `ensure root` and `enforce root`; kill and rename guards; the session-closed hook; restore and attach remake it
- [x] 1.2 Root looks; `free root pane`, `start root`, `end root`

## 2. Requests

- [x] 2.1 `mark request`, the release and decline keys, `list requests`
- [x] 2.2 Managed records follow renames; managed renames follow the naming rule

## 3. Check

- [x] 3.1 Tests on a private tmux server with a fake c3po: root is made, kept, renamed back, and remade; free panes and run looks; the key releases through c3po; bindings parse (`GOWORK=off go test ./...`)
- [x] 3.2 `openspec validate add-root-session --strict --no-interactive`
