## Tasks

- [x] Read `omarchy plugin --help`, `omarchy plugin add --help`, `omarchy plugin enable --help`, and `omarchy plugin list --help`
- [x] Add `register plugin <id> <source>` and `unregister plugin <id>`
- [x] Enable recorded plugins in `apply desktop` with `omarchy plugin enable` or `omarchy plugin add --enable --yes`, never touching checkouts
- [x] Cover registration, enable, add, a local path Omarchy cannot add, and an add that brings another id, with fixture plugin ids (`env -u SQLX_ENGINE GOWORK=off go test ./...`)
- [x] Update the usage and help, and the CLI test that lists them
- [x] Validate with `openspec validate register-shell-plugins --strict --no-interactive`
