## ADDED Requirements

### Requirement: A managed session is recorded
Tesseract SHALL keep each managed session in the `tesseract-peers` sqlite file with a stable id, a name unique among records, a kind of `work` or `root`, and when it was created. `tesseract manage session <name>` SHALL record a live session as kind `work` and SHALL set the tmux session options `@tesseract_managed` and `@tesseract_kind`. Marking an already managed session SHALL keep its id.

#### Scenario: A session becomes managed
- **GIVEN** a live session `abc` with one window
- **WHEN** the operator runs `tesseract manage session abc`
- **THEN** `tesseract list managed` SHALL print `abc` with kind `work` and an id
- **AND** the session option `@tesseract_managed` SHALL be `1`

#### Scenario: A second mark keeps the id
- **GIVEN** `abc` is managed
- **WHEN** the operator runs `tesseract manage session abc` again
- **THEN** its id SHALL be unchanged

### Requirement: Managed names are addressable
A managed session name SHALL be unique among live sessions, SHALL hold only letters, digits, `-`, and `_` (so no whitespace), SHALL NOT end in a digit, and SHALL NOT be `root` or `index`. A name that breaks the rule SHALL be refused with a non-zero exit and nothing recorded.

#### Scenario: A trailing digit is refused
- **WHEN** the operator runs `tesseract manage session abc2`
- **THEN** the command SHALL exit non-zero
- **AND** nothing SHALL be recorded

#### Scenario: root is reserved
- **WHEN** the operator runs `tesseract manage session root`
- **THEN** the command SHALL exit non-zero

### Requirement: A managed session is one row of panes
A managed session SHALL have one window whose panes sit side by side. `tesseract add pane <session> [<dir>]` SHALL add a pane at the right of the row. In a managed session the bindings SHALL refuse a vertical split, a new window, and break-pane. The session SHALL carry hooks that run `tesseract enforce row <session>` after a split, a new window, and a window linked into it. `tesseract enforce row <session>` SHALL kill each pane outside the row that has no peer stamp, SHALL join a stamped pane in another window back at the right, and SHALL lay the window out even-horizontal. A session with more than one window SHALL be refused by `manage session`. Unmanaged sessions SHALL keep their bindings.

#### Scenario: A vertical split is undone
- **GIVEN** `abc` is managed with two panes in a row
- **WHEN** a vertical split adds a third pane below one of them
- **AND** `tesseract enforce row abc` runs
- **THEN** `abc` SHALL have two panes, side by side

#### Scenario: A new window is undone
- **GIVEN** `abc` is managed
- **WHEN** a new window is opened in `abc` and `tesseract enforce row abc` runs
- **THEN** `abc` SHALL have one window

#### Scenario: A pane is added at the right
- **GIVEN** `abc` is managed with one pane
- **WHEN** the operator runs `tesseract add pane abc`
- **THEN** `abc` SHALL have two panes side by side and the new one SHALL be rightmost

#### Scenario: Two windows cannot be marked
- **GIVEN** a live session `two` with two windows
- **WHEN** the operator runs `tesseract manage session two`
- **THEN** the command SHALL exit non-zero
