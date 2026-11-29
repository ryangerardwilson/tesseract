## ADDED Requirements

### Requirement: The look is set through Omarchy and then recorded

`tesseract set theme <id>` SHALL run `omarchy theme set <id>`, `tesseract set font <name>` SHALL run `omarchy font set <name>`, and `tesseract set background <path>` SHALL run `omarchy theme bg set <path>`. Each SHALL write its row only after the Omarchy command exits 0, and a failed command MUST write nothing. The theme row SHALL hold the id Omarchy stores. The background row SHALL hold the resolved absolute path. `set` SHALL carry `TESSERACT_DESKTOP_APPLYING=1` on the Omarchy child.

#### Scenario: A refused theme is not recorded

- **GIVEN** `omarchy theme set` exits 1
- **WHEN** the operator runs `tesseract set theme "Tokyo Night"`
- **THEN** the command MUST fail
- **AND** the record MUST hold no theme

#### Scenario: A theme is recorded as Omarchy names it

- **WHEN** the operator runs `tesseract set theme "Tokyo Night"` and Omarchy succeeds
- **THEN** the record MUST hold theme `tokyo-night`

### Requirement: A theme can record where it installs from

`tesseract set theme <id> --from <git-url>` SHALL record the URL as the theme install source. When `omarchy theme dir <id>` names a directory that does not exist, it SHALL run `omarchy theme install <git-url>` first, and SHALL run `omarchy theme set <id>` only when the live theme still differs. A `--from` that is not a git URL MUST be refused. Setting another theme without `--from` SHALL clear the source.

#### Scenario: A missing theme is installed from its source

- **GIVEN** theme `ember` is not installed
- **WHEN** the operator runs `tesseract set theme ember --from https://github.com/example/omarchy-ember-theme.git`
- **THEN** tesseract MUST run `omarchy theme install` with that URL
- **AND** the record MUST hold theme `ember` and that source

### Requirement: apply desktop puts the look back

Apply SHALL compare the live theme, font, and background with their rows, in that order, and SHALL run `omarchy theme set`, `omarchy font set`, or `omarchy theme bg set` only for a value that differs. A value with no row MUST be left alone. A desktop that matches the record MUST NOT run any of those commands.

#### Scenario: Nothing changed

- **GIVEN** the live look matches the record
- **WHEN** `tesseract apply desktop` runs
- **THEN** it MUST NOT run `omarchy theme set`, `omarchy font set`, or `omarchy theme bg set`

#### Scenario: The menu changed the theme

- **GIVEN** the record holds theme `nord` and a background, and the menu switched to `tokyo-night` with its own background
- **WHEN** `tesseract apply desktop` runs
- **THEN** it MUST run `omarchy theme set nord` and then `omarchy theme bg set` with the recorded background
- **AND** it MUST NOT run `omarchy font set`
