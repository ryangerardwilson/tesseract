## Why

Tesseract is becoming the frontend for a set of peer agents, and a peer is addressed by session name and position from the left (`abc 3`). That address only means something when a session is one row of panes. Today the tmux layer binds vertical splits, new windows, and break-pane in every session, so position has no stable meaning.

## What Changes

- A session the operator marks managed is recorded in a new tesseract sqlite file, `tesseract-peers`, with a stable id, a unique name, and a kind (`work` or `root`).
- `tesseract manage session <name>` marks a live session managed. The name must be unique among live sessions, hold no spaces, not end in a digit, and not be `root` or `index`.
- A managed session keeps one window and one row of panes. `tesseract add pane <session> [<dir>]` adds a pane at the right. Vertical splits, new windows, break-pane, and join-pane are refused by the bindings in a managed session, and the session's tmux hooks run `tesseract enforce row <session>` after any split, new window, or window linked by break-pane to put the row back.
- `tesseract list managed` prints the record.
- Unmanaged sessions keep today's bindings and behavior.

## Capabilities

### New Capabilities

- `managed-sessions`: the managed session record, its naming rule, and the row layout rule.

### Modified Capabilities

None.

## Impact

- Code: new `internal/peer`, `internal/cli`, `tmux/tmux.conf.d/40-pane-controls.conf`, `50-window-navigation.conf`, `architecture_test.go`.
- Data: new sqlite file `tesseract-peers`, backed up to `s3://backups/tesseract-peers.sqlite` like the other three.
- Migration: the version stays at the unreleased 0.3.0; managed-session rules apply only to sessions the operator marks managed, so an existing caller can ignore them.
- Non-goals: peers, addresses, and messages (later changes); changing unmanaged sessions.
