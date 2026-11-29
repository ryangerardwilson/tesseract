# Register shell plugins

## Why

Omarchy shell plugins are enabled by hand from the menu or `omarchy plugin`, and nothing records which ones the operator runs or where they come from. A new machine starts without them.

## What Changes

- `tesseract register plugin <id> <source>` writes a `shell_plugin` row. The source is a git URL or a local path, which is stored absolute.
- `tesseract unregister plugin <id>` removes the row.
- `tesseract apply desktop` enables each recorded plugin through the Omarchy CLI: `omarchy plugin enable <id>` for a plugin Omarchy already lists, and `omarchy plugin add <git-url> --enable --yes` for one it does not.

## Non-goals

- Tesseract never clones, copies, or edits a plugin checkout.
- A plugin source is never invented. Registration needs the source the operator passes.
- Unregistering does not disable or remove the plugin in Omarchy.

## Impact

Capability: `desktop`. Code: `internal/desktop/plugin.go`, `internal/desktop/command.go`, `internal/desktop/apply.go`, `internal/cli` usage and help.
