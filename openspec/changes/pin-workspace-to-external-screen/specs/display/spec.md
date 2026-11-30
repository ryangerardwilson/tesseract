## ADDED Requirements

### Requirement: External outputs mirror the laptop by default

tesseract SHALL treat `HDMI-A-1`, `DP-1`, and `DP-2`, in that order, as the external outputs and `eDP-1` as the laptop panel, and SHALL read which are connected from `hyprctl monitors all -j`. With no workspace pinned, the default mirror SHALL be stated once per external output as `hyprctl eval 'hl.monitor({ output = "<name>", mode = "preferred", position = "auto", scale = 1, mirror = "eDP-1" })'`, for the absent connectors as well, so that an output connected later mirrors at once. The rules SHALL be stated for `DP-2`, then `DP-1`, then `HDMI-A-1`. A connected output that mirrors an output other than `eDP-1` SHALL first be given the same rule with `mirror = ""`. tesseract MUST NOT state a rule for `eDP-1` and MUST NOT run `hyprctl keyword`. An `eval` that exits non-zero or replies with anything other than `ok` MUST be reported as an error.

#### Scenario: One external output mirrors the laptop

- **GIVEN** `HDMI-A-1` is connected and no workspace is pinned
- **WHEN** the display state is applied
- **THEN** hyprctl MUST receive three `eval` requests, for `DP-2`, `DP-1`, and `HDMI-A-1` in that order, each with `mode = "preferred"`, `position = "auto"`, `scale = 1`, and `mirror = "eDP-1"`
- **AND** no request MUST name `eDP-1` as its `output`

#### Scenario: No external output is connected

- **GIVEN** only `eDP-1` is connected and no workspace is pinned
- **WHEN** the display state is applied
- **THEN** the same three mirror rules MUST be stated and nothing else

### Requirement: tesseract display pin pins a workspace to the external screen

`tesseract display pin <workspace-id>` SHALL accept only a positive integer `<workspace-id>` and SHALL print the state it leaves, `pin <workspace-id>` or `mirror`.

With no external output connected it MUST NOT send any `eval` or `dispatch`, and MUST NOT write or remove the pin.

With an external output connected and that workspace not pinned, it SHALL record the pin and then, in this order: give the first connected external output, the head, its rule with `mirror = ""`; make every other connected external output mirror the head, giving one that mirrors another output `mirror = ""` first; state `hl.workspace_rule({ workspace = "<workspace-id>", monitor = "<head>", persistent = true })`; and bring the workspace to the front on the head when it is on the head. `eDP-1` MUST NOT be made a mirror. When another workspace was pinned, it SHALL then state `hl.workspace_rule({ workspace = "<old-id>" }):set_enabled(false)` and run `hyprctl dispatch 'hl.dsp.workspace.move({ workspace = "<old-id>", monitor = "eDP-1" })'`. It SHALL end with `hyprctl dispatch 'hl.dsp.focus({ monitor = "eDP-1" })'`, and MUST NOT run any other dispatch.

On the pinned workspace it SHALL remove the pin, state `hl.workspace_rule({ workspace = "<workspace-id>" }):set_enabled(false)`, and restore the default mirror.

#### Scenario: Pin with one external output

- **GIVEN** `HDMI-A-1` mirrors `eDP-1` and no workspace is pinned
- **WHEN** the operator runs `tesseract display pin 3`
- **THEN** hyprctl MUST receive, in order, the `HDMI-A-1` rule with `mirror = ""`, the persistent workspace rule binding workspace 3 to `HDMI-A-1`, the request that shows workspace 3 on `HDMI-A-1`, and the dispatch that focuses `eDP-1`
- **AND** the command MUST print `pin 3`

#### Scenario: A second external output mirrors the first

- **GIVEN** `HDMI-A-1` and `DP-1` both mirror `eDP-1` and no workspace is pinned
- **WHEN** the operator runs `tesseract display pin 3`
- **THEN** after the `HDMI-A-1` rule with `mirror = ""`, `DP-1` MUST be given `mirror = ""` and then `mirror = "HDMI-A-1"`, before workspace 3 is bound to `HDMI-A-1`

#### Scenario: The first connected connector is the head

- **GIVEN** `DP-1` is the only external output connected
- **WHEN** the operator runs `tesseract display pin 2`
- **THEN** workspace 2 MUST be bound to `DP-1`

#### Scenario: Pin again to return to mirror

- **GIVEN** workspace 3 is pinned to `HDMI-A-1`
- **WHEN** the operator runs `tesseract display pin 3`
- **THEN** the pin file MUST be gone
- **AND** hyprctl MUST receive the rule that releases workspace 3 and then the default mirror, ending with `HDMI-A-1` mirroring `eDP-1`
- **AND** the command MUST print `mirror`

#### Scenario: Pin another workspace

- **GIVEN** workspace 3 is pinned to `HDMI-A-1`
- **WHEN** the operator runs `tesseract display pin 5`
- **THEN** workspace 5 MUST be bound to `HDMI-A-1` and shown there
- **AND** workspace 3 MUST be released and moved to `eDP-1`
- **AND** the command MUST print `pin 5`

#### Scenario: No external output

- **GIVEN** only `eDP-1` is connected
- **WHEN** the operator runs `tesseract display pin 3`
- **THEN** hyprctl MUST receive only `monitors all -j`
- **AND** no pin file MUST be written

### Requirement: The pin is runtime state

The pin SHALL be the file `$XDG_RUNTIME_DIR/tesseract-display/pin`, holding the workspace id and a newline, written through a rename. No file SHALL mean no pin. The pin MUST NOT be stored in a git checkout or in the desktop sqlite. With `XDG_RUNTIME_DIR` unset the display commands MUST fail, and a pin file that does not hold a positive integer MUST be reported as an error. `tesseract display status` SHALL print `pin <workspace-id>` when a workspace is pinned and `mirror` otherwise, without any request to hyprctl.

#### Scenario: Status with no pin

- **GIVEN** `$XDG_RUNTIME_DIR/tesseract-display/pin` does not exist
- **WHEN** the operator runs `tesseract display status`
- **THEN** it MUST print `mirror`

#### Scenario: Status with a pin

- **GIVEN** the pin file holds `3`
- **WHEN** the operator runs `tesseract display status`
- **THEN** it MUST print `pin 3`

### Requirement: tesseract display watch keeps the external screen right

`tesseract display watch` SHALL connect to `$XDG_RUNTIME_DIR/hypr/$HYPRLAND_INSTANCE_SIGNATURE/.socket2.sock` and apply the display state at once: the pin when a workspace is pinned and an external output is connected, the default mirror when none is pinned, and nothing when a workspace is pinned and no external output is connected. It SHALL apply the state again after each `monitoradded`, `monitorremoved`, and `configreloaded` event, once the events have been quiet for about 250 ms. Applying the pin SHALL use the pin steps of `tesseract display pin` and MUST NOT run a dispatch.

On `changeworkspaceid>>OLD,NEW` where `OLD` is the pinned workspace it SHALL move the pin to `NEW`, release the rule of `OLD`, and apply again. Other events MUST NOT cause any request. A failed apply SHALL be written to standard error and MUST NOT end the watch. When the socket cannot be reached or closes, the command MUST exit non-zero.

#### Scenario: Mirror at start

- **GIVEN** no workspace is pinned
- **WHEN** `tesseract display watch` starts
- **THEN** it MUST state the default mirror

#### Scenario: An external output appears

- **GIVEN** the watch is running and no workspace is pinned
- **WHEN** Hyprland sends `monitoradded>>HDMI-A-1`
- **THEN** the watch MUST state the default mirror again

#### Scenario: A config reload reapplies the pin

- **GIVEN** the watch is running, workspace 3 is pinned, and `HDMI-A-1` is connected
- **WHEN** Hyprland sends `configreloaded>>`
- **THEN** the watch MUST again give `HDMI-A-1` its rule with `mirror = ""` and bind workspace 3 to it

#### Scenario: The pinned workspace is renumbered

- **GIVEN** the watch is running and workspace 3 is pinned
- **WHEN** Hyprland sends `changeworkspaceid>>3,13`
- **THEN** the pin file MUST hold `13`
- **AND** the watch MUST release the rule of workspace 3 and bind workspace 13 to the head

#### Scenario: Other events are ignored

- **GIVEN** the watch is running
- **WHEN** Hyprland sends `workspace>>2` or `activewindow>>kitty,shell`
- **THEN** hyprctl MUST receive no request

### Requirement: Bare c in the navigator pins the selected workspace

In the graphical navigator, `c` with no Shift, Ctrl, Alt, or Super, while the `?` modal is closed and no window is carried, SHALL start `tesseract display pin <id>` for the selected workspace. The navigator MUST stay open: it MUST NOT emit `finished`, `closeRequested`, or `hideRequested`. `c` with a modifier MUST NOT be taken. While the `?` modal is open or a window is carried, `c` MUST NOT start the command. The navigator MUST NOT run `hyprctl` itself.

When it opens, the navigator SHALL read `tesseract display status`, and it SHALL take the state the pin command prints. The headline of the pinned workspace SHALL end in `ON EXTERNAL SCREEN`. The `?` list at rest SHALL hold `C  PIN TO EXTERNAL SCREEN, AGAIN FOR MIRROR` between `DD  CLOSE` and `Q  CLOSE`.

#### Scenario: c pins the selected workspace

- **GIVEN** the navigator is open with workspace 2 selected
- **WHEN** the operator presses `c`
- **THEN** the navigator MUST start `tesseract display pin 2`
- **AND** it MUST stay open

#### Scenario: c with a modifier

- **GIVEN** the navigator is open
- **WHEN** the operator presses Shift+C, Ctrl+C, Alt+C, or Super+C
- **THEN** no pin command MUST start

#### Scenario: c while carrying or in the keys modal

- **GIVEN** a window is carried, or the `?` modal is open
- **WHEN** the operator presses `c`
- **THEN** no pin command MUST start

### Requirement: The installer runs the watcher for the graphical session

`install.sh` SHALL write `tesseract-display.service` as a systemd user unit that runs `%h/.local/bin/tesseract display watch`, restarts it always, is part of and wanted by `graphical-session.target`, and starts only when `HYPRLAND_INSTANCE_SIGNATURE` is in the manager's environment. When the installer activates units it SHALL enable and restart this unit. With `TM_INSTALL_ACTIVATE_SYSTEMD=0` it MUST NOT enable or start it.

#### Scenario: The unit is written

- **WHEN** `install.sh` finishes an install
- **THEN** `~/.config/systemd/user/tesseract-display.service` MUST hold `ExecStart=%h/.local/bin/tesseract display watch`, `Restart=always`, and `WantedBy=graphical-session.target`
