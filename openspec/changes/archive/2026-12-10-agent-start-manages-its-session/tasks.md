## 1. Commands

- [x] 1.1 `tesseract resolve session <pane-id>`: session, kind or `-`, pane pid, from tmux
- [x] 1.2 `tesseract stamp pane <pane-id>`: stamp the row's unstamped panes of a managed session and print the pane's peer; refuse an unmanaged session
- [x] 1.3 `tesseract start session <dir> [--attach] [--env NAME=VALUE]... -- <command...>`: new detached session with a shell, managed (which stamps its pane), then the shell replaced by the command with the env; name from the directory, next free suffix, never root or index; `--attach` execs `tmux attach-session`

## 2. Check

- [x] 2.1 Tests on a private tmux socket (`GOWORK=off go test ./internal/peer/`)
- [x] 2.2 `openspec validate agent-start-manages-its-session --strict`
- [x] 2.3 Version 2.0.0 in `internal/version/version.go`
