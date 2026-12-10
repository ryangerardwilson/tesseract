## Why

c3po now has a third kind of message, an ask, which the agent in the named pane answers itself. The operator grants links by address through tesseract, and `grant link` took only `report` or `task`. A notice never enters an agent's conversation, so it cannot reach the agent an ask is for.

## What Changes

- `tesseract grant link <session> <position> <session> <position> ask` grants an ask link through `c3po harness link grant <from> <to> ask`.
- `tesseract ask peer <peer-id> <line>` types one line into the peer's pane as its agent's next prompt and submits it. It types only when a claude, codex, or grok process runs in the pane, and it refuses a pane with only a shell. While the agent is mid-turn or the pane is in copy mode, the line waits in `@peer_ask_pending`, after any ask already waiting, and a detached `tesseract __deliver ask` types it when the pane settles. Control characters become spaces. The border shows the line too.
- Non-goals: tesseract stores no message, and c3po never passes a message body; the line names the ask and `c3po harness reply`.

## Impact

- `internal/peer/ask.go` (new), `internal/peer/command.go`, `internal/peer/notice.go` (`startDelivery` takes the kind), `internal/tmux/api.go` (`PaneHasAgent`), `internal/cli/cli.go`, README.
- Spec `managed-sessions`: ADDED "An ask is typed into an idle agent's conversation"; MODIFIED "Tesseract places a peer and grants links by address".
- Version: tesseract 0.4.0 to 0.5.0, a minor bump, because `grant link` accepts `ask` and `ask peer` is a new command.
