# Keep restored sessions seen until the operator attaches them

## Why
After `tesseract reboot` on 2026-12-10 with 2.1.1 installed, most restored sessions still showed as unseen. 2.1.1 ended a restore on the first poll that saw the session's agents idle, but a restored agent is idle for a poll while its process starts, before the matcher sees it work. That poll ended the restore, so the startup work that followed settled after `seen_at` and was reported as unseen.

## What Changes
- `session_agent.restored_at` stays set until a list poll sees the session attached. An idle poll no longer clears it.
- While it is set, `agent_unseen` is 0 and `seen_at` follows `settled_at`, however many times the agents work and settle.
- The poll that first sees the session attached clears `restored_at` and sets `seen_at` to now. After that, work that settles while detached is unseen as before.
- tesseract 2.1.2.

## Non-goals
- No timer or grace period.
- The peer inbox and the restore itself are unchanged.
- A session restore skipped keeps its own state, as before.

## Impact
Capability: tesseract. Files: `internal/snapshot/agent.go`, `internal/snapshot/agent_test.go`, `internal/snapshot/schema.go`, `internal/version/version.go`, `README.md`. No schema change.
