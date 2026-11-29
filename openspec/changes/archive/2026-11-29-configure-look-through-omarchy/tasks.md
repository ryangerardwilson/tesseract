## Tasks

- [x] Read `omarchy theme --help`, `omarchy theme set --help`, `omarchy theme install --help`, `omarchy theme dir --help`, `omarchy theme bg set --help`, and `omarchy font --help`
- [x] Add `set theme <id> [--from <git-url>]`, `set font <name>`, and `set background <path>`, writing the row only after the Omarchy command exits 0
- [x] Compare the live look with the record in `apply desktop` and set only what differs, theme before background
- [x] Cover a failed set, `--from`, the font and background, and drift with stub omarchy (`env -u SQLX_ENGINE GOWORK=off go test ./...`)
- [x] Update the usage and help, and the CLI test that lists them
- [x] Validate with `openspec validate configure-look-through-omarchy --strict --no-interactive`
