## 1. Marker

- [x] 1.1 Carry `stale` from c3po into the view and mark the row

## 2. Check

- [x] 2.1 Test with a fake c3po reporting a stale peer (`GOWORK=off go test ./internal/peer ./internal/cli`)
- [x] 2.2 `openspec validate mark-stale-peers --strict --no-interactive`
