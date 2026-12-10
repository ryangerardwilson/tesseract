## Why

The operator approves root work. Besides the key on the focused pane, they need one view of every pending request, interventions with the refusal behind them, a way to decide one by id, and the jfdi runs nobody has explained yet.

## What Changes

- `tesseract list requests` shows an intervention's refused action and guard.
- `tesseract release request <id>` and `tesseract decline request <id>` decide one request from the view through c3po.
- `tesseract list unexplained [--json]` lists the jfdi runs c3po reports unexplained.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `managed-sessions`: the approval view.

## Impact

- Code: `internal/peer/root.go`, `internal/peer/command.go`, `internal/cli`.
- Migration: version stays 0.3.0.
