## ADDED Requirements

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
