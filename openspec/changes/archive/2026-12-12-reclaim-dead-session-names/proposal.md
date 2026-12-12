## Why

`tesseract start session` skips every name still recorded in `managed_session`, live or not. Nothing deletes a row when its tmux session ends, so the names climb forever: `ryan` through `ryan-91` are recorded and almost none of those sessions exist. Deleting the row on `session-closed` would be wrong, because shutdown closes every work session before `tesseract restore` brings them back, and restore needs the rows to make them managed again.

`tesseract slack refresh` runs `grok` by bare name. The first `grok` on PATH is c3po's account dispatcher, `# c3po shim`, which runs `c3po grok`. Under the systemd user service that started a detached tmux session with empty stdout, so the classifier failed and two dead names were recorded every 30 minutes.

## What Changes

- A recorded name whose tmux session does not exist, and which the saved snapshot will not bring back, is free again for `start session`. Its row is removed when the name is taken, and the new session gets a new record. A live session still holds its name. The root record is never removed. Records first follow sessions renamed in tmux, so a renamed live session does not lose its record.
- `tesseract slack refresh` runs the real Grok. A bare name is looked up on PATH past every c3po shim (a file whose first bytes hold `# c3po shim`), every file under `omarchy/agent-accounts/bin`, and every Omarchy account wrapper. An absolute path that is a real program is used as given; one that is a shim is skipped and the lookup continues on PATH. The classifier's JSON stays on stdout and no tmux session is made.
- `tesseract start session` is otherwise unchanged. c3po no longer calls it for a plain terminal, but it still makes a session when something asks.

## Capabilities

### New Capabilities

- `slack-desk`: the Slack desk refresh runs the real Grok, never a c3po shim.

### Modified Capabilities

- `managed-sessions`: a recorded name with no live session, and none restore will bring back, is free for `start session`; a bare agent name outside tmux no longer makes a managed session.

## Impact

- Code: `internal/peer/start.go`, `internal/peer/store.go` (`internal/peer` may now import `internal/snapshot`, a core package, in `architecture_test.go`), `internal/slack/app/app.go`, `internal/slack/app/grok.go` (new), `internal/cli/cli.go`, `README.md`.
- Tests: `internal/peer/start_test.go`, `internal/slack/app/grok_test.go` (new).
- tesseract 2.4.0 becomes 2.5.0.
