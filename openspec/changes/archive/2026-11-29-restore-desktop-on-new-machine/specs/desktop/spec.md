## ADDED Requirements

### Requirement: restore desktop rebuilds a new machine in order

`tesseract restore desktop` SHALL open the record, fetching it from s3 when the local file is missing, and SHALL then run, in this order: the theme (install from the recorded source with `omarchy theme install` when `omarchy theme dir` names a missing directory, then `omarchy theme set` when the live theme still differs), the font, the background, the plugins, the Hyprland render and reload, and last `km apply`. When the theme directory already exists, `omarchy theme set` SHALL be enough. Restore MUST NOT restore secrets, the session sqlite, compositor state, windows, workspaces, `monitors.lua`, Omarchy toggles, plugin or theme source bytes, image bytes, or `apps.json`.

#### Scenario: A new machine comes back

- **GIVEN** a record with a theme and its source, a font, a background, a plugin, a bind, and a keyd config, and a machine with none of them
- **WHEN** the operator runs `tesseract restore desktop`
- **THEN** it MUST run `omarchy theme install`, `omarchy font set`, `omarchy theme bg set`, `omarchy plugin add`, and `omarchy restart hyprctl` in that order
- **AND** it MUST run `km apply` after all of them

#### Scenario: An installed theme is only set

- **GIVEN** the recorded theme's directory exists
- **WHEN** the operator runs `tesseract restore desktop`
- **THEN** it MUST run `omarchy theme set` and MUST NOT run `omarchy theme install`

### Requirement: restore desktop stops on a missing font

When `omarchy font list` does not hold the recorded font, restore MUST stop with an error naming the font, and MUST NOT run any later step, `km apply` included. It MUST NOT guess a package to install.

#### Scenario: The font is not installed

- **GIVEN** the record holds a font that `omarchy font list` does not print
- **WHEN** the operator runs `tesseract restore desktop`
- **THEN** the command MUST fail and name the font
- **AND** Hyprland MUST NOT be reloaded and `km apply` MUST NOT run

### Requirement: restore desktop needs the record first

When the local record is missing and `s3 get` fails for a reason other than not found, restore MUST fail before it runs Omarchy and MUST leave an existing `tesseract.lua` in place.

#### Scenario: An unreachable record

- **GIVEN** an existing `tesseract.lua`, no local record, and an s3 get that fails
- **WHEN** the operator runs `tesseract restore desktop`
- **THEN** the command MUST fail and `tesseract.lua` MUST be unchanged

### Requirement: restore desktop writes keyd.config only when absent

Restore SHALL write the recorded keyd config to `~/.config/km/keyd.config` only when that file is absent, and SHALL then run `km apply` last. An existing file MUST be kept. With no file and no recorded config, `km apply` SHALL be skipped.

#### Scenario: The keyd config comes back

- **GIVEN** a recorded keyd config and no `~/.config/km/keyd.config`
- **WHEN** the operator runs `tesseract restore desktop`
- **THEN** the file MUST hold the recorded text
- **AND** `km apply` MUST run after the Hyprland reload

#### Scenario: An edited keyd config stays

- **GIVEN** `~/.config/km/keyd.config` exists
- **WHEN** the operator runs `tesseract restore desktop`
- **THEN** the file MUST be unchanged and `km apply` MUST run
