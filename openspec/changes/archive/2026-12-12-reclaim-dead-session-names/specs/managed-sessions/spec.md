## MODIFIED Requirements

### Requirement: An agent start manages its session, except root
An agent started with a bare `claude`, `codex`, or `grok` in a tmux pane SHALL run in a managed session; one started outside tmux runs in its own terminal or pipe and SHALL NOT make a tmux session. `tesseract resolve session <pane-id>` SHALL print the live pane's session name, its managed kind (`work`, `root`, or `-` when unmanaged), and the pid of the pane's first process, read from tmux when asked, and SHALL fail for a pane that does not exist. When the pane's session is not managed, the agent start SHALL make it managed with `tesseract manage session <name>`, under that command's rules. A name it refuses SHALL stay unmanaged and unrenamed. The root session is already managed, and an agent start SHALL NOT make another one. `tesseract stamp pane <pane-id>` SHALL print the pane's peer id. When the pane has none, it SHALL first stamp the unstamped panes of the row of its managed session, with root peers in the root session. It SHALL NOT kill or move a pane, and it SHALL refuse a pane of an unmanaged session.

#### Scenario: Where a pane is
- **GIVEN** pane `%5` is the first pane of the unmanaged session `abc`
- **WHEN** c3po runs `tesseract resolve session %5`
- **THEN** tesseract SHALL print `abc`, `-`, and the pane's pid
- **AND** after `tesseract manage session abc` it SHALL print `work` for the kind

#### Scenario: A root pane without a peer
- **GIVEN** a pane of the root session whose `@peer_id` is unset
- **WHEN** c3po runs `tesseract stamp pane` for it
- **THEN** the pane SHALL carry a new root peer and tesseract SHALL print it

### Requirement: An agent outside tmux gets its own managed session
`tesseract start session <dir> [--attach] [--env NAME=VALUE]... -- <command...>` SHALL make a new detached tmux session in the directory and mark it a managed work session, which stamps its pane. It SHALL then run the command in that pane, in the directory, with each `--env` added, and print the session name and pane id. The name SHALL be the directory's last element with each run of characters other than letters, digits, `-`, and `_` made `-`, with none at either end, or `agent` when nothing is left. When that name is reserved, live, or already recorded, it SHALL be followed by the first free `-2`, `-3`, and so on. A recorded name SHALL count as already recorded only while its tmux session exists or the saved snapshot holds a session of that name for restore to bring back; records SHALL first follow sessions renamed in tmux. A recorded work name with neither SHALL be free, and its `managed_session` row SHALL be removed when `start session` takes the name, so the new session gets a new record. The root record SHALL never be removed. The name SHALL never be `root` or `index`. With `--attach`, the process SHALL become the new session's tmux client. No other live session SHALL be killed, renamed, or rearranged. A missing directory, a missing command, or an `--env` without `=` SHALL be refused.

#### Scenario: A session for a repository
- **WHEN** a caller runs `tesseract start session /src/my repo.x --env FOO=bar -- c3po claude`
- **THEN** a managed work session `my-repo-x` SHALL run `c3po claude` with `FOO=bar` in `/src/my repo.x`
- **AND** a second start for the same directory SHALL make `my-repo-x-2`

#### Scenario: A directory named root
- **WHEN** a caller starts a session for a directory named `root`
- **THEN** the session SHALL be named `root-2` and the root session SHALL be untouched

#### Scenario: A recorded name whose session is gone
- **GIVEN** `my-repo-x` and `my-repo-x-2` are recorded, `my-repo-x-2` is live, and no tmux session or saved snapshot entry is named `my-repo-x`
- **WHEN** a caller starts a session for `/src/my repo.x`
- **THEN** the session SHALL be named `my-repo-x`, with a new record in place of the old row
- **AND** `my-repo-x-2` SHALL keep its record

#### Scenario: A name restore brings back
- **GIVEN** `abc` is recorded and held in the saved snapshot, and no tmux session `abc` exists yet
- **WHEN** a caller starts a session for a directory named `abc`
- **THEN** the session SHALL be named `abc-2` and the record of `abc` SHALL stay for restore
