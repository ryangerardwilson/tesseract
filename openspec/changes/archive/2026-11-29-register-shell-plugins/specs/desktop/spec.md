## ADDED Requirements

### Requirement: Shell plugins are registered with their source

`tesseract register plugin <id> <source>` SHALL write a `shell_plugin` row with the id and the source the operator passes, a git URL or a local path. A local path SHALL be stored absolute. A registration without a source MUST be refused. `tesseract unregister plugin <id>` SHALL remove the row and MUST fail when the record has none. Neither SHALL run Omarchy.

#### Scenario: A plugin is recorded

- **WHEN** the operator runs `tesseract register plugin acme.weather https://github.com/acme/omarchy-weather.git`
- **THEN** `tesseract list desktop` MUST print the plugin with that source

### Requirement: apply desktop enables plugins through Omarchy

Apply SHALL read `omarchy plugin list --json`. A recorded plugin Omarchy lists as disabled SHALL be enabled with `omarchy plugin enable <id>`. A recorded plugin Omarchy does not list SHALL be added from its git URL with `omarchy plugin add <git-url> --enable --yes`, and MUST be listed afterward. A plugin already enabled MUST be left alone. A plugin with a local path source that Omarchy does not list MUST be reported as an error. Tesseract MUST NOT clone, copy, or modify a plugin checkout. A failing plugin MUST NOT stop the other plugins or the Hyprland step.

#### Scenario: Enable and add

- **GIVEN** `acme.clock` is listed and disabled, `acme.radio` is listed and enabled, and `acme.weather` is not listed and has a git URL
- **WHEN** `tesseract apply desktop` runs
- **THEN** it MUST run `omarchy plugin enable acme.clock` and `omarchy plugin add <url> --enable --yes` for `acme.weather`
- **AND** it MUST NOT run Omarchy for `acme.radio`

#### Scenario: A local plugin Omarchy does not know

- **GIVEN** `acme.clock` is recorded from a local path and Omarchy does not list it
- **WHEN** `tesseract apply desktop` runs
- **THEN** the command MUST fail and name `acme.clock`
- **AND** `tesseract.lua` MUST still be rendered
