## 1. One agent, files only

- [x] 1.1 Check that `tesseract tool apply` and `set` from the operator's shell still write the Claude files while a Claude Code sandbox holds them read-only (`GOWORK=off go test ./internal/tool`)

## 3. Credentials and shims

- [ ] 3.1 With the shims on the login PATH, check that `codex resume <thread_id>`, `codex --profile <profile> resume <thread_id>`, and `grok --resume <session-id>` from restore reach the launcher unchanged
- [x] 3.2 A restored agent pane returns to its harness Session, worktree, and on-disk scratch directory, with no change to snapshot storage
- [x] 3.3 Tests that `restoreCommand` still emits the bare commands and never names `c3po` (`GOWORK=off go test ./internal/snapshot`)

## 4. Remaining agents

- [ ] 4.1 Restore of Codex and Grok panes checked against the Codex and Grok Build profiles

## 5. Child sessions

- [x] 5.1 A broker-opened worker window is listed and snapshotted as an ordinary pane; tesseract starts no agent

## 6. Leases

- [x] 6.1 A restored pane's Session still holds its unreleased leases

## 10. Harness repo

- [ ] 10.1 Remove the shared `c3po ast status --json` pre-edit rule from AGENTS.md once the harness repo question is decided
