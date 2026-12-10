package peer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// waitPane waits until the pane's text holds want.
func waitPane(t *testing.T, api interface {
	Command(...string) (string, error)
}, paneID, want string) string {
	t.Helper()
	var text string
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		text, _ = api.Command("capture-pane", "-p", "-J", "-t", paneID)
		if strings.Contains(text, want) {
			return text
		}
	}
	t.Fatalf("pane %s never showed %q:\n%s", paneID, want, text)
	return ""
}

// An ask is typed into the peer's own conversation, as one line, only when
// an agent runs in the pane, and waits while the pane is in a mode.
func TestAskIsTypedIntoTheAgentsConversation(t *testing.T) {
	api := privateServer(t)
	newSession(t, api, "xyz")
	cli(t, api, "manage", "session", "xyz")
	r, _ := row(api, "xyz")
	pane := r[0].ID
	before := mustTmux(t, api, "capture-pane", "-p", "-t", pane)
	if out, code := cli(t, api, "ask", "peer", "peer1", "ask 4 from abc 3: answer with c3po harness reply 4"); code == 0 || !strings.Contains(out, "runs no agent") {
		t.Fatalf("an ask into a shell: %d %s", code, out)
	}
	if after := mustTmux(t, api, "capture-pane", "-p", "-t", pane); after != before {
		t.Fatalf("an ask reached a shell: %q", after)
	}

	// A stand-in agent named claude echoes each line it is given.
	agent := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(agent, []byte("#!/bin/sh\nwhile IFS= read -r line; do printf 'got:%s\\n' \"$line\"; done\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustTmux(t, api, "respawn-pane", "-k", "-t", pane, agent)
	for deadline := time.Now().Add(5 * time.Second); !api.PaneHasAgent(pane); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the stand-in agent never started")
		}
	}
	if out, code := cli(t, api, "ask", "peer", "peer1", "ask 4 from abc 3:\nanswer with c3po harness reply 4\x1b[31m"); code != 0 {
		t.Fatal(out)
	}
	waitPane(t, api, pane, "got:ask 4 from abc 3: answer with c3po harness reply 4 [31m")
	if got := paneOption(t, api, pane, noticeOption); got != "ask 4 from abc 3: answer with c3po harness reply 4 [31m" {
		t.Fatalf("border %q", got)
	}
	if _, code := cli(t, api, "ask", "peer", "peer1"); code == 0 {
		t.Fatal("an ask with no line")
	}

	// In copy mode typed keys are commands, so asks wait and join.
	mustTmux(t, api, "copy-mode", "-t", pane)
	for _, line := range []string{"ask 5 from abc 3: reply 5", "ask 6 from abc 2: reply 6"} {
		if out, code := cli(t, api, "ask", "peer", "peer1", line); code != 0 {
			t.Fatal(out)
		}
	}
	if got := paneOption(t, api, pane, askPendingOption); got != "ask 5 from abc 3: reply 5 | ask 6 from abc 2: reply 6" {
		t.Fatalf("pending %q", got)
	}
	if err := deliverAsk(api, "peer1", time.Millisecond, time.Now().Add(50*time.Millisecond)); err == nil {
		t.Fatal("an ask was typed into a pane in copy mode")
	}
	mustTmux(t, api, "send-keys", "-t", pane, "-X", "cancel")
	if err := deliverAsk(api, "peer1", 10*time.Millisecond, time.Now().Add(5*time.Second)); err != nil {
		t.Fatal(err)
	}
	waitPane(t, api, pane, "got:ask 5 from abc 3: reply 5 | ask 6 from abc 2: reply 6")
	if got := paneOption(t, api, pane, askPendingOption); got != "" {
		t.Fatalf("pending after delivery %q", got)
	}
	if _, code := cli(t, api, "ask", "peer", "nobody", "x"); code == 0 {
		t.Fatal("an ask to an unplaced peer")
	}
}

// The operator grants an ask link by address, as a report or task link.
func TestGrantAskLinkByAddress(t *testing.T) {
	api := privateServer(t)
	for _, name := range []string{"abc", "xyz"} {
		newSession(t, api, name)
		cli(t, api, "manage", "session", name)
	}
	fakeReply(t, api, "harness-link-grant-peer1", "8\n")
	if out, code := cli(t, api, "grant", "link", "abc", "1", "xyz", "1", "ask"); code != 0 || strings.TrimSpace(out) != "8" {
		t.Fatalf("grant ask: %d %q", code, out)
	}
	if !strings.Contains(fakeCalls(t, api), "harness link grant peer1 peer2 ask") {
		t.Fatalf("calls: %s", fakeCalls(t, api))
	}
	if _, code := cli(t, api, "grant", "link", "abc", "1", "xyz", "1", "question"); code == 0 {
		t.Fatal("a link of another kind")
	}
}
