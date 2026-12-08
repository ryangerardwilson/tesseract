## Context

The design note "c3po as an unshakeable harness" (8 December 2026) is the source. Nothing in it is built. Its description of tesseract came from the README and AGENTS.md on that date, not from the code. The shared names are Session, Step, Check, Lease, broker, and launcher. c3po, nebula, tesseract, and r2d2 stay Apps; c3po becomes the harness runtime. The note assumes the harness contract lives in its own repository; that is open and is recorded below. The c3po side of this contract is the c3po change `adopt-harness-runtime`.

## Goals / Non-Goals

**Goals:**
- Restore stays the same command and lands inside the harness through the PATH shims.
- A restored agent pane comes back to its harness Session.
- A broker-opened worker window is just a pane.
- The agent settings files are read-only inside a sandbox; tesseract keeps writing them from outside.

**Non-Goals:**
- Snapshot storage, the desktop record, musica, and keyd.
- Assigning an owner to any agent settings file.
- Starting the broker or spawning agents.

## Decisions

- **No change to the emitted command.** The note says the PATH shims route `codex resume <thread_id>` and `grok --resume <session-id>` to `c3po codex resume ...` without a change to tesseract. Restore keeps emitting the bare names and never execs `c3po`.
- **Session identity is the harness's.** The note says a restored pane gets back the same worktree, scratch directory, and leases, the harness session ID is stored where tesseract's snapshot can return it, and scratch lives on disk, not in memory.
- **The Session is kept on the pane row.** Snapshot storage stays the same sqlite file and the same nebula s3 object. Schema version 3 adds four nullable columns to `pane_snapshot`: `harness_session_id` (the opaque id), `worktree` and `scratch_dir` (absolute directory paths), and `leases` (a JSON array of the `{kind, name}` leases the Session held unreleased). Empty values are null, and the worktree, scratch path, and leases are null unless a session id is set, so a pane with no harness Session is valid as before. The upgrade rebuilds `pane_snapshot` from version 2 with every row and pane id kept. Restore returns the four values on the restored record and still emits the same pane command; the launcher, not tesseract, uses them. A later snapshot copies them from the saved pane whose agent resumes the same id. Tesseract grants no lease and does not talk to the broker.
- **Workers are panes.** The broker opens a child's tmux window from outside the sandbox, so tesseract sees an ordinary pane. Tesseract never spawns an agent.
- **Settings are read-only inside.** The harness makes the agent settings files read-only inside a sandbox; tesseract writes them from outside. The two need an agreed owner for each file; that is open.

## Repository versus the note

Read from the code and README on 8 December 2026:
- `restoreCommand` in `internal/snapshot/snapshot.go` also emits `codex --profile <profile> resume <thread_id>` for a Codex pane saved with a profile (the README's GLM-via-Codex case). The note names only the two plain commands. The shim has to pass `--profile` through. The requirement covers all three.
- Tesseract does not restore Claude panes. `pane_snapshot.kind` is one of `shell`, `codex`, `grok`, `c3po`, `r2d2`, so a Claude pane comes back as a shell in its saved directory. The note's slice 1 agent is Claude, so slice 1 has no restore path in tesseract.
- Restore runs each command as `"${SHELL:-/bin/sh}" -lc '<command>'; exec "${SHELL:-/bin/sh}"`, a login shell, and `tesseract-restore.service` runs restore at login. The shims must be on the login shell's PATH for restore to reach the launcher.
- When a resume fails, restore falls back to a plain shell in the saved directory. Under the harness that shell is outside any sandbox, as a new pane is today.
- The living `agent-tools` spec already says `tesseract tool` is the only writer the operator uses for the owned keys in those files. This change does not modify that requirement and does not assign an owner.
- The note says the `c3po ast status --json` pre-edit check is written out in nebula's and c3po's AGENTS.md. tesseract's AGENTS.md has it too.

## Not yet verified

These are the note's assumptions. None is a requirement.
- Claude Code, Codex, and Grok Build each accept credentials injected at launch, with no browser login and no token written to their state directory.
- Each agent runs correctly with a read-only install and locked settings files. Self-update is expected to fail inside and is done from outside.
- Each vendor's state directory tolerates several concurrent sessions.
- How the orchestrator starts workers today: as a shell command, or by typing into tmux panes. The second is the tmux escape and is rerouted through the broker first.

## Risks / Trade-offs

- If the shims are not on the login PATH, restore still starts bare agents, which come up logged out under the harness.
- A Codex profile that the shim drops would resume against the wrong provider.

## Open

- Whether the harness contract lives in its own repo or inside c3po. The note assumes its own repo.
- Whether tesseract or the harness owns each agent settings file.
