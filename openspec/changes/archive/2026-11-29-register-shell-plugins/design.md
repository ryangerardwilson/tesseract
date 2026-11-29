# Design: shell plugins

## Omarchy's plugin CLI

From `omarchy plugin --help`:

- `omarchy plugin list [--json]` lists discovered plugins. The JSON rows carry `id` and `enabled`.
- `omarchy plugin enable <id> [placement]` enables a discovered plugin.
- `omarchy plugin add [git-url] [--enable] [--yes]` clones a plugin from git, validates it, and with `--enable` enables it. Without a terminal it refuses to continue unless `--yes` is passed, so apply passes both flags.

## Apply

The plugin step runs after the look and before Hyprland. It reads `omarchy plugin list --json` once. For each row:

- listed and enabled: nothing;
- listed and disabled: `omarchy plugin enable <id>`;
- not listed, git URL source: `omarchy plugin add <url> --enable --yes`, then the list is read again and must hold the id;
- not listed, local path source: an error, since `omarchy plugin add` takes a git URL and tesseract does not copy checkouts.

Each failing plugin is reported and the remaining plugins and steps still run. Apply then fails.

A source is a git URL when it has a scheme (`://`) or the scp form `user@host:path`. Anything else is a local path.
