## Why

The operator needs to see the peers at a glance: who sits where, what runs there, whether a message waits, and whether a task is running for it, without tesseract keeping c3po's state.

## What Changes

- `tesseract list peers [--json]` prints every peer of every live managed session, left to right: its address, peer id, kind, what runs in the pane, its harness Session, unread messages, and running tasks. The counts come from `c3po harness peer status --json`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `managed-sessions`: the peer view.

## Impact

- Code: `internal/peer/view.go`, `internal/peer/command.go`, `internal/cli`.
- Migration: version stays 0.3.0; a new read-only command.
