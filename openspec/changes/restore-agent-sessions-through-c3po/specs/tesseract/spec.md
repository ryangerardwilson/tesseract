## ADDED Requirements

### Requirement: Restore emits the agent commands and leaves launching to c3po

Restore SHALL keep emitting the agent commands it emits today: `codex resume <thread_id>` for a Codex pane, `codex --profile <profile> resume <thread_id>` for a Codex pane saved with a profile, and `grok --resume <session-id>` for a Grok pane, run the same way and with the same shell fallback. Tesseract MUST NOT start the broker, MUST NOT exec `c3po` to launch an agent, and MUST NOT rewrite those commands to name `c3po`. When the harness PATH shims are installed, the bare `codex` and `grok` in those commands SHALL resolve to `c3po codex` and `c3po grok` without a change to the command tesseract emits.

#### Scenario: A Codex pane is restored through the shim

- **GIVEN** a snapshot holds a Codex pane with thread id T
- **AND** the harness PATH shims are installed
- **WHEN** tesseract restores the session
- **THEN** the pane command MUST name `codex resume T`
- **AND** the command MUST NOT name `c3po`
- **AND** the agent SHALL start through `c3po codex`

#### Scenario: A Grok pane keeps its command

- **GIVEN** a snapshot holds a Grok pane with session id G
- **WHEN** tesseract restores the session
- **THEN** the pane command MUST name `grok --resume G`
- **AND** tesseract MUST NOT start the broker

### Requirement: A restored agent pane is the same harness Session

A restored agent pane SHALL return to the same harness Session it had when the snapshot was taken: the same worktree, the same scratch directory, and the same leases. The harness session id SHALL be stored where tesseract's snapshot can return it. The Session's scratch directory SHALL live on disk, not in memory, so it survives a restart. Tesseract MUST NOT change snapshot storage to do this.

#### Scenario: A restart keeps the Session

- **GIVEN** a Codex pane ran in harness Session S with worktree W and scratch directory D
- **AND** the machine restarted after a snapshot
- **WHEN** tesseract restores the pane
- **THEN** the agent SHALL run in Session S
- **AND** its worktree SHALL be W and its scratch directory D, with D's files intact
- **AND** S's unreleased leases SHALL still be S's

### Requirement: A broker window is an ordinary pane

A tmux window the broker opens for a child Session SHALL be an ordinary pane to tesseract: it SHALL be listed, attached, and snapshotted like any other pane of its kind. Tesseract MUST NOT spawn an agent, MUST NOT ask the broker for a child Session, and MUST NOT open a window on the broker's behalf.

#### Scenario: A worker window is listed and saved

- **GIVEN** the broker opened a tmux window for a child Session
- **WHEN** tesseract lists sessions and takes a snapshot
- **THEN** the window SHALL be listed and saved as an ordinary pane
- **AND** tesseract SHALL NOT have started that agent
