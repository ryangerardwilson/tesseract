## ADDED Requirements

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
