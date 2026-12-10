## Decisions

- **Root exists once the operator makes it.** Managed-session rules apply only to sessions the operator marks managed, so tesseract does not create `root` on its own; after `ensure root` the record makes it permanent.
- **Permanence in three places.** The tmux layer refuses `KillSessionSafely` and `RenameSession` on `root`; the bindings refuse prefix `K` and `R` there; the global `session-closed` hook and every restore and attach run `enforce root`, which renames a renamed root back (found by its `@tesseract_managed_id`) and remakes a killed one.
- **Free root pane.** A root pane is free when it is stamped, runs only a shell, and carries no `@root_mode`. Otherwise tesseract adds one at the right.
- **Looks.** The root window uses `window-style bg=#1c1026` and red borders with `ROOT` in the border; a run's pane overrides `window-style` with dark red for jfdi and dark blue for interventionist, and `end root` removes the override.
- **The release key is a tmux binding.** It runs outside every sandbox, finds the focused pane's peer, asks c3po for that peer's pending requests, and releases or declines the oldest. tesseract keeps none of the request state; the mark is a pane option c3po sets through `mark request`.
- **Renames.** The managed record follows a session renamed in tmux by its id option.
