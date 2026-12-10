# tesseract Specification

## Purpose

Define the public tesseract command: a tmux session browser whose snapshots persist through nebula.
## Requirements
### Requirement: Session snapshots persist through nebula

Tesseract SHALL store session snapshots in a sqlite file it owns, `$XDG_RUNTIME_DIR/tesseract/tesseract.sqlite`, and SHALL back that file up through nebula's `s3` command to `s3://backups/tesseract.sqlite` after a snapshot that saves at least one session. It MUST NOT call nebula's `sql` command. A missing local file SHALL be fetched from s3 before it is opened. The shared code lives in `internal/appdb`.

#### Scenario: A snapshot is written

- **GIVEN** `s3` from nebula is on `PATH`
- **WHEN** tesseract saves a session snapshot
- **THEN** it MUST write the sqlite file `tesseract.sqlite` under the runtime directory
- **AND** it MUST put that file to `s3://backups/tesseract.sqlite`
- **AND** it MUST NOT call `sql`

### Requirement: km is the tesseract binary

The public command `km` SHALL invoke the tesseract binary for keyd sticky-keys actions. There MUST NOT be a separate km product.

#### Scenario: km reports the tesseract version

- **GIVEN** `km` is the installed tesseract binary
- **WHEN** the operator runs `km version`
- **THEN** it MUST print the tesseract version

### Requirement: musica is the tesseract binary

The public command `musica` SHALL invoke the tesseract binary for the player. `tesseract musica` SHALL run that same player. There MUST NOT be a separate musica product or checkout.

#### Scenario: musica reports the tesseract version

- **GIVEN** `musica` is the installed tesseract binary
- **WHEN** the operator runs `musica version`
- **THEN** it MUST print the tesseract version

#### Scenario: The player stays in this module

- **GIVEN** the operator runs `musica serve` or `tesseract musica serve`
- **WHEN** the player command runs
- **THEN** it MUST run from the tesseract binary
- **AND** `github.com/ryangerardwilson/tesseract/player` MUST be the public `Run` package

### Requirement: A successful km apply is recorded

After `km apply` or `tesseract km apply` returns 0, tesseract SHALL store the text of `~/.config/km/keyd.config` in the desktop record. The recording SHALL happen in `internal/cli`, after `keyd.Runner.Run` returns 0. The keyd package MUST import no module package. A failed km apply MUST NOT be recorded.

#### Scenario: km apply is recorded

- **GIVEN** `~/.config/km/keyd.config` holds 22 bytes
- **WHEN** `tesseract km apply` succeeds
- **THEN** `tesseract list desktop` MUST print `setting	keyd_config	22 bytes`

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

### Requirement: tesseract reboot saves before it reboots
`tesseract reboot` SHALL save, in this order: the session snapshot `tesseract snapshot sessions` writes, followed by an s3 upload of each of tesseract's own runtime databases whose put error is checked; `nebula keep sweep`; and `nebula keep flush` with a wait longer than keep's 20 second default, followed by `nebula keep status`. It SHALL NOT add keep targets or name a host, bucket, or keep path list. When any step fails, or any name keep tracks is not caught up when the wait ends, it SHALL print what failed, naming each lagging database, and SHALL NOT reboot. After a clean save it SHALL print one line naming the session snapshot and each saved database, then run `sync` and `systemctl reboot`. It SHALL NOT force a reboot; a refused `systemctl reboot` SHALL be reported with a non-zero exit. It SHALL NOT print file contents, tokens, or rows.

#### Scenario: A failed snapshot stops the reboot
- **GIVEN** the session snapshot or its upload fails
- **WHEN** the operator runs `tesseract reboot`
- **THEN** the failure SHALL be printed, nebula SHALL NOT be called, and the machine SHALL NOT reboot

#### Scenario: A lagging database stops the reboot
- **GIVEN** `nebula keep status` still shows `nlp` as not `ok` after the flush wait
- **WHEN** the operator runs `tesseract reboot`
- **THEN** `nlp` SHALL be printed and the machine SHALL NOT reboot

#### Scenario: A clean save reboots
- **GIVEN** the snapshot is uploaded and every keep name is `ok` after the flush
- **WHEN** the operator runs `tesseract reboot`
- **THEN** it SHALL print what was saved, run `sync`, and then run `systemctl reboot`

#### Scenario: A refused reboot is reported
- **GIVEN** a clean save and polkit refuses `systemctl reboot`
- **WHEN** the operator runs `tesseract reboot`
- **THEN** it SHALL say the reboot was refused and exit non-zero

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

