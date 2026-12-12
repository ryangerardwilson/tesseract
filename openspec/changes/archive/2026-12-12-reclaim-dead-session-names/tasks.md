## 1. Names

- [x] 1.1 In `freeName`, follow renamed sessions, then take a recorded work name with no live session and no saved snapshot entry, removing its row
- [x] 1.2 Keep root, live sessions, and names restore brings back reserved

## 2. Slack Grok

- [x] 2.1 Resolve the configured Grok past c3po shims, the dispatcher directory, and account wrappers before `classify` runs it
- [x] 2.2 Describe both in the README and help

## 3. Check

- [x] 3.1 Cover reclaiming, a live name, a name restore brings back, and root in `internal/peer/start_test.go`
- [x] 3.2 Cover a shim earlier on PATH and a fake grok later in `internal/slack/app/grok_test.go`
- [x] 3.3 Validate with `openspec validate reclaim-dead-session-names --strict`
- [x] 3.4 Run `env -u SQLX_ENGINE GOWORK=off go test ./internal/peer/ ./internal/slack/...`
