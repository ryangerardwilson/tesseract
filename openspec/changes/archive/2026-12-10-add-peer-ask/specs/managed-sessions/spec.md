## ADDED Requirements

### Requirement: An ask is typed into an idle agent's conversation
`tesseract ask peer <peer-id> <line>` SHALL type the line into that peer's pane as its agent's next prompt and submit it, and SHALL show it on the border. It SHALL type only when a claude, codex, or grok process runs in the pane, and SHALL refuse a pane without one. While the agent is mid-turn, or the pane is in copy or another mode, the line SHALL wait after any ask already waiting and SHALL be typed when the pane settles, joined with the others into one line. Control characters SHALL become spaces. An empty line, or a peer that is not in a live managed session, SHALL be an error. Tesseract SHALL store no message.

#### Scenario: An ask reaches the agent
- **GIVEN** peer p1 at `xyz 1` runs an idle agent
- **WHEN** c3po runs `tesseract ask peer p1 "ask 4 from abc 3: read it with c3po harness read 4 and answer with c3po harness reply 4"`
- **THEN** the agent SHALL receive that line as its next prompt

#### Scenario: A shell is never typed into
- **GIVEN** peer p1's pane runs only a shell
- **WHEN** c3po runs `tesseract ask peer p1 <line>`
- **THEN** the command SHALL fail and the pane's text SHALL be unchanged

#### Scenario: Asks wait for copy mode
- **GIVEN** peer p1's pane is in copy mode
- **WHEN** two asks arrive
- **THEN** both SHALL wait, and SHALL be typed as one line when copy mode ends

## MODIFIED Requirements

### Requirement: Tesseract places a peer and grants links by address
`tesseract locate peer <peer-id>` SHALL print the peer's live address. `tesseract grant link <session> <position> <session> <position> report|task|ask` SHALL resolve both addresses to peer ids and SHALL call `c3po harness link grant` with the ids and the kind. `tesseract revoke link <id>` and `tesseract list links` SHALL call `c3po harness link`, the list showing each peer at its live address.

#### Scenario: Grant by address
- **GIVEN** `abc 2` is p3 and `xyz 1` is p2
- **WHEN** the operator runs `tesseract grant link abc 2 xyz 1 task`
- **THEN** tesseract SHALL run `c3po harness link grant p3 p2 task`

#### Scenario: Grant an ask link
- **GIVEN** `abc 1` is p1 and `xyz 1` is p2
- **WHEN** the operator runs `tesseract grant link abc 1 xyz 1 ask`
- **THEN** tesseract SHALL run `c3po harness link grant p1 p2 ask`
