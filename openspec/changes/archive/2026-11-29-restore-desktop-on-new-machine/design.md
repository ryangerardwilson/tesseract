# Design: restore on a new machine

## Order

`desktop.Restore` opens the record (an s3 get for a missing file), takes the applying lock, and runs:

1. theme: when a source is recorded and `omarchy theme dir <id>` names a missing directory, `omarchy theme install <source>`; then `omarchy theme set <id>` when the live theme still differs;
2. font: `omarchy font list` must hold the recorded font, compared without case, or restore stops; then `omarchy font set` when it differs;
3. background: `omarchy theme bg set` when it differs;
4. plugins, as apply does;
5. Hyprland, as apply does;
6. the hooks, as apply does.

Then `internal/cli` runs the keyd step.

A record it cannot open, a held lock, and a missing font return an error: nothing after them runs, keyd included. Any other failed step is reported, the remaining steps still run, keyd runs, and the command exits 1.

## keyd

`keyd` imports no module package and `desktop` must not import `keyd`, so `internal/cli` joins them. After `keyd.Runner.Run([]string{"apply"})` returns 0, from `km apply`, `tesseract km apply`, or restore, `internal/cli` reads `Runner.ConfigPath()` and stores its text as the `keyd_config` setting. A failed record is reported and keeps exit 0, since keyd was applied.

The restore keyd step:

- `keyd.config` exists: keep it, run `km apply`;
- absent and recorded: write the recorded text, run `km apply`;
- absent and not recorded: skip `km apply`, so a new machine does not get the default sticky keys unasked.

`list desktop` prints the keyd config as its size.
