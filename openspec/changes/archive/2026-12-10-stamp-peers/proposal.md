## Why

A message is addressed `xyz 1`, but closing a pane to its left changes every address after it. c3po needs a stable recipient, so each pane of a managed session carries a c3po peer id that survives a snapshot and restore, and tesseract resolves an address to that id at send time.

## What Changes

- Each pane of a managed session is stamped with a peer id from `c3po harness peer open` (`--root` in the root session) as the pane option `@peer_id`, when the pane is made and by `enforce row`.
- `tesseract resolve peer <session> <position>` prints the peer id at that position from the left, read from tmux now. `tesseract resolve pane <pane-id>` prints the pane's peer id.
- The pane snapshot keeps the existing fields and gains `peer_id`. Restore stamps it back on the new pane, and `restore sessions` and `attach session` put each managed record's options, hooks, and row back on its live session.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `managed-sessions`: peer stamps and address resolution.

## Impact

- Code: `internal/peer`, `internal/snapshot`, `internal/tmux` (pane listing reads `@peer_id`), `internal/cli`.
- Data: `pane_snapshot.peer_id`, nullable, added by Prepare. No rebuild and no schema version: an older tesseract ignores the column.
- Migration: the version stays at the unreleased 0.3.0; only managed sessions are stamped.
