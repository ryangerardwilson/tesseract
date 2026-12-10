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

