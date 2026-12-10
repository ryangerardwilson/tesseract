## Decisions

- **Border, not keystrokes.** The notice is the pane option `@peer_notice`, shown by the managed window's `pane-border-format`. Nothing is sent to the pane, so the agent's conversation is untouched.
- **Idle gate.** `PaneWorking` reads the pane as the session status already does (grok, claude, and codex activity). A busy pane gets `@peer_notice_pending` and a detached `tesseract __deliver notice <peer>` that polls every 2 seconds for up to an hour. tesseract keeps no other state.
- **One line.** Control characters become spaces and the line is cut to 160 runes.
- **Links by address.** tesseract resolves both addresses to peer ids at grant time and passes only ids to c3po; c3po keeps the link.
