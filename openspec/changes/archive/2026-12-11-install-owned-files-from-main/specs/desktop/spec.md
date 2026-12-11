## MODIFIED Requirements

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

### Requirement: list desktop prints the record

`tesseract list desktop` SHALL print every row of the record, one tab-separated line per row: `setting`, the name, and the value for each setting, then `plugin` with the id and source. Desktop commands MUST NOT prepare or touch tmux.

#### Scenario: An empty record prints nothing

- **GIVEN** the record has no rows
- **WHEN** the operator runs `tesseract list desktop`
- **THEN** it MUST print nothing and exit 0
- **AND** it MUST NOT run tmux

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

## REMOVED Requirements

### Requirement: Hyprland overrides are registered in the record

**Reason**: `~/.config/hypr/tesseract.lua` is a whole file tesseract owns, so its bytes live in git as `hypr/tesseract.lua`, not in the `hypr_override` table.

**Migration**: Edit `hypr/tesseract.lua` in the tesseract repo, land it on `origin/main`, and run `install.sh`. `register|unregister bind|layer` now fail and name that file.

### Requirement: apply desktop renders tesseract.lua

**Reason**: `apply desktop` no longer renders `tesseract.lua` from the record; `install.sh` installs it from git.

**Migration**: See "apply desktop guards hyprland.lua and leaves tesseract.lua".

### Requirement: A rejected render is rolled back

**Reason**: `apply desktop` writes no `tesseract.lua`, so there is no previous file to restore.

**Migration**: A bad `hypr/tesseract.lua` is fixed in git and installed again.

### Requirement: restore desktop writes keyd.config only when absent

**Reason**: The keyd config is a whole file tesseract owns; git holds it as `keyd/keyd.config` and the record no longer does.

**Migration**: See "restore desktop writes no keyd config".

## ADDED Requirements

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
