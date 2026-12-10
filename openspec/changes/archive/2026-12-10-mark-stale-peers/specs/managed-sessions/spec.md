## ADDED Requirements

### Requirement: The peer view marks stale Sessions
`tesseract list peers` SHALL mark a peer whose harness Session c3po reports stale with `stale: restart`, and `--json` SHALL carry `stale`. Tesseract SHALL NOT restart the Session.

#### Scenario: A peer on an older harness
- **GIVEN** c3po reports peer p1's Session stale
- **WHEN** the operator runs `tesseract list peers`
- **THEN** p1's line SHALL end with `stale: restart`
