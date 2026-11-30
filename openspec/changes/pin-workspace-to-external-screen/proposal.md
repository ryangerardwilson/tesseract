## Why

The external screen only ever mirrors the laptop, and the rule that does it sits in the operator's Hyprland config, outside tesseract. The operator wants to put one workspace on the external screen from the electron navigator and keep working on another on the laptop. Hyprland 0.56.2 mirrors a whole output and cannot mirror one workspace while the laptop shows another, so a pin has to make the external output a head of its own, and whatever does that has to own the mirror as well.

## What Changes

- A new `internal/display` package owns the external outputs `HDMI-A-1`, `DP-1`, and `DP-2`. With no workspace pinned each one mirrors `eDP-1` at its preferred mode, auto position, and scale 1.
- `tesseract display pin <workspace-id>` pins a workspace: the first connected external output stops mirroring and becomes that workspace's monitor through a persistent workspace rule, any other connected external output mirrors that first one, and focus returns to the laptop. On the pinned workspace it clears the pin and restores the mirror. On another workspace it moves the pin and sends the workspace that was pinned back to the laptop. With no external output connected it changes nothing.
- `tesseract display status` prints `pin <workspace-id>` or `mirror`.
- `tesseract display watch` applies the pin or the mirror when it starts and after `monitoradded`, `monitorremoved`, and `configreloaded` on Hyprland's event socket, and follows `changeworkspaceid` for the pinned workspace. The installer writes `tesseract-display.service` to run it for the graphical session.
- The pin is runtime state in `$XDG_RUNTIME_DIR/tesseract-display/pin`. A reboot starts in the mirror.
- In the graphical navigator, bare `c` runs `tesseract display pin` for the selected workspace and keeps the overlay open. The `?` list gains `C  PIN TO EXTERNAL SCREEN, AGAIN FOR MIRROR`, and the headline of the pinned workspace ends in `ON EXTERNAL SCREEN`.

## Non-goals

- No `hyprctl keyword`: Hyprland's Lua config refuses it. Every rule goes through `hyprctl eval`.
- No pixel mirror of one workspace, no change to the laptop panel's rule, and no rule for an output other than the three connectors.
- No `c` in the terminal navigator, and no change to the Super+T launcher, which already passes the key on.
- No pin kept in git or in the desktop sqlite, and no pin that outlives a reboot.
- No change to HDMI audio.

## Capabilities

### New Capabilities

- `display`: the default mirror, the pin, the watcher, the status, the navigator's `c`, and the installed unit.

### Modified Capabilities

None. The navigator's `c` is specified under `display`. The `?` list of the open change `name-apps-and-shift-with-s` gains the `C` entry between `DD  CLOSE` and `Q  CLOSE`; that change's own text is left as it is.

## Impact

`internal/display` (new), `internal/cli` (dispatch, usage, help), `quickshell/space-navigator/SpaceNavigator.qml` and `SpaceStage.qml` (key, `?` list, headline), `install.sh` (unit), README. Tests reach Hyprland only through a fake runner, a fake `hyprctl` on `PATH`, and a fake event socket. The operator's Hyprland config drops its three static mirror lines once the watcher runs.
