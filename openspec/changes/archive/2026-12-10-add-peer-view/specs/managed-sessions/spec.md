## ADDED Requirements

### Requirement: The peer view shows each peer through c3po
`tesseract list peers [--json]` SHALL print every peer of every live managed session in left-to-right order with its live address, peer id, kind, what runs in its pane, its harness Session, its unread message count, and its running task count. The kind, Session, and counts SHALL come from `c3po harness peer status --json`, and tesseract SHALL store none of them.

#### Scenario: Counts beside addresses
- **GIVEN** `abc 1` is peer p1 and c3po reports p1 with session s1, 2 unread, and 1 running assignment
- **WHEN** the operator runs `tesseract list peers`
- **THEN** the first line SHALL show `abc 1`, p1, session s1, inbox 2, and tasks 1
