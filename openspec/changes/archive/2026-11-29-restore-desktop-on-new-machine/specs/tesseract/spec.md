## ADDED Requirements

### Requirement: A successful km apply is recorded

After `km apply` or `tesseract km apply` returns 0, tesseract SHALL store the text of `~/.config/km/keyd.config` in the desktop record. The recording SHALL happen in `internal/cli`, after `keyd.Runner.Run` returns 0. The keyd package MUST import no module package. A failed km apply MUST NOT be recorded.

#### Scenario: km apply is recorded

- **GIVEN** `~/.config/km/keyd.config` holds 22 bytes
- **WHEN** `tesseract km apply` succeeds
- **THEN** `tesseract list desktop` MUST print `setting	keyd_config	22 bytes`
