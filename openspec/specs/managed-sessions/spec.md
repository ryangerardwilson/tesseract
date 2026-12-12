# managed-sessions Specification

## Purpose
TBD - created by archiving change add-managed-sessions. Update Purpose after archive.
## Requirements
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
A managed session name SHALL be unique among live sessions, SHALL hold only letters, digits, `-`, and `_` (so no whitespace), MAY end in a digit, and SHALL NOT be `root` or `index`. A name that breaks the rule SHALL be refused with a non-zero exit and nothing recorded. An address SHALL stay two words, the name and the position, so `r2d2 1` is position 1 of `r2d2`.

#### Scenario: A trailing digit is accepted
- **WHEN** the operator runs `tesseract manage session r2d2`
- **THEN** the command SHALL exit zero and record `r2d2`
- **AND** `tesseract resolve peer r2d2 1` SHALL print the peer of its first pane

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

### Requirement: Each pane of a managed session is a stamped peer
Every pane of a managed session SHALL carry a peer id from `c3po harness peer open`, with `--root` in the root session, as the tmux pane option `@peer_id`. A pane SHALL be stamped when `manage session`, `add pane`, or `enforce row` finds it without one. A pane running only a shell SHALL still be stamped and SHALL count for position.

#### Scenario: A new pane is stamped
- **GIVEN** `abc` is managed
- **WHEN** the operator runs `tesseract add pane abc`
- **THEN** the new pane SHALL carry a peer id that c3po printed

### Requirement: An address resolves to a peer id at send time
`tesseract resolve peer <session> <position>` SHALL print the peer id of the pane at that position, 1 being the leftmost, read from tmux's live left-to-right order. It SHALL fail when the session is not a live managed session or has no pane at that position. `tesseract resolve pane <pane-id>` SHALL print the pane's peer id and SHALL fail outside a managed session. Position SHALL NOT be stored.

#### Scenario: An address moves when a pane closes
- **GIVEN** `abc` has peers p1, p2, p3 from left to right
- **WHEN** the pane of p2 is closed
- **THEN** `tesseract resolve peer abc 2` SHALL print p3
- **AND** `tesseract resolve peer abc 3` SHALL fail

### Requirement: A peer id survives snapshot and restore
The pane snapshot SHALL keep `harness_session_id`, `worktree`, `scratch_dir`, and `leases` and SHALL add `peer_id`. Restore SHALL stamp each saved `peer_id` on the pane it makes for it, and `restore sessions` and `attach session` SHALL put each managed record's options, hooks, and row back on its live session without opening new peers for restored panes.

#### Scenario: Restore keeps the ids
- **GIVEN** `abc` has peers p1 and p2 and a snapshot was taken
- **WHEN** `abc` is killed and the saved sessions are restored
- **THEN** `tesseract resolve peer abc 1` SHALL print p1 and `abc 2` SHALL print p2
- **AND** no new peer SHALL be opened

### Requirement: A notice is one line on an idle peer's border
`tesseract notice peer <peer-id> <line>` SHALL show the line on the pane border of that peer once its agent is idle and SHALL NOT type anything into the pane. Control characters SHALL become spaces and the line SHALL be cut to 160 runes. While the agent is mid-turn the line SHALL wait and SHALL be shown when the agent settles. An empty line SHALL clear the notice. A peer that is not in a live managed session SHALL be an error.

#### Scenario: A report notice
- **GIVEN** peer p1 sits idle at `xyz 1`
- **WHEN** c3po runs `tesseract notice peer p1 "report 4 from abc 3: c3po harness read 4"`
- **THEN** `xyz 1`'s border SHALL show that line
- **AND** the pane's text SHALL be unchanged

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

### Requirement: The peer view shows each peer through c3po
`tesseract list peers [--json]` SHALL print every peer of every live managed session in left-to-right order with its live address, peer id, kind, what runs in its pane, its harness Session, its unread message count, and its running task count. The kind, Session, and counts SHALL come from `c3po harness peer status --json`, and tesseract SHALL store none of them.

#### Scenario: Counts beside addresses
- **GIVEN** `abc 1` is peer p1 and c3po reports p1 with session s1, 2 unread, and 1 running assignment
- **WHEN** the operator runs `tesseract list peers`
- **THEN** the first line SHALL show `abc 1`, p1, session s1, inbox 2, and tasks 1

### Requirement: The peer view marks stale Sessions
`tesseract list peers` SHALL mark a peer whose harness Session c3po reports stale with `stale: restart`, and `--json` SHALL carry `stale`. Tesseract SHALL NOT restart the Session.

#### Scenario: A peer on an older harness
- **GIVEN** c3po reports peer p1's Session stale
- **WHEN** the operator runs `tesseract list peers`
- **THEN** p1's line SHALL end with `stale: restart`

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

### Requirement: The approval view lists and decides root requests
`tesseract list requests` SHALL show each pending request's id, kind, requester's live address, and want, and for an intervention the refused action and guard. `tesseract release request <id>` and `tesseract decline request <id>` SHALL call `c3po harness root release` or `decline` with that id. `tesseract list unexplained` SHALL list the jfdi runs `c3po harness root unexplained` reports. Tesseract SHALL keep none of that state.

#### Scenario: An intervention in the view
- **GIVEN** c3po reports intervention 5 from peer p1 at `xyz 1`, refused push by `git`
- **WHEN** the operator runs `tesseract list requests`
- **THEN** the line SHALL name `xyz 1` and `refused push by git`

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

### Requirement: An agent start manages its session, except root
An agent started with a bare `claude`, `codex`, or `grok` in a tmux pane SHALL run in a managed session; one started outside tmux runs in its own terminal or pipe and SHALL NOT make a tmux session. `tesseract resolve session <pane-id>` SHALL print the live pane's session name, its managed kind (`work`, `root`, or `-` when unmanaged), and the pid of the pane's first process, read from tmux when asked, and SHALL fail for a pane that does not exist. When the pane's session is not managed, the agent start SHALL make it managed with `tesseract manage session <name>`, under that command's rules. A name it refuses SHALL stay unmanaged and unrenamed. The root session is already managed, and an agent start SHALL NOT make another one. `tesseract stamp pane <pane-id>` SHALL print the pane's peer id. When the pane has none, it SHALL first stamp the unstamped panes of the row of its managed session, with root peers in the root session. It SHALL NOT kill or move a pane, and it SHALL refuse a pane of an unmanaged session.

#### Scenario: Where a pane is
- **GIVEN** pane `%5` is the first pane of the unmanaged session `abc`
- **WHEN** c3po runs `tesseract resolve session %5`
- **THEN** tesseract SHALL print `abc`, `-`, and the pane's pid
- **AND** after `tesseract manage session abc` it SHALL print `work` for the kind

#### Scenario: A root pane without a peer
- **GIVEN** a pane of the root session whose `@peer_id` is unset
- **WHEN** c3po runs `tesseract stamp pane` for it
- **THEN** the pane SHALL carry a new root peer and tesseract SHALL print it

### Requirement: An agent outside tmux gets its own managed session
`tesseract start session <dir> [--attach] [--env NAME=VALUE]... -- <command...>` SHALL make a new detached tmux session in the directory and mark it a managed work session, which stamps its pane. It SHALL then run the command in that pane, in the directory, with each `--env` added, and print the session name and pane id. The name SHALL be the directory's last element with each run of characters other than letters, digits, `-`, and `_` made `-`, with none at either end, or `agent` when nothing is left. When that name is reserved, live, or already recorded, it SHALL be followed by the first free `-2`, `-3`, and so on. A recorded name SHALL count as already recorded only while its tmux session exists or the saved snapshot holds a session of that name for restore to bring back; records SHALL first follow sessions renamed in tmux. A recorded work name with neither SHALL be free, and its `managed_session` row SHALL be removed when `start session` takes the name, so the new session gets a new record. The root record SHALL never be removed. The name SHALL never be `root` or `index`. With `--attach`, the process SHALL become the new session's tmux client. No other live session SHALL be killed, renamed, or rearranged. A missing directory, a missing command, or an `--env` without `=` SHALL be refused.

#### Scenario: A session for a repository
- **WHEN** a caller runs `tesseract start session /src/my repo.x --env FOO=bar -- c3po claude`
- **THEN** a managed work session `my-repo-x` SHALL run `c3po claude` with `FOO=bar` in `/src/my repo.x`
- **AND** a second start for the same directory SHALL make `my-repo-x-2`

#### Scenario: A directory named root
- **WHEN** a caller starts a session for a directory named `root`
- **THEN** the session SHALL be named `root-2` and the root session SHALL be untouched

#### Scenario: A recorded name whose session is gone
- **GIVEN** `my-repo-x` and `my-repo-x-2` are recorded, `my-repo-x-2` is live, and no tmux session or saved snapshot entry is named `my-repo-x`
- **WHEN** a caller starts a session for `/src/my repo.x`
- **THEN** the session SHALL be named `my-repo-x`, with a new record in place of the old row
- **AND** `my-repo-x-2` SHALL keep its record

#### Scenario: A name restore brings back
- **GIVEN** `abc` is recorded and held in the saved snapshot, and no tmux session `abc` exists yet
- **WHEN** a caller starts a session for a directory named `abc`
- **THEN** the session SHALL be named `abc-2` and the record of `abc` SHALL stay for restore

