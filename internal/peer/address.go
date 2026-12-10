package peer

import (
	"fmt"
	"strings"

	"github.com/ryangerardwilson/tesseract/internal/tmux"
)

// Resolve is the peer id of the pane at position, 1 being the leftmost, in
// the managed session, read from tmux's live left-to-right order now. An
// address is never stored: closing abc 2 makes abc 3 the new abc 2.
func Resolve(api *tmux.API, session string, position int) (string, error) {
	if !api.HasSession(session) || !isManaged(api, session) {
		return "", fmt.Errorf("%s is not a live managed session", session)
	}
	r, err := row(api, session)
	if err != nil {
		return "", err
	}
	if position < 1 || position > len(r) {
		return "", fmt.Errorf("%s has %d panes; there is no %s %d", session, len(r), session, position)
	}
	if r[position-1].Peer == "" {
		return "", fmt.Errorf("%s %d carries no peer stamp yet", session, position)
	}
	return r[position-1].Peer, nil
}

// PaneOwner is the peer id stamped on pane when the pane sits in a managed
// session, or an error.
func PaneOwner(api *tmux.API, paneID string) (string, error) {
	out, err := api.Command("display-message", "-p", "-t", paneID, "#{session_name}\t#{@peer_id}")
	if err != nil {
		return "", err
	}
	session, peer, _ := strings.Cut(strings.TrimSpace(out), "\t")
	if !isManaged(api, session) || peer == "" {
		return "", fmt.Errorf("pane %s is not a peer of a managed session", paneID)
	}
	return peer, nil
}

// located is where a peer sits now.
type located struct {
	Session  string
	Kind     string
	Position int
	Pane     pane
}

// liveRows lists every peer of every live managed session, by session and
// then left to right.
func liveRows(api *tmux.API) ([]located, error) {
	if err := syncNames(api); err != nil {
		return nil, err
	}
	records, err := list()
	if err != nil {
		return nil, err
	}
	var out []located
	for _, m := range records {
		if !api.HasSession(m.Name) || !isManaged(api, m.Name) {
			continue
		}
		r, err := row(api, m.Name)
		if err != nil {
			return nil, err
		}
		for i, p := range r {
			out = append(out, located{Session: m.Name, Kind: m.Kind, Position: i + 1, Pane: p})
		}
	}
	return out, nil
}

// locate is where the peer sits now.
func locate(api *tmux.API, peerID string) (located, error) {
	rows, err := liveRows(api)
	if err != nil {
		return located{}, err
	}
	for _, l := range rows {
		if l.Pane.Peer == peerID {
			return l, nil
		}
	}
	return located{}, fmt.Errorf("peer %s is not in a live managed session", peerID)
}

// Reapply puts each managed record back on its live session after a
// restore: the options, the hooks, the row, and a stamp on any pane restore
// could not give its saved peer id.
func Reapply(api *tmux.API) error {
	if err := syncNames(api); err != nil {
		return err
	}
	if err := enforceRoot(api); err != nil {
		return err
	}
	records, err := list()
	if err != nil {
		return err
	}
	for _, m := range records {
		if api.HasSession(m.Name) && m.Kind == "work" {
			if err := markLive(api, m); err != nil {
				return err
			}
		}
	}
	return nil
}

// syncNames follows a managed session renamed in tmux: its record takes
// the live name, found by the managed id option.
func syncNames(api *tmux.API) error {
	records, err := list()
	if err != nil || len(records) == 0 {
		return err
	}
	byID := map[string]Managed{}
	for _, m := range records {
		byID[m.ID] = m
	}
	sessions, err := api.ListSessions(true)
	if err != nil {
		return err
	}
	for _, s := range sessions {
		m, ok := byID[sessionOption(api, s.Name, managedIDOption)]
		if ok && m.Name != s.Name && m.Kind == "work" {
			if err := rename(m.Name, s.Name); err != nil {
				return err
			}
		}
	}
	return nil
}
