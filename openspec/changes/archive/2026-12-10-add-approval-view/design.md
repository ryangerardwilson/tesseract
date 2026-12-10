## Decisions

- **c3po owns the state.** Every list and decision is a `c3po harness root` call; tesseract keeps nothing and only adds live addresses.
- **By id or by pane.** The key decides the focused pane's oldest request; the view decides any request by id. Both run outside every sandbox.
