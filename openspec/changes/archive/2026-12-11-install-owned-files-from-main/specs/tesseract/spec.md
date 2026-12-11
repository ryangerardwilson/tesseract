## REMOVED Requirements

### Requirement: A successful km apply is recorded

**Reason**: The keyd config is a whole file tesseract owns, so git holds it as `keyd/keyd.config`; storing its bytes in the desktop record would keep the same bytes in two places.

**Migration**: Edit `keyd/keyd.config` in the tesseract repo, land it on `origin/main`, and run `km apply` from the checkout.

## ADDED Requirements

### Requirement: km apply installs keyd.config from a clean commit on main

The source of the keyd config SHALL be `keyd/keyd.config` in a tesseract checkout: the one named by `km apply <checkout>` or `km config <checkout>`, or the git worktree that holds the working directory. `km apply` and `tesseract km apply` SHALL install it to `/etc/keyd/sticky_keys.conf` and reload keyd only when the checkout is a git worktree, `keyd/keyd.config` has no uncommitted change, and HEAD is an ancestor of `origin/main`; otherwise they MUST fail and install nothing. `km config` SHALL open that file in the editor. Neither SHALL read or write `~/.config/km/keyd.config` or store the config in any record. The gate SHALL live in `internal/cli`; the keyd package MUST import no module package.

#### Scenario: A committed config on main is installed

- **GIVEN** a checkout whose HEAD is `origin/main` with `keyd/keyd.config` committed
- **WHEN** the operator runs `km apply <checkout>`
- **THEN** it MUST run `install -Dm644 <checkout>/keyd/keyd.config /etc/keyd/sticky_keys.conf`
- **AND** `tesseract list desktop` MUST print no keyd row

#### Scenario: An edited or unlanded config is refused

- **GIVEN** `keyd/keyd.config` has an uncommitted edit, or HEAD is a commit `origin/main` does not contain
- **WHEN** the operator runs `km apply <checkout>`
- **THEN** the command MUST fail and MUST NOT run `install` or `keyd reload`

### Requirement: install.sh installs the owned files only from a clean commit on main

A whole file tesseract owns, which no other program writes, SHALL live in git and SHALL be installed only from a clean commit that is an ancestor of `origin/main`. When the directory `install.sh` runs from holds `hypr/tesseract.lua`, `install.sh` SHALL, before it copies a binary, refuse unless that directory is a git worktree, `hypr/tesseract.lua`, `hypr/launch-chromium-devtools.sh`, and `claude/keybindings.json` have no uncommitted change, and HEAD is an ancestor of `origin/main`. It SHALL install `hypr/tesseract.lua` to `~/.config/hypr/tesseract.lua` with each `@HOME@` replaced by `$HOME`, `hypr/launch-chromium-devtools.sh` to `~/.config/hypr/launch-chromium-devtools.sh` with mode 0755, and `claude/keybindings.json` to `~/.claude/keybindings.json`. The repo MUST NOT hold a secret, a token, a private key, or a `/home/<user>` path in those files or in `keyd/keyd.config`. Sqlite MUST NOT hold the bytes of any of them.

#### Scenario: The owned files are installed with HOME expanded

- **GIVEN** a clean checkout on `origin/main`
- **WHEN** the operator runs `./install.sh from <binary>` with a binary built from a commit on `origin/main`
- **THEN** `~/.config/hypr/tesseract.lua` MUST equal `hypr/tesseract.lua` with `@HOME@` replaced by the home directory
- **AND** `~/.claude/keybindings.json` MUST equal `claude/keybindings.json`

#### Scenario: Uncommitted owned files stop the install

- **GIVEN** `hypr/tesseract.lua` has an uncommitted edit
- **WHEN** the operator runs `./install.sh from <path>`
- **THEN** the installer MUST fail and MUST NOT write `~/.config/hypr/tesseract.lua`

### Requirement: install.sh from a local binary needs its commit on main

`install.sh from <file>` SHALL ask the binary for the commit it was built from with `<file> __commit`, which prints the full `vcs.revision` of the Go build, or nothing when the build has no VCS stamp or `vcs.modified` is true. The installer MUST refuse, before it copies anything, a binary that prints no 40-hex commit, a commit the installer's checkout does not hold, or a commit that is not an ancestor of `origin/main`. `install.sh from <directory>` SHALL stay the checkout path and SHALL keep requiring `c3po version check`.

#### Scenario: A binary with no commit is refused

- **GIVEN** a binary whose `__commit` prints nothing
- **WHEN** the operator runs `./install.sh from <binary>`
- **THEN** the installer MUST fail naming the missing commit
- **AND** `~/.tesseract/bin/tesseract` MUST NOT be written

#### Scenario: A binary off main is refused

- **GIVEN** a binary built from a commit `origin/main` does not contain
- **WHEN** the operator runs `./install.sh from <binary>`
- **THEN** the installer MUST fail and MUST NOT install the binary

### Requirement: A release is tagged only from origin/main

`push_release_upgrade.sh` SHALL fetch `origin main` and SHALL release only when the tree is clean and HEAD is the commit `origin/main` points at. Otherwise it MUST fail before it runs tests, builds, pushes, or tags. It MUST NOT push or tag a task branch.

#### Scenario: A task branch is not released

- **GIVEN** a clean task branch one commit ahead of `origin/main`
- **WHEN** the operator runs `./push_release_upgrade.sh`
- **THEN** it MUST fail naming `origin/main`
- **AND** no tag MUST be created or pushed
