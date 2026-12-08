# Restore agent sessions through c3po

## Why
The design note "c3po as an unshakeable harness" (8 December 2026) makes c3po the harness runtime: `c3po claude`, `c3po codex`, and `c3po grok` are the only way an agent starts, and an agent started any other way gets no credentials. Tesseract restores agent panes with `codex resume <thread_id>` and `grok --resume <session-id>`. Run bare, those would start agents outside the harness, and a restored pane would lose the worktree, scratch directory, and leases its harness Session had. Nothing in the note is built.

## What Changes
- Restore keeps emitting the same agent commands. PATH shims route them to the c3po launcher. Tesseract does not start the broker and does not exec `c3po` to launch an agent.
- A restored agent pane is the same harness Session: the same worktree, scratch directory, and leases. The harness session id is stored where the snapshot can return it, and scratch lives on disk.
- A tmux window the broker opens for a child Session is an ordinary pane to tesseract. Tesseract does not spawn agents.
- The agent settings files `tesseract tool` writes are read-only inside a sandbox. Tesseract writes them from outside.

## Non-goals
- Snapshot storage, the desktop record, musica, and keyd do not change.
- Which program owns each agent settings file is open and is not assigned here.
- Tesseract does not start, confine, or talk to the broker.
- No new restore command. Restoring Claude panes, which tesseract does not do today, is not added.

## Impact
Capabilities: `tesseract` and `agent-tools`. No code changes in this change; the companion c3po change is `adopt-harness-runtime`. Once the shims are installed, a restored Codex or Grok pane comes back inside the harness; until then restore behaves as today.
