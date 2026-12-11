# desktop Specification

## Purpose
Define the desktop record: the theme, font, background, and shell plugins the operator configures through tesseract. The record is the source of truth for them, and tesseract performs each change through the Omarchy CLI. Hyprland binds and layer rules and the keyd config are whole files tesseract owns; git holds them, not the record.
## Requirements
### Requirement: The desktop record is its own database

Tesseract SHALL keep the desktop record in the sqlite database `tesseract-desktop` at `$XDG_RUNTIME_DIR/tesseract-desktop/tesseract-desktop.sqlite`, backed up to `s3://backups/tesseract-desktop.sqlite`. The record MUST be separate from the session database `tesseract.sqlite`. It SHALL hold the tables `desktop_setting` (the theme, font, background, and optional theme install source) and `shell_plugin` (id and source). It MUST NOT hold Hyprland binds or layer rules or the keyd config: those are whole files tesseract owns, and git holds them. Opening a record that still holds the `hypr_override` table or a `keyd_config` setting SHALL drop them and publish the file. The record is the source of truth for the look and the plugins.

#### Scenario: The record lives beside the session database

- **GIVEN** `XDG_RUNTIME_DIR` is set
- **WHEN** a desktop command writes the record
- **THEN** it MUST write `$XDG_RUNTIME_DIR/tesseract-desktop/tesseract-desktop.sqlite`
- **AND** it MUST NOT open the session database `tesseract.sqlite`

#### Scenario: An older record loses the moved rows

- **GIVEN** a record with a plugin, a `hypr_override` table holding a bind, and a `keyd_config` setting
- **WHEN** the operator runs `tesseract list desktop`
- **THEN** it MUST print only the plugin
- **AND** the `hypr_override` table MUST be gone and the file MUST be put to s3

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

`tesseract list desktop` SHALL print every row of the record, one tab-separated line per row: `setting`, the name, and the value for each setting, then `plugin` with the id and source. Desktop commands MUST NOT prepare or touch tmux.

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
- **AND** `hyprland.lua` MUST still end with the guard line

### Requirement: restore desktop rebuilds a new machine in order

`tesseract restore desktop` SHALL open the record, fetching it from s3 when the local file is missing, and SHALL then run, in this order: the theme (install from the recorded source with `omarchy theme install` when `omarchy theme dir` names a missing directory, then `omarchy theme set` when the live theme still differs), the font, the background, the plugins, the Hyprland guard line and its reload, and last `km apply` from the working directory's tesseract checkout. When the theme directory already exists, `omarchy theme set` SHALL be enough. Restore MUST NOT restore secrets, the session sqlite, compositor state, windows, workspaces, `monitors.lua`, Omarchy toggles, plugin or theme source bytes, image bytes, `apps.json`, `tesseract.lua`, or a keyd config.

#### Scenario: A new machine comes back

- **GIVEN** a record with a theme and its source, a font, a background, and a plugin, a machine with none of them, and a working directory that is a tesseract checkout on `origin/main`
- **WHEN** the operator runs `tesseract restore desktop`
- **THEN** it MUST run `omarchy theme install`, `omarchy font set`, `omarchy theme bg set`, `omarchy plugin add`, and `omarchy restart hyprctl` in that order
- **AND** it MUST run `km apply` of the checkout's `keyd/keyd.config` after all of them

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

### Requirement: apply theme writes a theme directory onto the live copies

`tesseract apply theme [<dir>]` SHALL read the theme directory `<dir>`, `./theme` when none is named, and SHALL refuse, writing nothing, a directory without `colors.toml` or one holding a symlink or any file that is not regular. It SHALL then refuse, writing nothing, unless `<dir>` is inside a git worktree, `<dir>` has no uncommitted or untracked change, and the worktree's HEAD is an ancestor of `origin/main`. A copied directory with no git metadata MUST be refused. The gate is cleanliness and ancestry only; it MUST NOT demand a version change. It SHALL skip `.git`. It SHALL write every file of the theme, with its mode, onto `~/.config/omarchy/themes/tesseract`, and, while `theme.name` in `~/.local/state/omarchy/current` is `tesseract`, onto `~/.local/state/omarchy/current/theme`. While another theme is live it MUST NOT write the current copy. A file whose bytes and mode already match SHALL NOT be rewritten, and files a destination holds that the theme does not SHALL stay. It MUST NOT run `install.sh` or `omarchy theme set`, and SHALL hold the apply lock while it writes. When the background link resolves to one of the theme's files in the current copy, it SHALL run `omarchy shell background setInstant <path>` with `TESSERACT_DESKTOP_APPLYING=1`; any other background SHALL be left alone.

#### Scenario: A theme edit reaches the screen

- **GIVEN** tesseract is the live theme, the background link points at `backgrounds/0-mono-dark.png` in the current copy, and `<dir>` is committed in a checkout whose HEAD is `origin/main`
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

#### Scenario: A copied theme is refused

- **GIVEN** `<dir>` is a theme directory outside any git worktree
- **WHEN** the operator runs `tesseract apply theme <dir>`
- **THEN** the command SHALL fail and nothing SHALL be written

#### Scenario: An uncommitted or unlanded theme is refused

- **GIVEN** `<dir>` has an uncommitted edit, or its checkout's HEAD is a commit `origin/main` does not contain
- **WHEN** the operator runs `tesseract apply theme <dir>`
- **THEN** the command SHALL fail and nothing SHALL be written

### Requirement: Hyprland binds and layer rules live in git

The source of `~/.config/hypr/tesseract.lua` SHALL be `hypr/tesseract.lua` in the tesseract repo, and `install.sh` SHALL install it. `tesseract register bind`, `register layer`, `unregister bind`, and `unregister layer` MUST fail with an error that names `hypr/tesseract.lua`, and MUST NOT write the record, edit any Hyprland file, or run Omarchy. `register plugin` and `unregister plugin` are unchanged.

#### Scenario: A bind registration is refused

- **GIVEN** `~/.config/hypr/hyprland.lua` exists
- **WHEN** the operator runs `tesseract register bind "SUPER + E" nautilus`
- **THEN** the command MUST fail and name `hypr/tesseract.lua`
- **AND** no record file MUST be written and `hyprland.lua` MUST be unchanged

### Requirement: apply desktop guards hyprland.lua and leaves tesseract.lua

`tesseract apply desktop` SHALL append `if package.searchpath("hypr.tesseract", package.path) then require("hypr.tesseract") end` to the end of `hyprland.lua` only when that line is missing, then reload through `omarchy restart hyprctl` and run `hyprctl configerrors`, failing with any errors it prints. It MUST NOT reload when the line is already there. It MUST NOT create, write, or remove `tesseract.lua`, MUST NOT create a missing `hyprland.lua`, MUST NOT render `bindings.conf` or `hyprland.conf` mirrors, and MUST NOT run `km apply`.

#### Scenario: The entry is guarded once

- **GIVEN** an installed `tesseract.lua` and a `hyprland.lua` without the guard
- **WHEN** the operator runs `tesseract apply desktop` twice
- **THEN** `hyprland.lua` MUST end with the guard line exactly once
- **AND** Hyprland MUST be reloaded once
- **AND** `tesseract.lua` MUST be unchanged

#### Scenario: No tesseract.lua is created

- **GIVEN** no `tesseract.lua`
- **WHEN** the operator runs `tesseract apply desktop`
- **THEN** `tesseract.lua` MUST still not exist

### Requirement: restore desktop writes no keyd config

Restore MUST NOT write `~/.config/km/keyd.config` or any other keyd config. Its last step SHALL be `km apply` from the working directory's checkout, which installs `keyd/keyd.config` only from a clean commit on `origin/main`. A refused `km apply` SHALL fail the restore after the other steps ran.

#### Scenario: Restore outside a checkout

- **GIVEN** the working directory is not inside a git worktree
- **WHEN** the operator runs `tesseract restore desktop`
- **THEN** the command MUST fail naming `km apply`
- **AND** nothing MUST be installed under `/etc/keyd`

