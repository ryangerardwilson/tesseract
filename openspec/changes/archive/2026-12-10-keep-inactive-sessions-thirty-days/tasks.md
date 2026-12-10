## 1. Retention

- [x] 1.1 `InactiveSessionDays` is 30; the root session is kept with the index session
- [x] 1.2 README states 30 days

## 2. Check

- [x] 2.1 Tests: a session idle 11 or 29 days is kept and one idle 31 days is dropped; root and index are kept (`GOWORK=off go test ./internal/snapshot/`)
- [x] 2.2 `openspec validate keep-inactive-sessions-thirty-days --strict`
