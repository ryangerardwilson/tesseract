## Decisions

- **Two sources, joined by peer id.** tmux gives the address (live order) and the pane's command; c3po gives kind, Session, agent, and counts. A peer c3po does not know shows kind `unknown`.
- **No state.** Nothing from c3po is stored by tesseract; every call asks again.
