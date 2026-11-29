# Design: the desktop record

## The record is the source of truth

The record holds what the operator asked for. Omarchy's live state is what the machine currently shows. Later changes make every visual change go through tesseract and make `apply desktop` put a drifted machine back to the record. This change only creates the record and its bootstrap.

## Storage

`internal/appdb` is the lifted application sqlite code. `File(name)` is `$SQLX_ROOT/data/<name>.sqlite`, `$SQLX_RUNTIME/<name>.sqlite`, or `$XDG_RUNTIME_DIR/<name>/<name>.sqlite`. `Prepare` fetches a missing file with `s3 get s3://backups/<name>.sqlite`. An answer containing `not found` creates a fresh file. Any other get error returns before a file exists. `PublishObject` now returns the put error. The session snapshot ignores it, as before. The desktop record prints it on stderr and keeps the local write. `SQLX_ROOT` skips s3 in both.

The desktop record publishes after every write that leaves at least one row across its three tables.

## Tables

- `desktop_setting (name text primary key, value text not null)`: one row per named value. The names are `theme`, `theme_source`, `font`, and `background`. A name-value table lets a later change add a value without a migration.
- `hypr_override (id integer primary key, kind, key, value)`, unique on `(kind, key)`: `kind` is `bind` or `layer`, `key` is the chord or namespace.
- `shell_plugin (id text primary key, source text not null)`.

## Reading the live look

- Theme: `~/.local/state/omarchy/current/theme.name`, the file `omarchy theme current` reads. The file holds the theme id `omarchy theme set` stores (lower case, spaces as dashes). `omarchy theme current` prints a title-cased form, so it is not used.
- Font: `omarchy font current`.
- Background: the link `~/.local/state/omarchy/current/background`, resolved, as `omarchy theme bg current` resolves it before it shortens the name.

`snapshot desktop` reads all three before it opens the record. A value it cannot read fails the command and writes nothing. When the theme changes, the recorded `theme_source` is cleared, since it named another theme.

Every Omarchy child, queries included, carries `TESSERACT_DESKTOP_APPLYING=1`.
