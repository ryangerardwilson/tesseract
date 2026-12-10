## ADDED Requirements

### Requirement: The approval view lists and decides root requests
`tesseract list requests` SHALL show each pending request's id, kind, requester's live address, and want, and for an intervention the refused action and guard. `tesseract release request <id>` and `tesseract decline request <id>` SHALL call `c3po harness root release` or `decline` with that id. `tesseract list unexplained` SHALL list the jfdi runs `c3po harness root unexplained` reports. Tesseract SHALL keep none of that state.

#### Scenario: An intervention in the view
- **GIVEN** c3po reports intervention 5 from peer p1 at `xyz 1`, refused push by `git`
- **WHEN** the operator runs `tesseract list requests`
- **THEN** the line SHALL name `xyz 1` and `refused push by git`
