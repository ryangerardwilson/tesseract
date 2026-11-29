# Design: the look through Omarchy

## Commands Omarchy documents

- `omarchy theme set <theme-name>` stores the theme id in `~/.local/state/omarchy/current/theme.name`: tags removed, lower case, spaces as dashes. The row stores that id, so `set theme "Tokyo Night"` records `tokyo-night`.
- `omarchy theme install [git-repo-url]` clones into `~/.config/omarchy/themes` and runs `omarchy theme set` itself.
- `omarchy theme dir <theme-name>` prints the directory holding a theme. Tesseract treats the theme as installed when that directory exists.
- `omarchy font set <font-name>` and `omarchy font current`.
- `omarchy theme bg set <path-to-media>` resolves the path and points `~/.local/state/omarchy/current/background` at it. The row stores the resolved path.

## Writing after success

`set` opens the record first, runs the Omarchy command, and writes the row only after a zero exit. A failed Omarchy command writes nothing. A changed theme without `--from` clears `theme_source`. The same theme keeps it.

`set` also carries `TESSERACT_DESKTOP_APPLYING=1`. Otherwise Omarchy's own `theme-set` hook, once a later change installs it, would run `apply desktop` before the row is written and set the old theme back.

## Compare first

Apply runs theme, then font, then background, then Hyprland. A value with no row is left alone. Theme compares the row with `theme.name`. Font compares it, ignoring case, with `omarchy font current`. Background compares the resolved row path with the resolved link. A value that matches runs nothing, so an apply after an update does not restart the shell when nothing changed. Background comes after theme because `omarchy theme set` picks the theme's own background.
