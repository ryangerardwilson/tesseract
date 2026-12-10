## Why

The operator's rule is that an agent started by typing `claude`, `codex`, or `grok` runs in a tesseract managed session controlled by the c3po harness. The only exception is the root session, which is already managed. c3po decides how the agent runs, but tesseract owns tmux. c3po therefore needs tesseract to say where a pane is, to stamp a root pane that has no peer, and to make a managed session for an agent started outside tmux.

## What Changes

- **BREAKING** An agent start manages the session it runs in. c3po runs the existing `tesseract manage session <name>` for an unmanaged work session. The root session is already managed and is never made again.
- `tesseract resolve session <pane-id>` prints the pane's session name, its managed kind (`work`, `root`, or `-`), and the pane's pid, read from tmux now.
- `tesseract stamp pane <pane-id>` prints the pane's peer, stamping the panes of its managed session's row that have none. It never kills or moves a pane.
- `tesseract start session <dir> [--attach] [--env NAME=VALUE]... -- <command...>` makes a detached managed work session named from the directory and runs the command in its stamped pane. The name is letters, digits, `-`, and `_`, takes the next free `-2`, `-3` when the name is taken, and is never `root`. The command prints the session name and pane id. With `--attach`, the process becomes the session's tmux client. No other session is touched.

## Impact

- `internal/peer/start.go` (new), `internal/peer/command.go`, `internal/cli/cli.go` (help), `README.md`.
- Spec `managed-sessions`: ADDED requirements.
- Used by c3po change `bare-agent-names-are-managed-sessions`.
- Version: major. A bare `claude`, `codex`, or `grok` outside root used to be the agent itself and is now a confined managed session, so a caller that had the operator's privileges there no longer does.
