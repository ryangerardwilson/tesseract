# agent-tools Specification

## Purpose
Define the agent tool record: the Grok, Claude, and Codex theme and key settings tesseract owns in each tool's own files, kept apart from the desktop record and from Omarchy.
## Requirements
### Requirement: The tool commands are the only writer of owned tool keys

`tesseract tool` SHALL be the only writer the operator uses for the theme and key settings tesseract owns inside Grok, Claude, and Codex files that the tool also writes. The owned keys SHALL be exactly: in `~/.grok/config.toml`, `[ui] theme`, `[ui] vim_mode`, and `[features] terminal_theme`; in `~/.grok/pager.toml`, `[scrollback.blocks.prompt] bg`; in `~/.claude/settings.json`, `theme` and `tui`; in `~/.codex/config.toml`, the top-level `theme` and the tables `[tui.keymap.global]`, `[tui.keymap.composer]`, and `[tui.keymap.pager]`. `~/.claude/keybindings.json` is a whole file tesseract owns: its source SHALL be `claude/keybindings.json` in the tesseract repo, installed by `install.sh`, and no tool command SHALL read or write it. `tesseract set theme` SHALL remain the Omarchy theme. The tool commands MUST NOT go through `tesseract set theme`, the desktop record, or any Omarchy command, and the desktop parser MUST reject them.

#### Scenario: set theme stays the Omarchy theme

- **GIVEN** the operator runs `tesseract set theme tokyo-night`
- **WHEN** the command runs
- **THEN** it MUST set the Omarchy theme
- **AND** it MUST NOT write any Grok, Claude, or Codex file

#### Scenario: A tool command does not reach the desktop

- **GIVEN** the operator runs `tesseract tool set codex theme mono-dark`
- **WHEN** the command runs
- **THEN** it MUST NOT run Omarchy
- **AND** it MUST NOT open the desktop record

### Requirement: The tool record is its own database

Tesseract SHALL keep the tool record in the sqlite database `tesseract-tools` at `$XDG_RUNTIME_DIR/tesseract-tools/tesseract-tools.sqlite`, backed up to `s3://backups/tesseract-tools.sqlite`, through `internal/appdb`. Its rows MUST NOT be stored in `tesseract-desktop`. After a write that leaves at least one row, tesseract SHALL put the file to s3. A failed put MUST be reported on stderr and MUST NOT roll back the local write. When `SQLX_ROOT` is set, s3 MUST NOT be called.

#### Scenario: A failed put keeps the write

- **GIVEN** s3 refuses the put
- **WHEN** the operator runs `tesseract tool set grok theme terminal`
- **THEN** the command MUST succeed
- **AND** stderr MUST name the failed put
- **AND** the row MUST remain in the local record

#### Scenario: An empty record is not published

- **GIVEN** the record has no rows
- **WHEN** the operator runs `tesseract tool list`
- **THEN** it MUST print nothing
- **AND** tesseract MUST NOT put the file to s3

### Requirement: snapshot reads and apply writes only owned keys

`tesseract tool snapshot [grok|claude|codex]` SHALL read the owned keys of the named tool, or of all three when no tool is named, and replace that tool's rows. `tesseract tool apply [grok|claude|codex]` SHALL write the named tool's rows, or all three tools' rows, into their files. Apply SHALL change only the owned keys and MUST leave every other byte of each file unchanged. Snapshot and apply MUST NOT copy any other key into the record, a log, or the output, and MUST NOT read, write, or create `~/.claude/keybindings.json`. A missing file SHALL be created only for `~/.grok/pager.toml`. When `~/.grok/config.toml`, `~/.claude/settings.json`, or `~/.codex/config.toml` is missing, the command MUST fail and MUST change nothing. Key order in `settings.json` MUST be kept for keys tesseract does not own.

#### Scenario: Apply leaves the Codex provider token alone

- **GIVEN** `~/.codex/config.toml` holds a provider table with a bearer token
- **WHEN** the operator runs `tesseract tool apply codex`
- **THEN** the token line MUST stay at the same place with the same bytes
- **AND** the token MUST NOT appear in the record or the output

#### Scenario: A missing settings file changes nothing

- **GIVEN** `~/.claude/settings.json` does not exist
- **WHEN** the operator runs `tesseract tool apply`
- **THEN** the command MUST fail
- **AND** no tool file MUST be written

#### Scenario: A missing pager file is created

- **GIVEN** the record holds a Grok prompt background and `~/.grok/pager.toml` does not exist
- **WHEN** the operator runs `tesseract tool apply grok`
- **THEN** `~/.grok/pager.toml` MUST hold `[scrollback.blocks.prompt]` with that `bg`

#### Scenario: Claude keybindings are left alone

- **GIVEN** `~/.claude/keybindings.json` holds bindings
- **WHEN** the operator runs `tesseract tool snapshot claude` and then removes the file and runs `tesseract tool apply claude`
- **THEN** the record MUST hold no Claude binding
- **AND** `~/.claude/keybindings.json` MUST still not exist

### Requirement: list prints the tool record

`tesseract tool list` SHALL print every row, one tab-separated line per row: the tool, `setting`, the name, and the value; or `codex`, `bind`, the Codex scope, the action, and the comma-separated chords.

#### Scenario: A Codex binding is listed

- **GIVEN** the record binds the Codex pager action `scroll_up` to `up` and `k`
- **WHEN** the operator runs `tesseract tool list`
- **THEN** it MUST print `codex`, `bind`, `pager`, `scroll_up`, and `up,k` on one line

### Requirement: set and codex bind write the record and apply that tool

`tesseract tool set grok theme <name>`, `set grok vim on|off`, `set grok prompt-bg <value>`, `set claude theme <name>`, `set claude tui <name>`, and `set codex theme <name>` SHALL write one setting row. `tesseract tool bind codex <scope> <action> <chord>[,<chord>...]` SHALL write one binding row, and `tesseract tool unbind codex <scope> <action>` SHALL remove one. Each SHALL then apply that one tool. When the tool has no rows yet, its files SHALL be read into the record first. `tesseract tool bind claude` and `tesseract tool unbind claude` MUST fail with an error that names `claude/keybindings.json` and MUST write nothing. Grok has no keybindings file; `vim` is its key setting.

#### Scenario: Vim mode is turned off

- **GIVEN** `~/.grok/config.toml` has `[ui] vim_mode = true`
- **WHEN** the operator runs `tesseract tool set grok vim off`
- **THEN** that line MUST read `vim_mode = false`
- **AND** every other line of the file MUST be unchanged

#### Scenario: A Claude bind is refused

- **WHEN** the operator runs `tesseract tool bind claude Global ctrl+t app:toggleTodos`
- **THEN** the command MUST fail and name `claude/keybindings.json`
- **AND** `~/.claude/keybindings.json` and the record MUST be unchanged

#### Scenario: A Codex action is unbound

- **GIVEN** the record binds the Codex composer action `queue`
- **WHEN** the operator runs `tesseract tool unbind codex composer queue`
- **THEN** `[tui.keymap.composer]` MUST no longer hold `queue`
- **AND** the lines after that table MUST be unchanged

### Requirement: The tool record holds no Claude keybindings

The tool record MUST NOT hold Claude keybindings. Opening a record that still holds Claude `tool_binding` rows SHALL delete them and publish the file.

#### Scenario: Old Claude rows are deleted

- **GIVEN** the record holds a Claude binding row
- **WHEN** the operator runs `tesseract tool list`
- **THEN** the record MUST hold no Claude binding row afterward

