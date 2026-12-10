## Why

Root agents need a home the operator can see and that cannot be lost: a permanent tesseract session named `root`. A harnessed agent's pending root request must show on its pane, and the operator must release it with one key, outside every sandbox.

## What Changes

- `tesseract ensure root` makes the `root` session, managed with kind `root`; its panes are stamped as root peers (`c3po harness peer open --root`). Once made, `root` keeps its name, is not killed by tesseract, and comes back on restore, attach, and when any session closes (a global `session-closed` hook runs `tesseract enforce root`).
- Root panes have their own window look; a pane running a jfdi run looks different from one running an interventionist run.
- For c3po: `tesseract free root pane` (adds a pane when none is free), `tesseract start root <peer-id> jfdi|interventionist -- <command>`, `tesseract end root <peer-id>`, and `tesseract mark request <peer-id> <line>`.
- The release key: prefix `g` runs `tesseract release request --pane <focused pane>`, which sends that pane's oldest pending request to `c3po harness root release`; prefix `G` declines. `tesseract list requests` shows pending requests by address.
- Renames: a managed session's record follows a rename; a managed session cannot be renamed to a name that breaks the naming rule, and nothing takes the name `root`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `managed-sessions`: the root session, the release key, and request marks.

## Impact

- Code: `internal/peer/root.go`, `internal/peer/address.go`, `internal/peer/row.go`, `internal/tmux` (rename and kill guards, managed name rule), `internal/cli`, `tmux/tmux.conf.d/60-session-controls.conf`.
- Migration: version stays 0.3.0. Nothing changes for an operator who never runs `tesseract ensure root`; the root session exists only once made.
