## Why

c3po delivers reports between peers and needs tesseract, which owns the panes, to tell the recipient one line without disturbing its agent, to say where a peer sits now, and to let the operator grant links by address.

## What Changes

- `tesseract notice peer <peer-id> <line>` shows one line on the peer's pane border once its agent is idle; while the agent is mid-turn the line waits and a detached `tesseract __deliver notice` shows it when the agent settles. An empty line clears it. The line is never typed into the pane.
- Managed sessions show the border (`pane-border-status top`) with the notice.
- `tesseract locate peer <peer-id>` prints the peer's live address.
- `tesseract grant link <session> <position> <session> <position> report|task`, `tesseract revoke link <id>`, and `tesseract list links` resolve addresses and call `c3po harness link`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `managed-sessions`: notices, locate, and links by address.

## Impact

- Code: `internal/peer`, `internal/tmux` (`PaneWorking`), `internal/cli`.
- Migration: version stays 0.3.0; only managed sessions change.
