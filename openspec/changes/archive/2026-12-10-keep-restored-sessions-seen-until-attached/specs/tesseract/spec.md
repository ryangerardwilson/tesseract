## MODIFIED Requirements

### Requirement: Quickshell list reports unseen agent work

`tesseract quickshell list` SHALL report `agent_unseen` (`0` or `1`) on every session object. It MUST be `1` only when `agent_total` is above 0, `agent_working` is 0, and the session's saved `agent_settled_at` is later than its saved `agent_seen_at`. Each list poll MUST set `agent_seen_at` to the current unix second while the session is attached and leave it unchanged while detached, except under the restore rule below. Restoring a session MUST mark it seen at that moment: `agent_seen_at` MUST become at least `agent_settled_at`. A restart MUST treat the sessions it restored as seen until the operator attaches them: until a list poll sees a restored session attached, work that starts and stops in it MUST NOT make it unseen and `agent_seen_at` MUST stay at least `agent_settled_at`, because the working state saved before the restore and the work its agents do while they come back up detached are part of the restore. An idle poll MUST NOT end the restore. The list poll that first sees a restored session attached MUST end the restore and set `agent_seen_at` to that poll's time. After that, work that starts and stops while the session is detached MUST be unseen as usual. Restore MUST NOT change the agent values of a session it did not restore. It MUST set `agent_settled_at` to the current unix second when the session goes from working to not working, MUST NOT move it on later idle polls, and MUST clear it when the session has no agent panes. Both values MUST live with the session in the tesseract sqlite snapshot, and a snapshot rewrite MUST keep the values the list poll already recorded.

#### Scenario: Work finishes while detached

- **GIVEN** a detached session whose agent was working on the previous list poll
- **WHEN** a list poll sees no agent working in that session
- **THEN** `agent_settled_at` MUST become the poll time
- **AND** that session MUST report `agent_unseen` 1

#### Scenario: Work finishes while attached

- **GIVEN** an attached session whose agent was working on the previous list poll
- **WHEN** a list poll sees no agent working in that session
- **THEN** `agent_seen_at` MUST be at least `agent_settled_at`
- **AND** that session MUST report `agent_unseen` 0

#### Scenario: Attaching after the work settled

- **GIVEN** a session that reports `agent_unseen` 1
- **WHEN** the operator attaches it and the next list poll runs
- **THEN** that session MUST report `agent_unseen` 0

#### Scenario: Working wins

- **GIVEN** a session with an earlier `agent_settled_at` later than its `agent_seen_at`
- **WHEN** a list poll sees an agent working in that session
- **THEN** that session MUST report `agent_unseen` 0

#### Scenario: A restart restores sessions

- **GIVEN** saved sessions whose agents were working when the computer shut down
- **WHEN** restore brings them back detached, a list poll sees their agents idle while they start, a later list poll sees them working, and a later list poll sees them idle again
- **THEN** each restored session MUST report `agent_unseen` 0
- **AND** a saved session that restore skipped because it was already live MUST keep reporting its own `agent_unseen`

#### Scenario: Work settles after a restore

- **GIVEN** a restored session that a list poll has seen attached since the restore
- **WHEN** its agent works and then stops while the session is detached
- **THEN** that session MUST report `agent_unseen` 1

#### Scenario: Attaching ends a restore

- **GIVEN** a restored session that no list poll has seen attached since the restore
- **WHEN** a list poll sees it attached
- **THEN** that poll MUST end the restore and set `agent_seen_at` to the poll time
- **AND** that session MUST report `agent_unseen` 0

#### Scenario: A snapshot rewrites the session rows

- **GIVEN** a list poll has recorded `agent_settled_at` and `agent_seen_at` for a session
- **WHEN** a snapshot rewrites the session table
- **THEN** both values MUST be unchanged afterwards
