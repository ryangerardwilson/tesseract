package peer

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/ryangerardwilson/tesseract/internal/tmux"
)

// RootSessionName is the permanent session that holds root agents.
const RootSessionName = tmux.RootSessionName

// Session options tesseract sets on a managed session, and the pane option
// that carries a pane's peer id.
const (
	managedOption   = "@tesseract_managed"
	managedIDOption = "@tesseract_managed_id"
	kindOption      = "@tesseract_kind"
	peerOption      = "@peer_id"
)

// rowHooks run tesseract enforce row after a split, a new window, and a
// window linked into the session, which is what break-pane makes. tmux 3.8
// has no join-pane hook; a joined pane is put back by the next enforce row.
var rowHooks = []string{"after-split-window", "after-new-window", "window-linked"}

// ValidName says why name cannot be a managed work session, or nil.
func ValidName(name string) error {
	return tmux.ValidManagedName(name)
}

// pane is one tmux pane as the row rule reads it.
type pane struct {
	ID      string
	Window  int
	Left    int
	Top     int
	Peer    string
	Command string
	Path    string
}

const paneFormat = "#{pane_id}\t#{window_index}\t#{pane_left}\t#{pane_top}\t#{@peer_id}\t#{pane_current_command}\t#{pane_current_path}"

// panes lists every pane of session, by window and then left to right.
func panes(api *tmux.API, session string) ([]pane, error) {
	out, err := api.Command("list-panes", "-s", "-t", sessionTarget(session), "-F", paneFormat)
	if err != nil {
		return nil, err
	}
	var all []pane
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.SplitN(line, "\t", 7)
		for len(f) < 7 {
			f = append(f, "")
		}
		window, _ := strconv.Atoi(f[1])
		left, _ := strconv.Atoi(f[2])
		top, _ := strconv.Atoi(f[3])
		all = append(all, pane{ID: f[0], Window: window, Left: left, Top: top, Peer: f[4], Command: f[5], Path: f[6]})
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Window != all[j].Window {
			return all[i].Window < all[j].Window
		}
		if all[i].Left != all[j].Left {
			return all[i].Left < all[j].Left
		}
		return all[i].Top < all[j].Top
	})
	return all, nil
}

// row is the first window's panes left to right: the addressable peers.
func row(api *tmux.API, session string) ([]pane, error) {
	all, err := panes(api, session)
	if err != nil || len(all) == 0 {
		return nil, err
	}
	var out []pane
	for _, p := range all {
		if p.Window == all[0].Window {
			out = append(out, p)
		}
	}
	return out, nil
}

func paneNumber(id string) int {
	n, _ := strconv.Atoi(strings.TrimPrefix(id, "%"))
	return n
}

// sessionOption reads one session option, "" when unset.
func sessionOption(api *tmux.API, session, name string) string {
	out, err := api.Command("show-options", "-qv", "-t", sessionTarget(session), name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// isManaged reports whether the live session carries the managed option.
func isManaged(api *tmux.API, session string) bool {
	return sessionOption(api, session, managedOption) == "1"
}

// selfBinary is the tesseract the row hooks run: TESSERACT_BIN in the API's
// environment, or this executable.
func selfBinary(api *tmux.API) string {
	if bin := api.Env["TESSERACT_BIN"]; bin != "" {
		return bin
	}
	if self, err := os.Executable(); err == nil {
		return self
	}
	return "tesseract"
}

// Manage marks the live session name managed with kind, records it, lays
// its panes into one row, and sets the hooks that keep the row.
func Manage(api *tmux.API, name, kind string) (Managed, error) {
	if kind == "work" {
		if err := ValidName(name); err != nil {
			return Managed{}, err
		}
	}
	if !api.HasSession(name) {
		return Managed{}, fmt.Errorf("no live session %s", name)
	}
	windows, err := api.ListWindows(name)
	if err != nil {
		return Managed{}, err
	}
	if len(windows) > 1 {
		return Managed{}, fmt.Errorf("session %s has %d windows; a managed session has one window of panes side by side", name, len(windows))
	}
	m, err := record(name, kind)
	if err != nil {
		return Managed{}, err
	}
	return m, markLive(api, m)
}

// markLive puts the record's options and hooks on the live session and lays
// its panes into one row.
func markLive(api *tmux.API, m Managed) error {
	target := sessionTarget(m.Name)
	if _, err := api.Command("set-option", "-t", target, managedOption, "1"); err != nil {
		return err
	}
	if _, err := api.Command("set-option", "-t", target, kindOption, m.Kind); err != nil {
		return err
	}
	if _, err := api.Command("set-option", "-t", target, managedIDOption, m.ID); err != nil {
		return err
	}
	for _, option := range [][2]string{{"pane-border-status", "top"}, {"pane-border-format", borderFormat}} {
		if _, err := api.Command("set-option", "-w", "-t", target, option[0], option[1]); err != nil {
			return err
		}
	}
	enforce := fmt.Sprintf("run-shell -b \"%s enforce row '#{session_name}' >/dev/null 2>&1\"", selfBinary(api))
	for _, hook := range rowHooks {
		if _, err := api.Command("set-hook", "-t", target, hook, enforce); err != nil {
			return err
		}
	}
	if err := layRow(api, m.Name); err != nil {
		return err
	}
	return stampRow(api, m.Name)
}

func layRow(api *tmux.API, session string) error {
	r, err := row(api, session)
	if err != nil || len(r) == 0 {
		return err
	}
	_, err = api.Command("select-layout", "-t", fmt.Sprintf("%s:%d", session, r[0].Window), "even-horizontal")
	return err
}

// EnforceRow puts a managed session back into one row. A pane in another
// window is joined back at the right when it carries a peer stamp and
// killed when it does not, since only a fresh split or new window lacks
// one. In each column of the first window one pane stays: a stamped one
// first, then the oldest; the other unstamped panes are killed. Then the
// window is laid out even-horizontal. A stamped pane is never killed.
func EnforceRow(api *tmux.API, session string) error {
	if !isManaged(api, session) {
		return nil
	}
	all, err := panes(api, session)
	if err != nil || len(all) == 0 {
		return err
	}
	first := all[0].Window
	var outside []pane
	columns := map[int][]pane{}
	for _, p := range all {
		if p.Window != first {
			outside = append(outside, p)
			continue
		}
		columns[p.Left] = append(columns[p.Left], p)
	}
	for _, column := range columns {
		if len(column) < 2 {
			continue
		}
		keep := column[0]
		for _, p := range column[1:] {
			if (p.Peer != "" && keep.Peer == "") || (p.Peer != "") == (keep.Peer != "") && paneNumber(p.ID) < paneNumber(keep.ID) {
				keep = p
			}
		}
		for _, p := range column {
			if p.ID != keep.ID && p.Peer == "" {
				if _, err := api.Command("kill-pane", "-t", p.ID); err != nil {
					return err
				}
			}
		}
	}
	for _, p := range outside {
		if p.Peer == "" {
			if _, err := api.Command("kill-pane", "-t", p.ID); err != nil {
				return err
			}
			continue
		}
		r, err := row(api, session)
		if err != nil {
			return err
		}
		if _, err := api.Command("join-pane", "-d", "-h", "-s", p.ID, "-t", r[len(r)-1].ID); err != nil {
			return err
		}
	}
	if err := layRow(api, session); err != nil {
		return err
	}
	return stampRow(api, session)
}

// stampRow gives each pane of the row without a peer stamp a new peer
// from c3po harness peer open, root in the root session, and stamps its id
// on the pane as @peer_id. The stamp is set with -o, which tmux refuses
// when a hook running at the same time stamped the pane first; the extra
// peer is then closed.
func stampRow(api *tmux.API, session string) error {
	r, err := row(api, session)
	if err != nil {
		return err
	}
	open := []string{"harness", "peer", "open"}
	if sessionOption(api, session, kindOption) == "root" {
		open = append(open, "--root")
	}
	for _, p := range r {
		if p.Peer != "" {
			continue
		}
		out, err := c3po(api, open...)
		if err != nil {
			return err
		}
		id := strings.TrimSpace(out)
		if id == "" {
			return fmt.Errorf("c3po harness peer open printed no id")
		}
		if _, err := api.Command("set-option", "-p", "-o", "-t", p.ID, peerOption, id); err != nil {
			_, _ = c3po(api, "harness", "peer", "close", id)
		}
	}
	return nil
}

// AddPane adds a pane at the right of a managed session's row, in dir or
// the rightmost pane's directory, and returns its pane id.
func AddPane(api *tmux.API, session, dir string) (string, error) {
	if !isManaged(api, session) {
		return "", fmt.Errorf("session %s is not managed; run tesseract manage session %s first", session, session)
	}
	r, err := row(api, session)
	if err != nil {
		return "", err
	}
	if len(r) == 0 {
		return "", fmt.Errorf("session %s has no panes", session)
	}
	last := r[len(r)-1]
	if dir == "" {
		dir = last.Path
	}
	args := []string{"split-window", "-d", "-h", "-t", last.ID, "-P", "-F", "#{pane_id}"}
	if dir != "" {
		args = append(args, "-c", dir)
	}
	out, err := api.Command(args...)
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(out)
	return id, EnforceRow(api, session)
}

// sessionTarget names a session exactly, with the colon tmux 3.8 needs
// for session options and hooks.
func sessionTarget(session string) string {
	return tmux.SessionTarget(session) + ":"
}
