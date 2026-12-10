package peer

import (
	"fmt"
	"strings"
	"time"

	"github.com/ryangerardwilson/tesseract/internal/tmux"
)

// An ask is the one line c3po puts into a peer's own conversation, so the
// agent in that pane answers it. It is typed into the pane and submitted,
// only when an agent runs there, only once that agent is idle, and it is
// kept as the notice too. c3po never passes a message body: the line names
// the ask and the reply command, and the agent reads the body with c3po.
const (
	askPendingOption = "@peer_ask_pending"
	// askJoin joins asks that waited for the same busy agent into one line.
	askJoin = " | "
	// askEnterDelay lets the agent's input take the typed line before
	// Enter submits it.
	askEnterDelay = 150 * time.Millisecond
)

// Ask types line into the peer's pane as its agent's next prompt once the
// agent is idle. A pane with no agent is refused, so a shell never runs
// the line. While the agent is mid-turn, or the pane is in a mode, the
// line waits in @peer_ask_pending after any ask already waiting, and a
// detached tesseract __deliver ask types them when the pane settles.
func Ask(api *tmux.API, peerID, line string) error {
	l, err := locate(api, peerID)
	if err != nil {
		return err
	}
	line = oneLine(line)
	if line == "" {
		return fmt.Errorf("an ask needs a line")
	}
	if !api.PaneHasAgent(l.Pane.ID) {
		return fmt.Errorf("peer %s's pane runs no agent, and tesseract types an ask only into an agent", peerID)
	}
	if askWaits(api, l.Pane.ID) {
		if pending := paneOptionValue(api, l.Pane.ID, askPendingOption); pending != "" {
			line = pending + askJoin + line
		}
		if _, err := api.Command("set-option", "-p", "-t", l.Pane.ID, askPendingOption, line); err != nil {
			return err
		}
		return startDelivery(api, "ask", peerID)
	}
	return typeAsk(api, l.Pane.ID, line)
}

// askWaits reports whether an ask must wait: the agent is mid-turn, or the
// pane is in copy or another mode, where typed keys are commands.
func askWaits(api *tmux.API, paneID string) bool {
	out, _ := api.Command("display-message", "-p", "-t", paneID, "#{pane_in_mode}")
	return api.PaneWorking(paneID) || strings.TrimSpace(out) == "1"
}

// typeAsk types line literally into the pane, submits it, and keeps it as
// the notice without touching a notice still waiting there.
func typeAsk(api *tmux.API, paneID, line string) error {
	if _, err := api.Command("send-keys", "-t", paneID, "-l", line); err != nil {
		return err
	}
	time.Sleep(askEnterDelay)
	if _, err := api.Command("send-keys", "-t", paneID, "Enter"); err != nil {
		return err
	}
	_, err := api.Command("set-option", "-p", "-t", paneID, noticeOption, line)
	return err
}

// deliverAsk waits for the peer's pane to settle and then types its
// waiting asks. It gives up after an hour or when the pane is gone, and
// never types into a pane whose agent has left.
func deliverAsk(api *tmux.API, peerID string, every time.Duration, until time.Time) error {
	for {
		l, err := locate(api, peerID)
		if err != nil {
			return err
		}
		line := paneOptionValue(api, l.Pane.ID, askPendingOption)
		if line == "" {
			return nil
		}
		if !api.PaneHasAgent(l.Pane.ID) {
			return fmt.Errorf("peer %s's agent left; its ask is still pending", peerID)
		}
		if !askWaits(api, l.Pane.ID) {
			if _, err := api.Command("set-option", "-p", "-u", "-t", l.Pane.ID, askPendingOption); err != nil {
				return err
			}
			return typeAsk(api, l.Pane.ID, line)
		}
		if time.Now().After(until) {
			return fmt.Errorf("peer %s stayed busy; its ask is still pending", peerID)
		}
		time.Sleep(every)
	}
}
