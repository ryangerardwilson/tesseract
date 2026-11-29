# desktop Specification

## Purpose
Define the desktop record: the theme, font, background, Hyprland overrides, and shell plugins the operator configures through tesseract. The record is the source of truth, and tesseract performs each change through the Omarchy CLI.
## Requirements
### Requirement: The desktop record is its own database

Tesseract SHALL keep the desktop record in the sqlite database `tesseract-desktop` at `$XDG_RUNTIME_DIR/tesseract-desktop/tesseract-desktop.sqlite`, backed up to `s3://backups/tesseract-desktop.sqlite`. The record MUST be separate from the session database `tesseract.sqlite`. It SHALL hold the tables `desktop_setting` (the theme, font, background, and optional theme install source), `hypr_override` (binds and layer rules), and `shell_plugin` (id and source). The record is the source of truth for the desktop.

#### Scenario: The record lives beside the session database

- **GIVEN** `XDG_RUNTIME_DIR` is set
- **WHEN** a desktop command writes the record
- **THEN** it MUST write `$XDG_RUNTIME_DIR/tesseract-desktop/tesseract-desktop.sqlite`
- **AND** it MUST NOT open the session database `tesseract.sqlite`

### Requirement: The record is published after a write

After a write that leaves at least one row in the record, tesseract SHALL put the file to `s3://backups/tesseract-desktop.sqlite`. A failed put MUST be reported on stderr and MUST NOT roll back the local write. An empty record MUST NOT be published. When `SQLX_ROOT` is set, the record SHALL live under `$SQLX_ROOT/data` and s3 MUST NOT be called.

#### Scenario: A failed put keeps the write

- **GIVEN** s3 refuses the put
- **WHEN** a desktop command writes a row
- **THEN** the command MUST succeed
- **AND** stderr MUST name the failed put
- **AND** the row MUST remain in the local record

#### Scenario: An empty record is not published

- **GIVEN** the record has no rows
- **WHEN** the operator runs `tesseract list desktop`
- **THEN** tesseract MUST NOT put the file to s3

#### Scenario: SQLX_ROOT skips s3

- **GIVEN** `SQLX_ROOT` is set
- **WHEN** a desktop command writes a row
- **THEN** the record MUST be `$SQLX_ROOT/data/tesseract-desktop.sqlite`
- **AND** s3 MUST NOT be called

### Requirement: A missing record is fetched from s3

When the local record file is missing, tesseract SHALL run `s3 get s3://backups/tesseract-desktop.sqlite` before it opens the record. When s3 answers not found, tesseract SHALL create a fresh record. Any other get error MUST fail the command without creating a file.

#### Scenario: The record comes back from s3

- **GIVEN** the local record is missing and s3 holds a record
- **WHEN** the operator runs `tesseract list desktop`
- **THEN** it MUST print the rows s3 held

#### Scenario: Another get error creates nothing

- **GIVEN** the local record is missing and `s3 get` fails with an error other than not found
- **WHEN** a desktop command opens the record
- **THEN** the command MUST fail with that error
- **AND** no record file MUST exist afterward

### Requirement: list desktop prints the record

`tesseract list desktop` SHALL print every row of the record, one tab-separated line per row: `setting`, the name, and the value for each setting, then `bind` or `layer` with the key and value, then `plugin` with the id and source. Desktop commands MUST NOT prepare or touch tmux.

#### Scenario: An empty record prints nothing

- **GIVEN** the record has no rows
- **WHEN** the operator runs `tesseract list desktop`
- **THEN** it MUST print nothing and exit 0
- **AND** it MUST NOT run tmux

### Requirement: snapshot desktop bootstraps the look

`tesseract snapshot desktop` SHALL read the live theme from `~/.local/state/omarchy/current/theme.name`, the live font from `omarchy font current`, and the live background from the resolved link `~/.local/state/omarchy/current/background`, and SHALL write those three into the record. A value it cannot read MUST fail the command before the record is written. A changed theme MUST clear the recorded theme install source. It is the bootstrap command. No hook SHALL call it.

#### Scenario: The live look becomes the record

- **GIVEN** Omarchy shows theme `tokyo-night`, font `JetBrainsMono Nerd Font`, and a background image
- **WHEN** the operator runs `tesseract snapshot desktop`
- **THEN** `tesseract list desktop` MUST print those three settings

#### Scenario: An unreadable value writes nothing

- **GIVEN** `omarchy font current` prints nothing
- **WHEN** the operator runs `tesseract snapshot desktop`
- **THEN** the command MUST fail
- **AND** the record MUST NOT be written

