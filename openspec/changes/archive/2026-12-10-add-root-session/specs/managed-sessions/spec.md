## ADDED Requirements

### Requirement: The root session is permanent once made
`tesseract ensure root` SHALL make a session named `root`, managed with kind `root`, whose panes are root peers. Once made, tesseract SHALL refuse to kill or rename it, SHALL refuse any other session the name `root`, and SHALL remake it on restore, on attach, and when any session closes. Root panes SHALL look different from work panes, and a pane running a jfdi run SHALL look different from one running an interventionist run.

#### Scenario: Root comes back
- **GIVEN** the root session was made
- **WHEN** it is killed and tesseract restores sessions
- **THEN** a session named `root` SHALL exist again

#### Scenario: Root keeps its name
- **WHEN** something renames `root` and `tesseract enforce root` runs
- **THEN** the session SHALL be named `root` again

### Requirement: Root panes are handed to c3po
`tesseract free root pane` SHALL print the peer id of a root pane that runs only a shell and holds no run, adding a pane when none does. `tesseract start root <peer-id> jfdi|interventionist -- <command>` SHALL run the command in that root pane with the mode's look and SHALL refuse a peer outside the root session. `tesseract end root <peer-id>` SHALL give the pane back its free look.

#### Scenario: A busy pane is not handed out
- **GIVEN** the only root pane runs a jfdi run
- **WHEN** c3po asks for a free root pane
- **THEN** tesseract SHALL add a root pane and print its peer id

### Requirement: One key releases a pending request
A pane with a pending root request SHALL be marked through `tesseract mark request <peer-id> <line>`. Prefix `g` SHALL run `tesseract release request --pane <focused pane>`, which SHALL release that pane's oldest pending request through `c3po harness root release`; prefix `G` SHALL decline it through `c3po harness root decline`. Tesseract SHALL keep none of the request state. `tesseract list requests` SHALL list pending requests with each requester's live address.

#### Scenario: The key releases
- **GIVEN** `xyz 1` has pending request 4
- **WHEN** the operator presses prefix `g` on `xyz 1`
- **THEN** tesseract SHALL run `c3po harness root release 4`
