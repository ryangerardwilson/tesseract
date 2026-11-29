# Design: Hyprland overrides

## How this machine loads Lua

`~/.config/hypr/hyprland.lua` is the live entry. It runs Omarchy's `default/hypr/bootstrap.lua`, which puts `~/.config/?.lua` on `package.path`, so `hypr.tesseract` names `~/.config/hypr/tesseract.lua`. Omarchy's `default/hypr/helpers.lua` defines `o.rebind(keys, description, dispatcher, options)`, which unbinds the chord and binds it again. A string dispatcher becomes `hl.dsp.exec_cmd`. Layer rules use `hl.layer_rule({ match = { namespace = ... }, key = value, ... })`, as `hyprland.lua` already does.

## Rendering

Each bind row becomes `o.rebind("<chord>", "tesseract", "<command>")`. Each layer row becomes `hl.layer_rule({ match = { namespace = "<namespace>" }, <key> = <value>, ... })`. A rule word is `key=value`: the key is a lower-case Lua identifier other than `match`, and the value is `true`, `false`, a number, or else a quoted string. Strings are Lua literals with `\"`, `\\`, `\n`, and `\ddd` escapes.

The guard line is `if package.searchpath("hypr.tesseract", package.path) then require("hypr.tesseract") end`. It is appended in place, so a `hyprland.lua` that is a link stays a link. Apply never creates `hyprland.lua`.

## Reload and rollback

When the rendered file equals the file on disk and the guard is present, apply does not reload. Otherwise it writes `tesseract.lua` through a temporary file and a rename, runs `omarchy restart hyprctl`, then `hyprctl configerrors` (with `--instance 0` when `HYPRLAND_INSTANCE_SIGNATURE` is unset, as `omarchy restart hyprctl` does). A non-empty answer, or a `configerrors` that fails, restores the previous `tesseract.lua` (or removes a first render) and reloads again. The guard line stays: it loads nothing when the file is absent.

## The applying lock

Apply opens the record first, so a record it cannot fetch leaves every file in place. It then creates `applying` beside the record with `O_EXCL` and writes its process id. A lock whose process is gone is taken over. A live lock fails the command. The lock is removed when apply returns. Every step runs, and a failed step fails the command after the others ran.
