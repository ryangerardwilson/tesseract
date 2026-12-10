## MODIFIED Requirements

### Requirement: Managed names are addressable
A managed session name SHALL be unique among live sessions, SHALL hold only letters, digits, `-`, and `_` (so no whitespace), MAY end in a digit, and SHALL NOT be `root` or `index`. A name that breaks the rule SHALL be refused with a non-zero exit and nothing recorded. An address SHALL stay two words, the name and the position, so `r2d2 1` is position 1 of `r2d2`.

#### Scenario: A trailing digit is refused
- **WHEN** the operator runs `tesseract manage session r2d2`
- **THEN** the command SHALL exit zero and record `r2d2`
- **AND** `tesseract resolve peer r2d2 1` SHALL print the peer of its first pane

#### Scenario: root is reserved
- **WHEN** the operator runs `tesseract manage session root`
- **THEN** the command SHALL exit non-zero
