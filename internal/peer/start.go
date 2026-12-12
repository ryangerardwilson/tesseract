package peer

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/ryangerardwilson/tesseract/internal/snapshot"
	"github.com/ryangerardwilson/tesseract/internal/tmux"
)

// An agent start asks tesseract where its pane is, and tesseract makes the
// session it runs in managed. c3po decides what to start; tesseract owns
// the tmux session, its name, and its row.

// Place is the session a pane sits in: its name, its managed kind (work,
// root, or "" when it is not managed), and the pid of the pane's first
// process, so the caller can check it really runs in that pane.
type Place struct {
	Session string
	Kind    string
	PID     int
}

// PaneSession is where the live pane id sits, read from tmux now.
func PaneSession(api *tmux.API, pane string) (Place, error) {
	if !strings.HasPrefix(pane, "%") {
		return Place{}, fmt.Errorf("%q is not a tmux pane id", pane)
	}
	out, err := api.Command("display-message", "-p", "-t", pane, "#{pane_id}\t#{session_name}\t#{pane_pid}")
	if err != nil {
		return Place{}, err
	}
	f := strings.Split(strings.TrimSpace(out), "\t")
	if len(f) != 3 || f[0] != pane {
		return Place{}, fmt.Errorf("no live pane %s", pane)
	}
	pid, err := strconv.Atoi(f[2])
	if err != nil {
		return Place{}, fmt.Errorf("pane %s has no pid: %q", pane, f[2])
	}
	p := Place{Session: f[1], PID: pid}
	if isManaged(api, p.Session) {
		p.Kind = sessionOption(api, p.Session, kindOption)
	}
	return p, nil
}

// StampPane is the peer id of the live pane, stamping the panes of its
// managed session's row that have none. It neither kills nor moves a pane.
func StampPane(api *tmux.API, pane string) (string, error) {
	p, err := PaneSession(api, pane)
	if err != nil {
		return "", err
	}
	if p.Kind == "" {
		return "", fmt.Errorf("pane %s is in session %s, which is not managed", pane, p.Session)
	}
	if id := paneOptionValue(api, pane, peerOption); id != "" {
		return id, nil
	}
	if err := stampRow(api, p.Session); err != nil {
		return "", err
	}
	if id := paneOptionValue(api, pane, peerOption); id != "" {
		return id, nil
	}
	return "", fmt.Errorf("pane %s is not in the row of session %s, so it has no peer", pane, p.Session)
}

// Started is the managed session StartSession made and the pane that runs
// the command.
type Started struct {
	Name string
	Pane string
}

// StartSession makes a new detached managed work session for dir, named
// from dir, and runs argv in its one pane with env added, in dir. The
// session is made with a shell, managed, which stamps its pane, and the
// shell is then replaced by argv, so the command starts in a managed pane
// that already has its peer. No other session is touched.
func StartSession(api *tmux.API, dir string, env, argv []string) (Started, error) {
	if len(argv) == 0 {
		return Started{}, fmt.Errorf("start session needs a command")
	}
	for _, kv := range env {
		if name, _, ok := strings.Cut(kv, "="); !ok || name == "" {
			return Started{}, fmt.Errorf("--env takes NAME=VALUE, not %q", kv)
		}
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return Started{}, err
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return Started{}, fmt.Errorf("%s is not a directory", dir)
	}
	name, err := freeName(api, dir)
	if err != nil {
		return Started{}, err
	}
	out, err := api.Command("new-session", "-d", "-s", name, "-c", dir, "-P", "-F", "#{pane_id}")
	if err != nil {
		return Started{}, err
	}
	pane := strings.TrimSpace(out)
	if _, err := Manage(api, name, "work"); err != nil {
		_, _ = api.Command("kill-session", "-t", tmux.SessionTarget(name))
		return Started{}, err
	}
	args := []string{"respawn-pane", "-k", "-t", pane, "-c", dir}
	for _, kv := range env {
		args = append(args, "-e", kv)
	}
	if _, err := api.Command(append(append(args, "--"), argv...)...); err != nil {
		return Started{}, err
	}
	return Started{Name: name, Pane: pane}, nil
}

// nameUnsafe is every run of characters a managed session name cannot hold.
var nameUnsafe = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

// sessionBase is dir's last element made a managed session name: each run
// of other characters becomes '-', with none at either end; "agent" when
// nothing is left.
func sessionBase(dir string) string {
	base := strings.Trim(nameUnsafe.ReplaceAllString(filepath.Base(filepath.Clean(dir)), "-"), "-")
	if base == "" {
		return "agent"
	}
	return base
}

// freeName is the first of base, base-2, base-3, ... that is a valid
// managed name, never root or index, and neither a live session nor a
// record that still holds its name. Records first follow sessions renamed
// in tmux. A record holds its name while that session is live or the saved
// snapshot will bring it back; the root record always does. A work record
// with neither is stale: freeName removes it and takes the name.
func freeName(api *tmux.API, dir string) (string, error) {
	if err := syncNames(api); err != nil {
		return "", err
	}
	var saved []string
	loaded := false
	base := sessionBase(dir)
	for n := 1; n < 1000; n++ {
		name := base
		if n > 1 {
			name = fmt.Sprintf("%s-%d", base, n)
		}
		if ValidName(name) != nil || api.HasSession(name) {
			continue
		}
		m, recorded, err := lookup(name)
		if err != nil {
			return "", err
		}
		if !recorded {
			return name, nil
		}
		if !loaded {
			if saved, err = snapshot.SavedSessionOrder(api.Env["HOME"]); err != nil {
				return "", err
			}
			loaded = true
		}
		if m.Kind != "work" || slices.Contains(saved, name) {
			continue
		}
		if err := forget(name); err != nil {
			return "", err
		}
		return name, nil
	}
	return "", fmt.Errorf("no free session name for %s", dir)
}

// attach makes this process the tmux client of the session.
func attach(api *tmux.API, name string) error {
	bin, err := exec.LookPath("tmux")
	if err != nil {
		return err
	}
	return syscall.Exec(bin, []string{"tmux", "attach-session", "-t", tmux.SessionTarget(name)}, envList(api))
}

// parseStart reads start session's arguments: <dir> [--attach] [--env
// NAME=VALUE]... -- <command...>.
func parseStart(args []string) (dir string, attachTo bool, env, argv []string, err error) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return "", false, nil, nil, fmt.Errorf("start session needs a directory")
	}
	dir = args[0]
	for i := 1; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--":
			if i+1 == len(args) {
				return "", false, nil, nil, fmt.Errorf("start session needs a command after --")
			}
			return dir, attachTo, env, args[i+1:], nil
		case a == "--attach":
			attachTo = true
		case a == "--env" && i+1 < len(args):
			i++
			env = append(env, args[i])
		default:
			return "", false, nil, nil, fmt.Errorf("unexpected argument %q; the command follows --", a)
		}
	}
	return "", false, nil, nil, fmt.Errorf("start session needs -- and a command")
}
