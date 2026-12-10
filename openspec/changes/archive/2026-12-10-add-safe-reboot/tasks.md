## 1. Command

- [x] 1.1 `internal/reboot` runs the session snapshot and checked uploads, `nebula keep sweep`, `nebula keep flush --timeout 10m`, and `nebula keep status --json`, and refuses to reboot on any failure or lagging name
- [x] 1.2 A clean save prints what was saved, then runs `sync` and `systemctl reboot`; a refused reboot exits non-zero
- [x] 1.3 `tesseract reboot` is in help, usage, and README
- [x] 1.4 Version 2.1.0

## 2. Check

- [x] 2.1 Tests: a failed snapshot does not reboot; a lagging keep name does not reboot and is printed; a clean save is followed by `sync` and `systemctl reboot`; a refused reboot exits non-zero (`GOWORK=off go test ./internal/reboot/ ./internal/appdb/ ./internal/cli/`)
- [x] 2.2 `openspec validate add-safe-reboot --strict`
