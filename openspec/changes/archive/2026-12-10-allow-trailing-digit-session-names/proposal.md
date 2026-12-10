## Why

A managed work session could not be named `r2d2`, because the name rule refused a trailing digit so that `abc 3` would never read as `abc3`. The address is two words, `<session> <position>`, and a name never holds a space, so the address already reads unambiguously: `r2d2 1` is position 1 of `r2d2`. The rule only refused good names.

## What Changes

- `tesseract manage session` and a rename of a managed session accept a name that ends in a digit.
- A name still holds only letters, digits, `-`, and `_`, so no spaces. `root` and `index` stay reserved.
- The address stays two words: `r2d2 1`.
- Version 0.4.0, minor: a managed session may now be named with a trailing digit, which `tesseract manage session` used to refuse.

## Impact

- `internal/tmux/api.go` `ValidManagedName`, the `manage session` help in `internal/cli/cli.go`, the README, and the `managed-sessions` spec.
