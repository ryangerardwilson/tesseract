## 1. Notice

- [x] 1.1 `tesseract notice peer <peer-id> <line>` with the idle gate, the pending option, and the detached delivery
- [x] 1.2 Managed windows show the notice on the pane border
- [x] 1.3 `tesseract locate peer <peer-id>`

## 2. Links

- [x] 2.1 `tesseract grant link`, `revoke link`, and `list links` through `c3po harness link`

## 3. Check

- [x] 3.1 Tests on a private tmux server with a fake c3po: the notice is one line on the border and not in the pane text, cut and cleared; a pending notice is shown once idle; grant resolves both ends (`GOWORK=off go test ./internal/peer ./internal/tmux`)
- [x] 3.2 `openspec validate show-peer-notices --strict --no-interactive`
