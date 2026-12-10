## 1. Names

- [x] 1.1 `ValidManagedName` accepts a trailing digit; letters, digits, `-`, and `_` only; `root` and `index` reserved
- [x] 1.2 The `manage session` help and the README state the rule the code keeps

## 2. Check

- [x] 2.1 Tests: `r2d2` is managed and `r2d2 1` resolves to its first peer; `root`, `index`, `a b`, and `x.y` are refused (`env -u SQLX_ENGINE GOWORK=off go test ./internal/peer/ ./internal/tmux/`)
- [x] 2.2 Version 0.4.0
- [x] 2.3 `openspec validate allow-trailing-digit-session-names --strict`
