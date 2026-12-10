## ADDED Requirements

### Requirement: Each pane of a managed session is a stamped peer
Every pane of a managed session SHALL carry a peer id from `c3po harness peer open`, with `--root` in the root session, as the tmux pane option `@peer_id`. A pane SHALL be stamped when `manage session`, `add pane`, or `enforce row` finds it without one. A pane running only a shell SHALL still be stamped and SHALL count for position.

#### Scenario: A new pane is stamped
- **GIVEN** `abc` is managed
- **WHEN** the operator runs `tesseract add pane abc`
- **THEN** the new pane SHALL carry a peer id that c3po printed

### Requirement: An address resolves to a peer id at send time
`tesseract resolve peer <session> <position>` SHALL print the peer id of the pane at that position, 1 being the leftmost, read from tmux's live left-to-right order. It SHALL fail when the session is not a live managed session or has no pane at that position. `tesseract resolve pane <pane-id>` SHALL print the pane's peer id and SHALL fail outside a managed session. Position SHALL NOT be stored.

#### Scenario: An address moves when a pane closes
- **GIVEN** `abc` has peers p1, p2, p3 from left to right
- **WHEN** the pane of p2 is closed
- **THEN** `tesseract resolve peer abc 2` SHALL print p3
- **AND** `tesseract resolve peer abc 3` SHALL fail

### Requirement: A peer id survives snapshot and restore
The pane snapshot SHALL keep `harness_session_id`, `worktree`, `scratch_dir`, and `leases` and SHALL add `peer_id`. Restore SHALL stamp each saved `peer_id` on the pane it makes for it, and `restore sessions` and `attach session` SHALL put each managed record's options, hooks, and row back on its live session without opening new peers for restored panes.

#### Scenario: Restore keeps the ids
- **GIVEN** `abc` has peers p1 and p2 and a snapshot was taken
- **WHEN** `abc` is killed and the saved sessions are restored
- **THEN** `tesseract resolve peer abc 1` SHALL print p1 and `abc 2` SHALL print p2
- **AND** no new peer SHALL be opened
