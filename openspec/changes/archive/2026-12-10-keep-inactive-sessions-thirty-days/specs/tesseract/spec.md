## ADDED Requirements

### Requirement: Inactive sessions are dropped after 30 days
Snapshot and restore SHALL drop a tmux session from the saved snapshot, and SHALL kill it when it is live and detached, only when it has not been accessed for more than 30 days. An attached session, the `index` session, and the `root` session SHALL never be dropped or killed for inactivity. Last-access time SHALL persist across tmux server restarts. Tesseract SHALL NOT delete any file outside its own session snapshot for inactivity.

#### Scenario: A session idle for 29 days stays
- **GIVEN** a detached session last accessed 29 days ago
- **WHEN** tesseract snapshots sessions
- **THEN** the session SHALL still exist and SHALL be in the snapshot

#### Scenario: A session idle for 31 days is dropped
- **GIVEN** a detached session last accessed 31 days ago
- **WHEN** tesseract snapshots sessions
- **THEN** the session SHALL be killed and SHALL NOT be in the snapshot

#### Scenario: Root and index are kept
- **GIVEN** the detached `root` and `index` sessions were last accessed 31 days ago
- **WHEN** tesseract snapshots or restores sessions
- **THEN** both SHALL still exist and SHALL be in the snapshot
