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

### Requirement: apply desktop installs the Omarchy hooks

Tesseract SHALL ship one hook script in its repository that runs `tesseract apply desktop`. `tesseract apply desktop` SHALL install it with `omarchy hook install <type> <file>` for the `post-update`, `theme-set`, and `font-set` hook types, only when the installed copy under `~/.config/omarchy/hooks/<type>.d/` is missing or differs. No hook SHALL snapshot the menu into the record or call `snapshot desktop`.

#### Scenario: Hooks are installed once

- **GIVEN** no tesseract hook is installed
- **WHEN** the operator runs `tesseract apply desktop` twice
- **THEN** `omarchy hook install` MUST run once for each of `post-update`, `theme-set`, and `font-set`
- **AND** each installed copy MUST equal the shipped script

### Requirement: An Omarchy update reapplies the record

The `post-update` hook SHALL run `tesseract apply desktop`, so `omarchy update`, which runs `omarchy-hook post-update`, puts the machine back to the record.

#### Scenario: The update hook applies

- **GIVEN** the hook is installed and tesseract is not applying
- **WHEN** Omarchy runs the hook
- **THEN** it MUST run `tesseract apply desktop`

### Requirement: A menu change is set back to the row

The `theme-set` and `font-set` hooks SHALL run `tesseract apply desktop`, so a theme or font picked in Omarchy's menu is set back to the recorded row. The hook MUST exit 0 at once when `TESSERACT_DESKTOP_APPLYING` is set or the applying lock file exists.

#### Scenario: The menu picks another theme

- **GIVEN** the record holds theme `nord` and the hooks are installed
- **WHEN** Omarchy's menu runs `omarchy theme set tokyo-night`
- **THEN** the hook MUST run `tesseract apply desktop` once
- **AND** that apply MUST set the live theme back to `nord`

#### Scenario: Apply does not chase its own write

- **GIVEN** the hooks are installed
- **WHEN** `tesseract apply desktop` or `tesseract set font` runs an Omarchy command that fires a hook
- **THEN** the hook MUST exit 0 without running tesseract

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

### Requirement: apply theme writes a theme directory onto the live copies

`tesseract apply theme [<dir>]` SHALL read the theme directory `<dir>`, `./theme` when none is named, and SHALL refuse, writing nothing, a directory without `colors.toml` or one holding a symlink or any file that is not regular. It SHALL skip `.git`. It SHALL write every file of the theme, with its mode, onto `~/.config/omarchy/themes/tesseract`, and, while `theme.name` in `~/.local/state/omarchy/current` is `tesseract`, onto `~/.local/state/omarchy/current/theme`. While another theme is live it MUST NOT write the current copy. A file whose bytes and mode already match SHALL NOT be rewritten, and files a destination holds that the theme does not SHALL stay. It MUST NOT run `install.sh` or `omarchy theme set`, and SHALL hold the apply lock while it writes. When the background link resolves to one of the theme's files in the current copy, it SHALL run `omarchy shell background setInstant <path>` with `TESSERACT_DESKTOP_APPLYING=1`; any other background SHALL be left alone.

#### Scenario: A theme edit reaches the screen

- **GIVEN** tesseract is the live theme and the background link points at `backgrounds/0-mono-dark.png` in the current copy
- **WHEN** the operator runs `tesseract apply theme <dir>` with a changed `alacritty.toml` and background
- **THEN** both copies SHALL hold the new files, the generated files of the current copy SHALL stay
- **AND** `omarchy shell background setInstant` SHALL run with that path

#### Scenario: Another theme is live

- **GIVEN** `tokyo-night` is the live theme
- **WHEN** the operator runs `tesseract apply theme <dir>`
- **THEN** only `~/.config/omarchy/themes/tesseract` SHALL be written and no Omarchy command SHALL run

#### Scenario: A directory that is not a theme

- **WHEN** the operator runs `tesseract apply theme <dir>` on a directory without `colors.toml`, or with a symlink in it
- **THEN** the command SHALL fail and nothing SHALL be written

