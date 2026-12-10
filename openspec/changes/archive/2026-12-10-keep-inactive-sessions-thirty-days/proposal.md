## Why

Snapshot and restore drop a detached tmux session, and kill it if it is live, once it has gone 10 days without being accessed. Ten days is short enough to lose a session the operator set aside for a fortnight. The operator wants defunct work removed after 30 days, the same window c3po now uses for its harness directories.

## What Changes

- `InactiveSessionDays` in `internal/snapshot/retention.go` goes from 10 to 30. Snapshot and restore keep dropping inactive sessions in the same place; no second killer is added.
- The root session is kept like the index session: it is never dropped from the snapshot or killed for inactivity.
- Attached sessions stay protected, and last-access time still persists across tmux server restarts.

Non-goals: no change to how sessions are snapshotted or restored, and nothing outside tesseract's own session snapshot and its tmux sessions is touched. Project checkouts are never deleted.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `tesseract`: inactive session retention.

## Impact

- Code: `internal/snapshot/retention.go`, its tests, `README.md`.
- Version: patch, 0.6.0 to 0.6.1. The same inactive-session rule now waits 30 days instead of 10.
