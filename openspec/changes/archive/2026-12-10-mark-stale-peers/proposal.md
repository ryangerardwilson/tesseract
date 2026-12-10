## Why

After the operator installs a harness fix, agents already running keep the old harness. The peer view should mark them so the operator knows which panes to restart.

## What Changes

- `tesseract list peers` reads `stale` from `c3po harness peer status --json` and marks a stale peer `stale: restart`; `--json` carries `stale`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `managed-sessions`: the stale marker in the peer view.

## Impact

- Code: `internal/peer/view.go`, `internal/cli`.
- Migration: version stays 0.3.0.
