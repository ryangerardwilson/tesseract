// Package display owns the external screen. By default every external output
// mirrors the laptop panel. A pin gives one workspace the first external
// output instead, so it stays there while the laptop switches workspaces.
//
// Hyprland's Lua config takes no `hyprctl keyword`, so every rule goes
// through `hyprctl eval`: hl.monitor for the mirror and hl.workspace_rule
// for the persistent binding of the pinned workspace.
package display

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const Usage = "valid shape: tesseract display watch | tesseract display status | tesseract display pin <workspace-id>"

// Laptop is the panel the external outputs mirror.
const Laptop = "eDP-1"

// externals are the connectors an external screen shows up on. The first one
// connected, in this order, is the head a pinned workspace lives on.
var externals = []string{"HDMI-A-1", "DP-1", "DP-2"}

// Runner runs hyprctl with args and returns what it printed on stdout.
type Runner func(args ...string) ([]byte, error)

// Display applies the mirror and the pin through Run and keeps the pin in
// Dir, which is runtime state: a reboot starts in the default mirror.
type Display struct {
	Run Runner
	Dir string
}

// RuntimeDir is where the pin lives, $XDG_RUNTIME_DIR/tesseract-display.
func RuntimeDir() (string, error) {
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		return "", errors.New("XDG_RUNTIME_DIR is not set")
	}
	return filepath.Join(runtime, "tesseract-display"), nil
}

// output is one entry of `hyprctl monitors all -j`. MirrorOf is the id of
// the output it mirrors, or "none".
type output struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	MirrorOf string `json:"mirrorOf"`
}

func (o output) mirrors(target output) bool {
	return o.MirrorOf == strconv.Itoa(target.ID)
}

func (o output) mirrorsAnother(target output) bool {
	return o.MirrorOf != "" && o.MirrorOf != "none" && !o.mirrors(target)
}

// Pin is the pinned workspace, or 0 while the external screen mirrors.
func (d Display) Pin() (int, error) {
	data, err := os.ReadFile(filepath.Join(d.Dir, "pin"))
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	workspace, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || workspace < 1 {
		return 0, fmt.Errorf("display pin is not a workspace id: %q", strings.TrimSpace(string(data)))
	}
	return workspace, nil
}

// writePin records the pinned workspace, and with 0 forgets it.
func (d Display) writePin(workspace int) error {
	path := filepath.Join(d.Dir, "pin")
	if workspace == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(d.Dir, 0o700); err != nil {
		return err
	}
	next := path + ".next"
	if err := os.WriteFile(next, []byte(strconv.Itoa(workspace)+"\n"), 0o600); err != nil {
		return err
	}
	return os.Rename(next, path)
}

// state is how Status and Toggle print the pin.
func state(workspace int) string {
	if workspace == 0 {
		return "mirror"
	}
	return "pin " + strconv.Itoa(workspace)
}

// Status is "pin <workspace-id>", or "mirror" with no workspace pinned.
func (d Display) Status() (string, error) {
	workspace, err := d.Pin()
	if err != nil {
		return "", err
	}
	return state(workspace), nil
}

// outputs reads the laptop panel and the connected external outputs, the
// externals in the order the pin picks its head.
func (d Display) outputs() (output, []output, error) {
	laptop := output{Name: Laptop, MirrorOf: "none"}
	data, err := d.Run("monitors", "all", "-j")
	if err != nil {
		return laptop, nil, fmt.Errorf("hyprctl monitors: %w", err)
	}
	var all []output
	if err := json.Unmarshal(data, &all); err != nil {
		return laptop, nil, fmt.Errorf("hyprctl monitors: %w", err)
	}
	var connected []output
	for _, name := range externals {
		for _, each := range all {
			if each.Name == name {
				connected = append(connected, each)
			}
		}
	}
	for _, each := range all {
		if each.Name == Laptop {
			laptop = each
		}
	}
	return laptop, connected, nil
}

// eval runs one Lua statement in Hyprland and reports a refusal.
func (d Display) eval(lua string) error {
	return d.send("eval", lua)
}

func (d Display) send(request, expression string) error {
	out, err := d.Run(request, expression)
	reply := strings.TrimSpace(string(out))
	if err != nil {
		if reply != "" {
			return fmt.Errorf("hyprctl %s %s: %s", request, expression, reply)
		}
		return fmt.Errorf("hyprctl %s %s: %w", request, expression, err)
	}
	if reply != "" && reply != "ok" {
		return fmt.Errorf("hyprctl %s %s: %s", request, expression, reply)
	}
	return nil
}

// monitorRule is the rule for one external output. hl.monitor merges onto
// the rule the output already has, so leaving the mirror takes mirror = "".
func monitorRule(name, mirror string) string {
	return fmt.Sprintf(`hl.monitor({ output = "%s", mode = "preferred", position = "auto", scale = 1, mirror = "%s" })`, name, mirror)
}

// bindRule keeps workspace on the output while the laptop focuses another.
func bindRule(workspace int, name string) string {
	return fmt.Sprintf(`hl.workspace_rule({ workspace = "%d", monitor = "%s", persistent = true })`, workspace, name)
}

// releaseRule switches the binding of workspace off.
func releaseRule(workspace int) string {
	return fmt.Sprintf(`hl.workspace_rule({ workspace = "%d" }):set_enabled(false)`, workspace)
}

// showRule puts workspace in front on the output it was bound to. It checks
// that the workspace arrived there first.
func showRule(workspace int, name string) string {
	return fmt.Sprintf(`local m, w = hl.get_monitor("%s"), hl.get_workspace("%d"); if m and w and w.monitor and w.monitor.name == m.name then m:set_workspace({ workspace = "%d" }) end`, name, workspace, workspace)
}

// retarget makes one connected output mirror target. Hyprland retargets a
// mirror without taking it off the output it mirrored, so an output that
// mirrors another one leaves that mirror first.
func (d Display) retarget(each, target output) error {
	if each.mirrorsAnother(target) {
		if err := d.eval(monitorRule(each.Name, "")); err != nil {
			return err
		}
	}
	return d.eval(monitorRule(each.Name, target.Name))
}

// mirror states the default: each external output at its preferred mode,
// auto position, and scale 1, mirroring the laptop. It states the rule for
// the absent connectors too, so a screen plugged in later mirrors at once.
// The head goes last: an output that mirrors it must leave before the head
// can become a mirror itself.
func (d Display) mirror(laptop output, connected []output) error {
	for index := len(externals) - 1; index >= 0; index-- {
		each := output{Name: externals[index], MirrorOf: "none"}
		for _, found := range connected {
			if found.Name == each.Name {
				each = found
			}
		}
		if err := d.retarget(each, laptop); err != nil {
			return err
		}
	}
	return nil
}

// pin gives workspace the first connected external output: that head stops
// mirroring, every other external mirrors the head, and the workspace is
// bound to the head and shown on it.
func (d Display) pin(workspace int, connected []output) error {
	head := connected[0]
	if err := d.eval(monitorRule(head.Name, "")); err != nil {
		return err
	}
	for _, other := range connected[1:] {
		if err := d.retarget(other, head); err != nil {
			return err
		}
	}
	if err := d.eval(bindRule(workspace, head.Name)); err != nil {
		return err
	}
	return d.eval(showRule(workspace, head.Name))
}

// Apply states the current pin, or the default mirror with no workspace
// pinned. A pin with no external output connected waits for one.
func (d Display) Apply() error {
	workspace, err := d.Pin()
	if err != nil {
		return err
	}
	laptop, connected, err := d.outputs()
	if err != nil {
		return err
	}
	if workspace == 0 {
		return d.mirror(laptop, connected)
	}
	if len(connected) == 0 {
		return nil
	}
	return d.pin(workspace, connected)
}

// Toggle is the navigator's c on workspace. With no external output
// connected it changes nothing. Otherwise it pins the workspace, moves the
// pin to it from another workspace, or, on the pinned workspace, clears the
// pin and restores the mirror. It returns the state it left, as Status does.
func (d Display) Toggle(workspace int) (string, error) {
	pinned, err := d.Pin()
	if err != nil {
		return "", err
	}
	laptop, connected, err := d.outputs()
	if err != nil {
		return "", err
	}
	if len(connected) == 0 {
		return state(pinned), nil
	}
	if pinned == workspace {
		return state(0), d.clear(pinned, laptop, connected)
	}
	if err := d.writePin(workspace); err != nil {
		return "", err
	}
	if err := d.pin(workspace, connected); err != nil {
		return "", err
	}
	if pinned != 0 {
		if err := d.sendHome(pinned); err != nil {
			return "", err
		}
	}
	// The operator pinned from the laptop and keeps working there.
	return state(workspace), d.send("dispatch", fmt.Sprintf(`hl.dsp.focus({ monitor = "%s" })`, Laptop))
}

// clear forgets the pin and restores the mirror. Mirroring the laptop again
// moves every workspace on the head back to the laptop.
func (d Display) clear(pinned int, laptop output, connected []output) error {
	if err := d.writePin(0); err != nil {
		return err
	}
	if err := d.eval(releaseRule(pinned)); err != nil {
		return err
	}
	return d.mirror(laptop, connected)
}

// sendHome releases the workspace the pin left and moves it back to the
// laptop.
func (d Display) sendHome(workspace int) error {
	if err := d.eval(releaseRule(workspace)); err != nil {
		return err
	}
	return d.send("dispatch", fmt.Sprintf(`hl.dsp.workspace.move({ workspace = "%d", monitor = "%s" })`, workspace, Laptop))
}

// Renumber follows the pinned workspace to a new id. Hyprland reports the
// change as changeworkspaceid; a desktop that numbers workspaces by monitor
// renumbers a workspace it finds on the external output. It reports whether
// the pin moved.
func (d Display) Renumber(from, to int) (bool, error) {
	pinned, err := d.Pin()
	if err != nil || pinned == 0 || pinned != from || to < 1 {
		return false, err
	}
	if err := d.writePin(to); err != nil {
		return false, err
	}
	return true, d.eval(releaseRule(from))
}
