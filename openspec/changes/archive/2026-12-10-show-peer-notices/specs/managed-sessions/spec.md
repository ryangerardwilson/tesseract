## ADDED Requirements

### Requirement: A notice is one line on an idle peer's border
`tesseract notice peer <peer-id> <line>` SHALL show the line on the pane border of that peer once its agent is idle and SHALL NOT type anything into the pane. Control characters SHALL become spaces and the line SHALL be cut to 160 runes. While the agent is mid-turn the line SHALL wait and SHALL be shown when the agent settles. An empty line SHALL clear the notice. A peer that is not in a live managed session SHALL be an error.

#### Scenario: A report notice
- **GIVEN** peer p1 sits idle at `xyz 1`
- **WHEN** c3po runs `tesseract notice peer p1 "report 4 from abc 3: c3po harness read 4"`
- **THEN** `xyz 1`'s border SHALL show that line
- **AND** the pane's text SHALL be unchanged

### Requirement: Tesseract places a peer and grants links by address
`tesseract locate peer <peer-id>` SHALL print the peer's live address. `tesseract grant link <session> <position> <session> <position> report|task` SHALL resolve both addresses to peer ids and SHALL call `c3po harness link grant` with the ids. `tesseract revoke link <id>` and `tesseract list links` SHALL call `c3po harness link`, the list showing each peer at its live address.

#### Scenario: Grant by address
- **GIVEN** `abc 2` is p3 and `xyz 1` is p2
- **WHEN** the operator runs `tesseract grant link abc 2 xyz 1 task`
- **THEN** tesseract SHALL run `c3po harness link grant p3 p2 task`
