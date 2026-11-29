## ADDED Requirements

### Requirement: Hyprland overrides are registered in the record

`tesseract register bind <chord> <command...>` SHALL write a `hypr_override` bind row for the chord, and `tesseract register layer <namespace> <rule...>` SHALL write a layer row for the namespace, replacing a row with the same key. Each rule word MUST be `key=value`. `tesseract unregister bind <chord>` and `tesseract unregister layer <namespace>` SHALL remove the row and MUST fail when the record has none. Register and unregister MUST NOT edit the live Hyprland files or run Omarchy.

#### Scenario: A bind waits for apply

- **GIVEN** `~/.config/hypr/hyprland.lua` exists
- **WHEN** the operator runs `tesseract register bind "SUPER + E" nautilus`
- **THEN** `tesseract list desktop` MUST print the bind
- **AND** `hyprland.lua` MUST be unchanged and `tesseract.lua` MUST NOT exist

#### Scenario: A rule that is not key=value is refused

- **WHEN** the operator runs `tesseract register layer widget-chrome blur`
- **THEN** the command MUST fail and write nothing

### Requirement: apply desktop renders tesseract.lua

`tesseract apply desktop` SHALL render `~/.config/hypr/tesseract.lua` from the `hypr_override` rows, one `o.rebind` call per bind and one `hl.layer_rule` call per layer. It SHALL append `if package.searchpath("hypr.tesseract", package.path) then require("hypr.tesseract") end` to the end of `hyprland.lua` only when that line is missing. It SHALL reload through `omarchy restart hyprctl` and then run `hyprctl configerrors`. It MUST NOT reload when neither file changes. It MUST NOT render `bindings.conf` or `hyprland.conf` mirrors, MUST NOT create a missing `hyprland.lua`, and MUST NOT run `km apply`.

#### Scenario: Overrides are rendered and the entry is guarded once

- **GIVEN** a bind row and a layer row
- **WHEN** the operator runs `tesseract apply desktop` twice
- **THEN** `tesseract.lua` MUST hold the `o.rebind` and `hl.layer_rule` calls
- **AND** `hyprland.lua` MUST end with the guard line exactly once
- **AND** Hyprland MUST be reloaded once

#### Scenario: A removed override leaves the file

- **GIVEN** an applied bind
- **WHEN** the operator unregisters it and applies again
- **THEN** `tesseract.lua` MUST hold no `o.rebind` call

### Requirement: A rejected render is rolled back

When `hyprctl configerrors` prints anything after the reload, apply SHALL restore the previous `tesseract.lua`, or remove a first render, reload again, and fail with the errors.

#### Scenario: Hyprland rejects the new file

- **GIVEN** a previous `tesseract.lua` and a bind Hyprland rejects
- **WHEN** the operator runs `tesseract apply desktop`
- **THEN** the command MUST fail and print the config errors
- **AND** `tesseract.lua` MUST hold the previous text
- **AND** Hyprland MUST be reloaded a second time

### Requirement: apply desktop marks its own writes

Apply SHALL set `TESSERACT_DESKTOP_APPLYING=1` on every Omarchy child and SHALL hold the lock file `$XDG_RUNTIME_DIR/tesseract-desktop/applying` for its whole run. A lock held by a live process MUST fail the command. A lock whose process is gone SHALL be taken over. Apply MUST remove the lock when it returns.

#### Scenario: The reload runs under the lock

- **WHEN** the operator runs `tesseract apply desktop`
- **THEN** `omarchy restart hyprctl` MUST run with `TESSERACT_DESKTOP_APPLYING=1` while the lock exists
- **AND** the lock MUST be gone afterward

#### Scenario: A second apply waits its turn

- **GIVEN** a live process holds the lock
- **WHEN** the operator runs `tesseract apply desktop`
- **THEN** the command MUST fail without changing any file

### Requirement: apply desktop needs the record first

Apply SHALL open the record before it changes anything. When the local record is missing and `s3 get` fails for a reason other than not found, apply MUST fail and MUST leave an existing `tesseract.lua` in place.

#### Scenario: An unreachable record changes nothing

- **GIVEN** an existing `tesseract.lua`, no local record, and an s3 get that fails
- **WHEN** the operator runs `tesseract apply desktop`
- **THEN** the command MUST fail
- **AND** `tesseract.lua` MUST be unchanged and Omarchy MUST NOT run
