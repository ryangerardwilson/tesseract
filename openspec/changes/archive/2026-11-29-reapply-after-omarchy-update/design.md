# Design: hooks

## How Omarchy runs hooks

`omarchy hook --help`: `omarchy-hook <name>` runs `~/.config/omarchy/hooks/<name>` and every file in `~/.config/omarchy/hooks/<name>.d/`, each with `bash`. `omarchy hook install <type> <file>` copies the file into `~/.config/omarchy/hooks/<type>.d/` under its own name and makes it executable. `omarchy update` runs `post-update`, `omarchy theme set` runs `theme-set` with the theme id, and `omarchy font set` runs `font-set` with the font name.

## Install

Apply's first step compares `~/.config/omarchy/hooks/<type>.d/tesseract-desktop` with the embedded script for each of the three types. For any that is missing or differs, it stages the script under the runtime directory as `tesseract-desktop` and runs `omarchy hook install <type> <staged file>`. An apply with the hooks current runs no install.

## Not chasing its own write

Every Omarchy child tesseract starts carries `TESSERACT_DESKTOP_APPLYING=1`, and Omarchy passes its environment to the hook. Apply also holds `$XDG_RUNTIME_DIR/tesseract-desktop/applying` (or `/dev/shm/tesseract-desktop-<uid>/applying` without a runtime directory, as the record does). The script exits 0 when either is present. Otherwise it runs `tesseract apply desktop`, found on `PATH` or at `~/.local/bin/tesseract`, and exits 0 when neither exists.

A menu change therefore runs one apply, which sets the row back. That apply's own `omarchy theme set` runs the hook again, which exits at once.
