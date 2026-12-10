package peer

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/ryangerardwilson/tesseract/internal/tmux"
)

// The root session is permanent once the operator makes it: tesseract
// recreates it on restore, attach, and when any session closes, and
// refuses to rename or kill it. Root panes look different from work
// panes, and a jfdi pane from an interventionist pane.

const (
	requestOption  = "@peer_request"
	rootModeOption = "@root_mode"
)

// Root window and pane looks. A pane's window-style overrides the window's.
var (
	rootWindowStyle = "bg=#1c1026"
	rootModeStyle   = map[string]string{"jfdi": "bg=#2e0b0b", "interventionist": "bg=#0b1a2e"}
)

// EnsureRoot makes the root session when it is missing and marks it
// managed, kind root, with its look and the hook that keeps it.
func EnsureRoot(api *tmux.API) error {
	if !api.HasSession(RootSessionName) {
		if _, err := api.Command("new-session", "-d", "-s", RootSessionName, "-c", api.DefaultStartDirectory()); err != nil {
			return err
		}
	}
	if _, err := Manage(api, RootSessionName, "root"); err != nil {
		return err
	}
	target := sessionTarget(RootSessionName)
	for _, option := range [][2]string{{"window-style", rootWindowStyle}, {"pane-border-style", "fg=red"},
		{"pane-active-border-style", "fg=brightred"}} {
		if _, err := api.Command("set-option", "-w", "-t", target, option[0], option[1]); err != nil {
			return err
		}
	}
	keep := fmt.Sprintf("run-shell -b \"%s enforce root >/dev/null 2>&1\"", selfBinary(api))
	_, err := api.Command("set-hook", "-g", "session-closed", keep)
	return err
}

// enforceRoot remakes the root session when its record exists and it is
// gone, and puts a renamed root back under its name.
func enforceRoot(api *tmux.API) error {
	m, ok, err := lookup(RootSessionName)
	if err != nil || !ok {
		return err
	}
	sessions, err := api.ListSessions(true)
	if err != nil {
		return err
	}
	for _, s := range sessions {
		if s.Name != RootSessionName && sessionOption(api, s.Name, managedIDOption) == m.ID {
			if _, err := api.Command("rename-session", "-t", tmux.SessionTarget(s.Name), RootSessionName); err != nil {
				return err
			}
		}
	}
	return EnsureRoot(api)
}

// isShell reports whether a pane's command is an idle shell.
func isShell(command string) bool {
	switch command {
	case "bash", "zsh", "sh", "fish", "dash", "ksh":
		return true
	}
	return false
}

// FreeRootPane is the peer of a root pane that holds no run and runs only
// a shell, after adding a pane when none does.
func FreeRootPane(api *tmux.API) (string, error) {
	if err := EnsureRoot(api); err != nil {
		return "", err
	}
	r, err := row(api, RootSessionName)
	if err != nil {
		return "", err
	}
	for _, p := range r {
		if p.Peer != "" && isShell(p.Command) && paneOptionValue(api, p.ID, rootModeOption) == "" {
			return p.Peer, nil
		}
	}
	id, err := AddPane(api, RootSessionName, "")
	if err != nil {
		return "", err
	}
	return paneOptionValue(api, id, peerOption), nil
}

func paneOptionValue(api *tmux.API, paneID, name string) string {
	out, err := api.Command("show-options", "-p", "-qv", "-t", paneID, name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// rootPane is where a root peer sits, or an error when it is not a pane of
// the root session.
func rootPane(api *tmux.API, peerID string) (pane, error) {
	l, err := locate(api, peerID)
	if err != nil {
		return pane{}, err
	}
	if l.Session != RootSessionName {
		return pane{}, fmt.Errorf("peer %s sits in %s, not the root session", peerID, l.Session)
	}
	return l.Pane, nil
}

// StartRoot runs argv in a root peer's pane, styled for mode, and returns
// the pane to a shell when argv ends.
func StartRoot(api *tmux.API, peerID, mode string, argv []string) error {
	style, ok := rootModeStyle[mode]
	if !ok || len(argv) == 0 {
		return fmt.Errorf("start root takes jfdi or interventionist and a command")
	}
	p, err := rootPane(api, peerID)
	if err != nil {
		return err
	}
	if _, err := api.Command("set-option", "-p", "-t", p.ID, rootModeOption, mode); err != nil {
		return err
	}
	if _, err := api.Command("set-option", "-p", "-t", p.ID, "window-style", style); err != nil {
		return err
	}
	quoted := make([]string, len(argv))
	for i, a := range argv {
		quoted[i] = tmux.ShellQuote(a)
	}
	command := strings.Join(quoted, " ") + `; exec "${SHELL:-/bin/sh}"`
	_, err = api.Command("respawn-pane", "-k", "-t", p.ID, "-c", api.DefaultStartDirectory(), command)
	return err
}

// EndRoot gives a root pane back its free look.
func EndRoot(api *tmux.API, peerID string) error {
	p, err := rootPane(api, peerID)
	if err != nil {
		return err
	}
	_, _ = api.Command("set-option", "-p", "-u", "-t", p.ID, rootModeOption)
	_, err = api.Command("set-option", "-p", "-u", "-t", p.ID, "window-style")
	return err
}

// MarkRequest marks a peer's pane with a pending root request; an empty
// line clears it.
func MarkRequest(api *tmux.API, peerID, line string) error {
	l, err := locate(api, peerID)
	if err != nil {
		return err
	}
	line = oneLine(line)
	if line == "" {
		_, err = api.Command("set-option", "-p", "-u", "-t", l.Pane.ID, requestOption)
		return err
	}
	_, err = api.Command("set-option", "-p", "-t", l.Pane.ID, requestOption, "["+line+"]")
	return err
}

// request is one row of c3po harness root pending --json.
type request struct {
	ID            int    `json:"id"`
	Kind          string `json:"kind"`
	Peer          string `json:"peer"`
	Want          string `json:"want"`
	Session       string `json:"requested_by_session_id"`
	RefusedAction string `json:"refused_action"`
	Guard         string `json:"guard"`
	RefusedDetail string `json:"refused_detail"`
}

func pending(api *tmux.API, args ...string) ([]request, error) {
	out, err := c3po(api, append([]string{"harness", "root", "pending"}, append(args, "--json")...)...)
	if err != nil {
		return nil, err
	}
	var rows []request
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		return nil, fmt.Errorf("c3po harness root pending: %w", err)
	}
	return rows, nil
}

// Decide is the release key and its decline: the oldest pending request
// of the peer in paneID goes to c3po harness root release or decline. It
// says what happened on the pane's status line.
func Decide(api *tmux.API, paneID, verb string, out io.Writer) error {
	peerID, err := PaneOwner(api, paneID)
	if err != nil {
		return err
	}
	rows, err := pending(api, "--peer", peerID)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		_, _ = api.Command("display-message", "-t", paneID, "tesseract: no pending root request here")
		return fmt.Errorf("peer %s has no pending root request", peerID)
	}
	got, err := c3po(api, "harness", "root", verb, fmt.Sprint(rows[0].ID))
	msg := strings.TrimSpace(got)
	if err != nil {
		msg = err.Error()
	}
	fmt.Fprintln(out, msg)
	_, _ = api.Command("display-message", "-t", paneID, "tesseract: "+oneLine(msg))
	return err
}

// listRequests prints the pending root requests with each requester's
// live address.
func listRequests(api *tmux.API, asJSON bool, out io.Writer) error {
	rows, err := pending(api)
	if err != nil {
		return err
	}
	if asJSON {
		return json.NewEncoder(out).Encode(rows)
	}
	for _, r := range rows {
		first, _, _ := strings.Cut(r.Want, "\n")
		refused := ""
		if r.Guard != "" {
			refused = fmt.Sprintf("\trefused %s by %s", r.RefusedAction, r.Guard)
		}
		fmt.Fprintf(out, "%d\t%s\t%s\t%s%s\n", r.ID, r.Kind, addressOf(api, r.Peer), first, refused)
	}
	return nil
}

// ReleaseJFDI releases every pending jfdi request. An intervention stays
// pending. No request id is taken.
func ReleaseJFDI(api *tmux.API, out io.Writer) error {
	rows, err := pending(api)
	if err != nil {
		return err
	}
	var first error
	n := 0
	for _, r := range rows {
		if r.Kind != "jfdi" {
			continue
		}
		n++
		got, err := c3po(api, "harness", "root", "release", fmt.Sprint(r.ID))
		fmt.Fprint(out, got)
		if err != nil && first == nil {
			first = err
		}
	}
	if n == 0 {
		fmt.Fprintln(out, "no pending jfdi request")
	}
	return first
}

// DecideByID releases or declines one request from the approval view.
func DecideByID(api *tmux.API, id, verb string, out io.Writer) error {
	got, err := c3po(api, "harness", "root", verb, id)
	fmt.Fprint(out, got)
	return err
}

// rootRun is one row of c3po harness root unexplained --json.
type rootRun struct {
	ID      int    `json:"id"`
	Peer    string `json:"peer_id"`
	Agent   string `json:"agent"`
	Request int    `json:"request_id"`
	Want    string `json:"want"`
	Session string `json:"requested_by_session_id"`
	Ended   int64  `json:"ended_at"`
	Repos   string `json:"repos"`
}

// listUnexplained prints the jfdi runs no one has explained yet.
func listUnexplained(api *tmux.API, asJSON bool, out io.Writer) error {
	got, err := c3po(api, "harness", "root", "unexplained", "--json")
	if err != nil {
		return err
	}
	var rows []rootRun
	if err := json.Unmarshal([]byte(got), &rows); err != nil {
		return fmt.Errorf("c3po harness root unexplained: %w", err)
	}
	if asJSON {
		return json.NewEncoder(out).Encode(rows)
	}
	for _, r := range rows {
		what, _, _ := strings.Cut(r.Want, "\n")
		if r.Request == 0 {
			what = "started by the operator in a root pane"
		}
		state := "running"
		if r.Ended != 0 {
			state = "ended"
		}
		fmt.Fprintf(out, "%d\t%s\t%s\t%s\n", r.ID, r.Agent, state, what)
	}
	return nil
}
