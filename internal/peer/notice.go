package peer

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/ryangerardwilson/tesseract/internal/tmux"
)

// A notice is one line on a peer's pane border. It is never typed into the
// pane, so the agent's conversation is untouched; the agent reads the
// message with c3po when it chooses.
const (
	noticeOption  = "@peer_notice"
	pendingOption = "@peer_notice_pending"
	// noticeWidth is the most runes a notice keeps.
	noticeWidth = 160
)

// borderFormat shows a pending root request mark and the notice.
const borderFormat = " #{?@peer_request,#{@peer_request} ,}#{@peer_notice} "

// oneLine is s with control characters as spaces, trimmed, and cut to
// noticeWidth runes.
func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > noticeWidth {
		s = string(r[:noticeWidth-1]) + "…"
	}
	return s
}

// Notice shows line on the peer's pane once its agent is idle. While the
// agent is mid-turn the line waits in @peer_notice_pending and a detached
// tesseract __deliver notice moves it when the agent settles. An empty
// line clears the notice.
func Notice(api *tmux.API, peerID, line string) error {
	l, err := locate(api, peerID)
	if err != nil {
		return err
	}
	line = oneLine(line)
	if line == "" {
		_, _ = api.Command("set-option", "-p", "-u", "-t", l.Pane.ID, pendingOption)
		_, err := api.Command("set-option", "-p", "-u", "-t", l.Pane.ID, noticeOption)
		return err
	}
	if api.PaneWorking(l.Pane.ID) {
		if _, err := api.Command("set-option", "-p", "-t", l.Pane.ID, pendingOption, line); err != nil {
			return err
		}
		return startDelivery(api, "notice", peerID)
	}
	return show(api, l.Pane.ID, line)
}

func show(api *tmux.API, paneID, line string) error {
	_, _ = api.Command("set-option", "-p", "-u", "-t", paneID, pendingOption)
	_, err := api.Command("set-option", "-p", "-t", paneID, noticeOption, line)
	return err
}

// startDelivery runs tesseract __deliver notice|ask <peer> detached, so
// the caller does not wait for the agent.
func startDelivery(api *tmux.API, kind, peerID string) error {
	cmd := exec.Command(selfBinary(api), "__deliver", kind, peerID)
	cmd.Env = envList(api)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// deliverPending waits for the peer's agent to settle and then shows its
// pending notice. It gives up after an hour or when the pane is gone.
func deliverPending(api *tmux.API, peerID string, every time.Duration, until time.Time) error {
	for {
		l, err := locate(api, peerID)
		if err != nil {
			return err
		}
		out, _ := api.Command("show-options", "-p", "-qv", "-t", l.Pane.ID, pendingOption)
		line := strings.TrimSpace(out)
		if line == "" {
			return nil
		}
		if !api.PaneWorking(l.Pane.ID) {
			return show(api, l.Pane.ID, line)
		}
		if time.Now().After(until) {
			return fmt.Errorf("peer %s stayed busy; its notice is still pending", peerID)
		}
		time.Sleep(every)
	}
}
