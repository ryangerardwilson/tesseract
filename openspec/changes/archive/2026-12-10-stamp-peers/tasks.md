## 1. Stamp

- [x] 1.1 Stamp each unstamped row pane with `c3po harness peer open` (root in the root session) after manage, add pane, and enforce row
- [x] 1.2 `tesseract resolve peer <session> <position>` and `tesseract resolve pane <pane-id>`

## 2. Snapshot

- [x] 2.1 `pane_snapshot.peer_id`, read from `@peer_id` at capture and stamped back at restore
- [x] 2.2 `restore sessions` and `attach session` put managed options, hooks, and the row back

## 3. Check

- [x] 3.1 Tests on a private tmux server with a fake c3po: positions resolve, an address moves after a close, ids survive snapshot and restore without new peers (`GOWORK=off go test ./internal/peer ./internal/snapshot ./internal/tmux ./internal/cli .`)
- [x] 3.2 `openspec validate stamp-peers --strict --no-interactive`
