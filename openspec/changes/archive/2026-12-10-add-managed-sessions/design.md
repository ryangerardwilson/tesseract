## Context

The row rule is what makes `abc 3` an address. Position is never stored: it is read from tmux's live left-to-right order (`pane_left`) every time.

## Decisions

- **Record lives in its own file.** `tesseract-peers` is a fourth appdb file beside `tesseract`, `tesseract-desktop`, and `tesseract-tools`, so the snapshot schema does not change for a record it does not own.
- **Two layers keep the row.** The bindings refuse vertical splits, new windows, and break-pane in a session whose `@tesseract_managed` option is set, with a one-line message. Commands typed at the tmux prompt bypass bindings, so `manage session` also sets session hooks (`after-split-window`, `after-new-window`, and `window-linked`, which break-pane fires) that run `tesseract enforce row <session>`. tmux 3.8 has no join-pane hook, so a pane joined in at the prompt stays until the next enforce row, which any later split, new window, or `tesseract add pane` runs.
- **Enforce row undoes, it does not destroy work.** A pane that left the row and has no peer stamp is a fresh pane from a split or a new window and is killed. A stamped pane that was broken out to another window is joined back at the right. Then the window is laid out `even-horizontal`. A stamped pane is never killed by enforce row.
- **Naming.** A managed name is unique among live sessions, holds only letters, digits, `-` and `_` (no whitespace, and nothing tmux targets or hook commands would read specially), does not end in a digit (so `abc 3` never reads as `abc3`), and is not `root` (reserved for the root session) or `index`.
- **Marking an existing session.** A session with more than one window is refused; its panes are laid into one row.

## Risks

- A tmux build without hooks would keep only the binding layer. tmux 3.x has hooks.
