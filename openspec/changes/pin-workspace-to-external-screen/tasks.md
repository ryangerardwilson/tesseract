## 1. Spec

- [x] 1.1 ADD the `display` requirements in `specs/display/spec.md` and validate with `c3po ast exec -- openspec validate pin-workspace-to-external-screen --strict --no-interactive`

## 2. Display

- [x] 2.1 `internal/display`: the default mirror, the pin, the clear, the move, and the runtime pin file, through `hyprctl eval`
- [x] 2.2 `display.Watch` applies at start and after `monitoradded`, `monitorremoved`, and `configreloaded`, and follows `changeworkspaceid`
- [x] 2.3 `tesseract display watch`, `status`, and `pin <workspace-id>` in the CLI, the usage string, and the help
- [x] 2.4 Tests with the fake runner, the fake `hyprctl` on `PATH`, and a fake event socket; nothing reaches the live compositor

## 3. Navigator

- [x] 3.1 `SpaceNavigator.qml`: bare `c` runs `tesseract display pin` for the selected workspace and keeps the overlay open; nothing with a modifier, while carrying, or while the `?` modal is open
- [x] 3.2 `SpaceStage.qml`: the `?` list gains the `C` entry and the pinned workspace's headline ends in `ON EXTERNAL SCREEN`
- [x] 3.3 The keys driven offscreen with the Qt 6 `qmltestrunner` and stubbed `Quickshell.Io`, from a Go test

## 4. Checks

- [x] 4.1 `env -u SQLX_ENGINE GOWORK=off go test . ./internal/...` and `go vet ./...`
- [x] 4.2 `install.sh` writes `tesseract-display.service` and enables it when it activates units; the installer test covers both
- [x] 4.3 Install from the worktree with `TM_INSTALL_ACTIVATE_SYSTEMD=0`, start only `tesseract-display.service`, and confirm `tesseract display status` prints `mirror`
- [x] 4.4 README and `tesseract help` name `c` and the three `display` forms
