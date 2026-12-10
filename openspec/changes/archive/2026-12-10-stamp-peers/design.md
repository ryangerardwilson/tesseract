## Decisions

- **Address is not identity.** The address is resolved from the live left-to-right order (`pane_left`) every time and is never stored. Only the peer id is stored, on the pane and in the snapshot.
- **The stamp is set with `set-option -p -o`.** `-o` refuses an option already set, so when the row hook and `add pane` race to stamp the same pane, one wins and the loser closes its extra peer with `c3po harness peer close`.
- **Restore order.** Restore makes a window's panes in saved order, so pane index order is saved order, and the saved `peer_id` goes on the pane at the same index before the layout is applied.
- **Tesseract asks c3po through its CLI.** `C3PO_BIN` in the tmux API environment overrides the binary for tests; nothing reads c3po's sqlite.
