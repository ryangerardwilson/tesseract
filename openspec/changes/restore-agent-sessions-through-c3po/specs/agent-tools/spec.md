## ADDED Requirements

### Requirement: Agent settings files are read-only inside a sandbox

The agent settings files `tesseract tool` writes (`~/.grok/config.toml`, `~/.grok/pager.toml`, `~/.claude/settings.json`, `~/.claude/keybindings.json`, and `~/.codex/config.toml`) SHALL be read-only inside a harness sandbox. `tesseract tool` SHALL write them only from outside a sandbox. A write to one of them from inside a sandbox MUST fail and MUST leave the file unchanged. This requirement MUST NOT assign an owner to any of those files.

#### Scenario: An agent cannot change its own settings

- **GIVEN** an agent running inside a harness sandbox
- **WHEN** it writes `~/.claude/settings.json`
- **THEN** the write MUST fail
- **AND** the file MUST be unchanged

#### Scenario: The operator applies from outside

- **GIVEN** the operator's shell is not inside a sandbox
- **WHEN** the operator runs `tesseract tool apply codex`
- **THEN** the owned keys in `~/.codex/config.toml` SHALL be written as today
