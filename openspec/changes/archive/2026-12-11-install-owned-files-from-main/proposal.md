## Why

Three whole files that only tesseract writes had their bytes kept in sqlite: `~/.config/hypr/tesseract.lua` (rendered from `hypr_override`), `~/.config/km/keyd.config` (copied into `keyd_config` after `km apply`), and `~/.claude/keybindings.json` (rebuilt from `tool_binding` rows). Neither git nor review saw a change to them, and the same bytes could drift between the live file and the record. The Chromium launcher the SUPER + B bind runs had no source at all. The install paths that put these files on a machine also let an unreviewed commit through: `install.sh from <file>` ran no check, `push_release_upgrade.sh` tagged whatever clean branch it was on, and `tesseract apply theme` copied any directory, git or not.

## What Changes

- Rule: a whole file tesseract owns, which no other program writes, lives in git and is installed only from a clean commit that is an ancestor of `origin/main`. Sqlite keeps only single keys inside a file another program also writes. The same bytes are never in both.
- `hypr/tesseract.lua` and `hypr/launch-chromium-devtools.sh` are in git. `install.sh` installs them to `~/.config/hypr/`, replacing `@HOME@` with the user's home, so the repo holds no home path. The `hypr_override` table is dropped. `register|unregister bind|layer` are refused. `apply desktop` no longer renders `tesseract.lua`; it keeps the one guard line in `hyprland.lua`.
- `keyd/keyd.config` is in git. `km apply [<checkout>]` installs it to `/etc/keyd/sticky_keys.conf` only when the checkout's HEAD is an ancestor of `origin/main` and the file is committed. `km config [<checkout>]` opens it. The `keyd_config` row is dropped, and `restore desktop` writes no keyd config.
- `claude/keybindings.json` is in git and `install.sh` installs it. `tool snapshot` and `tool apply` never read or write it, and `tool bind|unbind claude` are refused. Claude keeps `theme` and `tui` inside `settings.json` in sqlite.
- `install.sh` refuses to install when the checkout it runs from holds the owned files uncommitted or off `origin/main`. `install.sh from <file>` refuses a binary unless the commit it embeds, printed by the hidden `tesseract __commit`, is an ancestor of `origin/main`. `from <directory>` keeps `c3po version check`.
- `push_release_upgrade.sh` releases only when the tree is clean and HEAD is the commit `origin/main` points at. It no longer pushes the branch.
- `tesseract apply theme` refuses a directory outside a git worktree, a directory with uncommitted changes, or a worktree whose HEAD is not an ancestor of `origin/main`. It demands no version bump.
- Version 2.4.0.

## Non-goals

- No change to c3po's harness launcher or how c3po stages a theme or a session's install; that lives in c3po.
- Vim files stay in the tool record; they do not move into git.
- No change to the Omarchy theme look.
- No fetch in `install.sh`, `km apply`, or `apply theme`: they compare against the local `origin/main` ref.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `desktop`: Hyprland binds and layer rules leave the record; apply keeps only the guard line; restore writes no keyd config; apply theme is gated on git.
- `agent-tools`: Claude keybindings leave the record and the tool commands.
- `tesseract`: km apply installs from a clean commit on main; install.sh installs the owned files and gates local binaries; releases come only from origin/main.

## Impact

- Code: `internal/gitgate` (new), `internal/desktop`, `internal/keyd`, `internal/tool`, `internal/cli`, `install.sh`, `push_release_upgrade.sh`.
- Files: `hypr/tesseract.lua`, `hypr/launch-chromium-devtools.sh`, `keyd/keyd.config`, `claude/keybindings.json`.
- Data: opening `tesseract-desktop` drops `hypr_override` and `keyd_config`; opening `tesseract-tools` deletes Claude binding rows. Each publishes the cleaned file.
- Version: 2.4.0.
