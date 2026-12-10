package peer

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/ryangerardwilson/tesseract/internal/tmux"
)

// Usage is the valid shapes of the peer commands.
const Usage = "tesseract manage session <name> | tesseract start session <dir> [--attach] [--env NAME=VALUE]... -- <command...> | tesseract resolve session <pane-id> | tesseract stamp pane <pane-id> | tesseract add pane <session> [<dir>] | tesseract enforce row <session> | tesseract list managed | tesseract resolve peer <session> <position> | tesseract resolve pane <pane-id> | tesseract locate peer <peer-id> | tesseract notice peer <peer-id> <line> | tesseract ask peer <peer-id> <line> | tesseract grant link <session> <position> <session> <position> report|task|ask | tesseract revoke link <id> | tesseract list links | tesseract list peers [--json] | tesseract ensure root | tesseract enforce root | tesseract free root pane | tesseract start root <peer-id> jfdi|interventionist -- <command...> | tesseract end root <peer-id> | tesseract mark request <peer-id> <line> | tesseract release | tesseract decline request --pane <pane-id> | tesseract decline request <id> | tesseract list requests [--json] | tesseract list unexplained [--json]"

// IsCommand reports whether argv is a peer command.
func IsCommand(argv []string) bool {
	if len(argv) == 1 && argv[0] == "release" {
		return true
	}
	if len(argv) < 2 {
		return false
	}
	switch argv[0] + " " + argv[1] {
	case "manage session", "start session", "resolve session", "stamp pane", "add pane", "enforce row", "list managed", "resolve peer", "resolve pane", "locate peer",
		"notice peer", "__deliver notice", "ask peer", "__deliver ask", "grant link", "revoke link", "list links", "list peers",
		"ensure root", "enforce root", "free root", "start root", "end root", "mark request", "release request", "decline request", "list requests", "list unexplained":
		return true
	}
	return false
}

// Run runs one peer command.
func Run(argv []string, api *tmux.API, out, errOut io.Writer) int {
	if err := run(argv, api, out); err != nil {
		fmt.Fprintln(errOut, "tesseract:", err)
		return 1
	}
	return 0
}

func run(argv []string, api *tmux.API, out io.Writer) error {
	if len(argv) == 1 && argv[0] == "release" {
		return ReleaseJFDI(api, out)
	}
	words := argv[0] + " " + argv[1]
	args := argv[2:]
	switch {
	case words == "manage session" && len(args) == 1:
		m, err := Manage(api, args[0], "work")
		if err == nil {
			fmt.Fprintf(out, "%s\t%s\t%s\n", m.Name, m.Kind, m.ID)
		}
		return err
	case words == "start session":
		return startSession(api, args, out)
	case words == "resolve session" && len(args) == 1:
		p, err := PaneSession(api, args[0])
		if err == nil {
			fmt.Fprintf(out, "%s\t%s\t%d\n", p.Session, or(p.Kind, "-"), p.PID)
		}
		return err
	case words == "stamp pane" && len(args) == 1:
		id, err := StampPane(api, args[0])
		if err == nil {
			fmt.Fprintln(out, id)
		}
		return err
	case words == "add pane" && (len(args) == 1 || len(args) == 2):
		dir := ""
		if len(args) == 2 {
			dir = args[1]
		}
		id, err := AddPane(api, args[0], dir)
		if err == nil {
			fmt.Fprintln(out, id)
		}
		return err
	case words == "enforce row" && len(args) == 1:
		return EnforceRow(api, args[0])
	case words == "resolve peer" && len(args) == 2:
		position, err := strconv.Atoi(args[1])
		if err != nil {
			return fmt.Errorf("position %q is not a number", args[1])
		}
		id, err := Resolve(api, args[0], position)
		if err == nil {
			fmt.Fprintln(out, id)
		}
		return err
	case words == "resolve pane" && len(args) == 1:
		id, err := PaneOwner(api, args[0])
		if err == nil {
			fmt.Fprintln(out, id)
		}
		return err
	case words == "locate peer" && len(args) == 1:
		l, err := locate(api, args[0])
		if err == nil {
			fmt.Fprintf(out, "%s %d\n", l.Session, l.Position)
		}
		return err
	case words == "notice peer" && len(args) >= 1:
		return Notice(api, args[0], strings.Join(args[1:], " "))
	case words == "__deliver notice" && len(args) == 1:
		return deliverPending(api, args[0], 2*time.Second, time.Now().Add(time.Hour))
	case words == "ask peer" && len(args) >= 2:
		return Ask(api, args[0], strings.Join(args[1:], " "))
	case words == "__deliver ask" && len(args) == 1:
		return deliverAsk(api, args[0], 2*time.Second, time.Now().Add(time.Hour))
	case words == "grant link" && len(args) == 5 && (args[4] == "report" || args[4] == "task" || args[4] == "ask"):
		ids := make([]string, 2)
		for i := range ids {
			position, err := strconv.Atoi(args[2*i+1])
			if err != nil {
				return fmt.Errorf("position %q is not a number", args[2*i+1])
			}
			if ids[i], err = Resolve(api, args[2*i], position); err != nil {
				return err
			}
		}
		got, err := c3po(api, "harness", "link", "grant", ids[0], ids[1], args[4])
		fmt.Fprint(out, got)
		return err
	case words == "revoke link" && len(args) == 1:
		_, err := c3po(api, "harness", "link", "revoke", args[0])
		return err
	case words == "list peers" && (len(args) == 0 || len(args) == 1 && args[0] == "--json"):
		return listPeers(api, len(args) == 1, out)
	case words == "ensure root" && len(args) == 0:
		return EnsureRoot(api)
	case words == "enforce root" && len(args) == 0:
		return enforceRoot(api)
	case words == "free root" && len(args) == 1 && args[0] == "pane":
		id, err := FreeRootPane(api)
		if err == nil {
			fmt.Fprintln(out, id)
		}
		return err
	case words == "start root" && len(args) >= 4 && args[2] == "--":
		return StartRoot(api, args[0], args[1], args[3:])
	case words == "end root" && len(args) == 1:
		return EndRoot(api, args[0])
	case words == "mark request" && len(args) >= 1:
		return MarkRequest(api, args[0], strings.Join(args[1:], " "))
	case (words == "release request" || words == "decline request") && len(args) == 2 && args[0] == "--pane":
		return Decide(api, args[1], argv[0], out)
	case (words == "release request" || words == "decline request") && len(args) == 1:
		return DecideByID(api, args[0], argv[0], out)
	case words == "list requests" && (len(args) == 0 || len(args) == 1 && args[0] == "--json"):
		return listRequests(api, len(args) == 1, out)
	case words == "list unexplained" && (len(args) == 0 || len(args) == 1 && args[0] == "--json"):
		return listUnexplained(api, len(args) == 1, out)
	case words == "list links" && len(args) == 0:
		return listLinks(api, out)
	case words == "list managed" && len(args) == 0:
		all, err := list()
		for _, m := range all {
			fmt.Fprintf(out, "%s\t%s\t%s\n", m.Name, m.Kind, m.ID)
		}
		return err
	}
	return fmt.Errorf("valid shape: %s", Usage)
}

// startSession is tesseract start session: it prints the new session's
// name and pane, or with --attach becomes the tmux client attached to it.
func startSession(api *tmux.API, args []string, out io.Writer) error {
	dir, attachTo, env, argv, err := parseStart(args)
	if err != nil {
		return err
	}
	s, err := StartSession(api, dir, env, argv)
	if err != nil {
		return err
	}
	if attachTo {
		return attach(api, s.Name)
	}
	fmt.Fprintf(out, "%s\t%s\n", s.Name, s.Pane)
	return nil
}

func or(v, fallback string) string {
	if v != "" {
		return v
	}
	return fallback
}

// listLinks prints c3po's links with each peer at its live address.
func listLinks(api *tmux.API, out io.Writer) error {
	got, err := c3po(api, "harness", "link", "list")
	if err != nil {
		return err
	}
	for _, line := range strings.Split(strings.TrimSpace(got), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 5 {
			continue
		}
		fmt.Fprintf(out, "%s\t%s\t%s\t%s\t%s\n", f[0], addressOf(api, f[1]), addressOf(api, f[2]), f[3], f[4])
	}
	return nil
}

// addressOf is the peer's live address, or its id when it is not placed.
func addressOf(api *tmux.API, peerID string) string {
	if l, err := locate(api, peerID); err == nil {
		return fmt.Sprintf("%s %d", l.Session, l.Position)
	}
	return peerID
}
