## 1. Spec

- [x] 1.1 Write the proposal, design, and deltas for `desktop`, `agent-tools`, and `tesseract`
- [x] 1.2 Validate with `openspec validate install-owned-files-from-main --strict --no-interactive`

## 2. Owned files in git

- [x] 2.1 Add `hypr/tesseract.lua` from the live file with the home as `@HOME@`, and `hypr/launch-chromium-devtools.sh`
- [x] 2.2 Add `keyd/keyd.config` and `claude/keybindings.json` from the live files
- [x] 2.3 Check that none of them holds a home path or a secret (`TestOwnedFilesHoldNoHomePathOrSecret`)

## 3. Gate

- [x] 3.1 Add `internal/gitgate` with `Root`, `Check`, and `OnMain`, and its tests
- [x] 3.2 Gate `tesseract apply theme` on it, refusing a copy with no git metadata

## 4. Desktop and keyd

- [x] 4.1 Drop `hypr_override`; refuse `register|unregister bind|layer`; `apply desktop` keeps only the guard line
- [x] 4.2 Drop `keyd_config`; `restore desktop` writes no keyd config and runs `km apply` from the working checkout
- [x] 4.3 `km config|apply [<checkout>]` use `keyd/keyd.config`; `km apply` is gated
- [x] 4.4 Opening the desktop record drops the moved rows and publishes the file

## 5. Agent tools

- [x] 5.1 Remove `keybindings.json` from `tool snapshot` and `tool apply`; refuse `tool bind|unbind claude`
- [x] 5.2 Opening the tool record deletes Claude binding rows and publishes the file

## 6. Install and release

- [x] 6.1 `install.sh` installs the owned files, expanding `@HOME@`, only from a clean checkout on `origin/main`
- [x] 6.2 `install.sh from <file>` refuses a binary whose embedded commit is missing or not on `origin/main`; add `tesseract __commit`
- [x] 6.3 `push_release_upgrade.sh` releases only when HEAD is `origin/main` and the tree is clean

## 7. Version and checks

- [x] 7.1 Set `internal/version` to 2.4.0; update the README, help, and usage
- [x] 7.2 Run `GOWORK=off go test . ./internal/gitgate ./internal/desktop ./internal/keyd ./internal/tool ./internal/cli`
