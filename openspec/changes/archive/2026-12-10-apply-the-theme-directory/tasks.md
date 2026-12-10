## 1. Command

- [x] 1.1 Add `apply theme [<dir>]` to `internal/desktop`: write the theme's files onto the installed copy and, while tesseract is live, the current copy, then reload a background on screen with `background setInstant`
- [x] 1.2 List it in the help, the usage line, and the README
- [x] 1.3 Set `internal/version` to 2.2.0

## 2. Check

- [x] 2.1 Validate with `openspec validate apply-the-theme-directory --strict`
- [x] 2.2 Run `GOWORK=off go test ./internal/desktop ./internal/cli`
