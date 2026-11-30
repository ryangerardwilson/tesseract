## Context

Hyprland 0.56.2 runs the operator's Lua config. `hyprctl keyword` answers `keyword can't work with non-legacy parsers. Use eval.`, so rules are stated with `hyprctl eval '<lua>'`, which answers `ok`. `hyprctl monitors all -j` lists each output with `id`, `name`, and `mirrorOf` (`none` or the id of the output it mirrors).

## Decisions

- **`hl.monitor` with every field, each time.** `hl.monitor` merges onto the rule an output already has, so leaving a mirror takes an explicit `mirror = ""`. Each rule restates `mode = "preferred"`, `position = "auto"`, and `scale = 1`, because after a config reload the config's catch-all rule is what the output has.
- **Leave a mirror before joining another.** Hyprland refuses to mirror an output that is itself a mirror, and retargeting a mirror does not take it off the output it mirrored. An output that mirrors another output is first given `mirror = ""`, then its new target. On the way back to the default the head goes last.
- **Un-mirror the head before binding the workspace.** A persistent workspace rule moves its workspace to the rule's monitor at once, and a mirror cannot hold a workspace.
- **`hl.workspace_rule({ workspace, monitor, persistent = true })` keeps the pin.** The workspace stays on the head while the laptop focuses any other workspace. `hl.workspace_rule({ workspace }):set_enabled(false)` releases it. A workspace that arrives hidden is brought to the front with `monitor:set_workspace`, guarded by a check that it is on that monitor.
- **Focus returns to the laptop only on the operator's `c`.** The watcher reapplies without moving focus.
- **Settle for 250 ms.** Hyprland sends several events for one hotplug or reload, and other listeners in the session react to the same events. The watcher applies once, 250 ms after the last event it heeds.
- **Follow a renumber.** A desktop that numbers workspaces by monitor renames a workspace it finds on an un-mirrored external output, and Hyprland reports it as `changeworkspaceid>>OLD,NEW`. The pin follows to the new id instead of fighting the rename.
- **The mirror is stated for absent connectors too.** A screen plugged in later then mirrors at once, before the watcher's settle.
- **A pin outlives an unplug.** With a pin and no external output the watcher changes nothing, and it applies the pin when the screen returns. `c` with no external output changes nothing either, pin or no pin.

## Risks

- The command sequence is covered by tests against a fake `hyprctl`, not by a second compositor. The first pin on real hardware is the first end-to-end run.
