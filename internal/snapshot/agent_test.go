package snapshot

import (
	"os/exec"
	"testing"
	"time"
)

type agentPoll struct {
	at       int64
	attached bool
	total    int
	working  int
}

func TestNextAgentStateMarksUnseenWork(t *testing.T) {
	tests := []struct {
		name        string
		start       agentState
		polls       []agentPoll
		wantSettled int64
		wantSeen    int64
		wantUnseen  bool
	}{
		{
			name: "working then idle while detached",
			polls: []agentPoll{
				{at: 100, total: 1, working: 1},
				{at: 110, total: 1},
			},
			wantSettled: 110,
			wantUnseen:  true,
		},
		{
			name: "a later idle poll keeps the settled time",
			polls: []agentPoll{
				{at: 100, total: 1, working: 1},
				{at: 110, total: 1},
				{at: 120, total: 1},
				{at: 130, total: 2},
			},
			wantSettled: 110,
			wantUnseen:  true,
		},
		{
			name: "attached while it settles",
			polls: []agentPoll{
				{at: 100, attached: true, total: 1, working: 1},
				{at: 110, attached: true, total: 1},
			},
			wantSettled: 110,
			wantSeen:    110,
		},
		{
			name: "left before it finished",
			polls: []agentPoll{
				{at: 100, attached: true, total: 1, working: 1},
				{at: 105, total: 1, working: 1},
				{at: 110, total: 1},
			},
			wantSettled: 110,
			wantSeen:    100,
			wantUnseen:  true,
		},
		{
			name: "attach after it settled",
			polls: []agentPoll{
				{at: 100, total: 1, working: 1},
				{at: 110, total: 1},
				{at: 120, attached: true, total: 1},
			},
			wantSettled: 110,
			wantSeen:    120,
		},
		{
			name:  "working with an older settled time",
			start: agentState{SettledAt: 50, SeenAt: 10},
			polls: []agentPoll{
				{at: 100, total: 2, working: 1},
			},
			wantSettled: 50,
			wantSeen:    10,
		},
		{
			name:  "no agent panes clears the settled time",
			start: agentState{WasWorking: true, SettledAt: 50, SeenAt: 10},
			polls: []agentPoll{
				{at: 100},
			},
			wantSeen: 10,
		},
		{
			name:  "the first settle after a restore is seen",
			start: restoredAgentState(agentState{WasWorking: true, SettledAt: 50, SeenAt: 10}, 90),
			polls: []agentPoll{
				{at: 95},
				{at: 100, total: 1, working: 1},
				{at: 110, total: 1},
				{at: 120, total: 1},
			},
			wantSettled: 110,
			wantSeen:    110,
		},
		{
			name:  "an idle poll does not end the restore",
			start: restoredAgentState(agentState{WasWorking: true, SettledAt: 50, SeenAt: 10}, 90),
			polls: []agentPoll{
				{at: 100, total: 1},
				{at: 110, total: 1, working: 1},
				{at: 120, total: 1},
			},
			wantSettled: 120,
			wantSeen:    120,
		},
		{
			name:  "attaching ends the restore",
			start: restoredAgentState(agentState{}, 90),
			polls: []agentPoll{
				{at: 100, attached: true, total: 1, working: 1},
				{at: 110, total: 1, working: 1},
				{at: 120, total: 1},
			},
			wantSettled: 120,
			wantSeen:    100,
			wantUnseen:  true,
		},
		{
			name: "an agent that never worked is not unseen",
			polls: []agentPoll{
				{at: 100, total: 1},
				{at: 110, total: 1},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			state := test.start
			var last AgentActivity
			for _, poll := range test.polls {
				last = AgentActivity{Name: "alpha", Attached: poll.attached, Total: poll.total, Working: poll.working}
				state = nextAgentState(state, last, poll.at)
			}
			if state.SettledAt != test.wantSettled {
				t.Fatalf("settled at = %d, want %d", state.SettledAt, test.wantSettled)
			}
			if state.SeenAt != test.wantSeen {
				t.Fatalf("seen at = %d, want %d", state.SeenAt, test.wantSeen)
			}
			if got := agentUnseen(state, last); got != test.wantUnseen {
				t.Fatalf("agentUnseen() = %v, want %v", got, test.wantUnseen)
			}
		})
	}
}

func TestRestoreStaysSeenUntilAttached(t *testing.T) {
	state := restoredAgentState(agentState{WasWorking: true, SettledAt: 50, SeenAt: 10}, 90)
	step := func(at int64, attached bool, working int) bool {
		activity := AgentActivity{Name: "alpha", Attached: attached, Total: 1, Working: working}
		state = nextAgentState(state, activity, at)
		return agentUnseen(state, activity)
	}

	// The restored agent is idle for a poll while it starts, then works
	// and settles again, all before the operator attaches.
	for _, poll := range []agentPoll{{at: 100}, {at: 110, working: 1}, {at: 120}} {
		if step(poll.at, false, poll.working) {
			t.Fatalf("unseen at %d with state %#v, want seen until attached", poll.at, state)
		}
	}
	if state.RestoredAt != 90 || state.SettledAt != 120 {
		t.Fatalf("state = %#v, want the restore marker kept and settled at 120", state)
	}

	if step(130, true, 0) {
		t.Fatalf("unseen after attach with state %#v", state)
	}
	if state.RestoredAt != 0 || state.SeenAt != 130 {
		t.Fatalf("state after attach = %#v, want the marker cleared and seen at 130", state)
	}

	step(140, false, 1)
	if !step(150, false, 0) {
		t.Fatalf("state = %#v, want work settled detached after the attach unseen", state)
	}
}

func TestSnapshotRewriteKeepsAgentState(t *testing.T) {
	tests := []struct {
		name    string
		rewrite func(t *testing.T, home string)
	}{
		{
			name: "runtime snapshot without agent fields",
			rewrite: func(t *testing.T, home string) {
				rewritten := &SavedSnapshot{
					Version:    Version,
					CapturedAt: 2_000_000_200,
					Sessions: []SessionSnapshot{
						{Name: "beta", LastAccessed: 2_000_000_200},
						{Name: "alpha", LastAccessed: 2_000_000_200},
					},
				}
				if err := writeSavedSnapshot(home, rewritten); err != nil {
					t.Fatalf("rewrite snapshot: %v", err)
				}
			},
		},
		{
			name: "snapshot read before the poll wrote",
			rewrite: func(t *testing.T, home string) {
				if err := writeSavedSnapshot(home, agentTestSnapshot()); err != nil {
					t.Fatalf("rewrite snapshot: %v", err)
				}
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			home := t.TempDir()
			isolateSQLX(t, home)
			if err := writeSavedSnapshot(home, agentTestSnapshot()); err != nil {
				t.Fatalf("write snapshot: %v", err)
			}
			polls := []struct {
				at       int64
				attached bool
				working  int
			}{
				{at: 2_000_000_000, attached: true, working: 1},
				{at: 2_000_000_050, working: 1},
				{at: 2_000_000_100},
			}
			var unseen map[string]bool
			for _, poll := range polls {
				activity := []AgentActivity{
					{Name: "alpha", Attached: poll.attached, Total: 1, Working: poll.working},
					{Name: "missing", Total: 1},
				}
				var err error
				unseen, err = RecordAgentActivity(home, activity, time.Unix(poll.at, 0))
				if err != nil {
					t.Fatalf("RecordAgentActivity() failed: %v", err)
				}
			}
			if !unseen["alpha"] || unseen["missing"] {
				t.Fatalf("unseen = %v, want only alpha", unseen)
			}

			test.rewrite(t, home)

			alpha := agentTestState(t, home, "alpha")
			if alpha.SettledAt != 2_000_000_100 || alpha.SeenAt != 2_000_000_000 {
				t.Fatalf("alpha agent times = %d/%d, want 2000000100/2000000000", alpha.SettledAt, alpha.SeenAt)
			}
			unseen, err := RecordAgentActivity(home, []AgentActivity{{Name: "alpha", Total: 1}}, time.Unix(2_000_000_300, 0))
			if err != nil {
				t.Fatalf("RecordAgentActivity() after rewrite failed: %v", err)
			}
			if !unseen["alpha"] {
				t.Fatal("alpha lost its unseen work across the rewrite")
			}
			if got := agentTestState(t, home, "alpha").SettledAt; got != 2_000_000_100 {
				t.Fatalf("idle poll after rewrite moved settled at to %d", got)
			}
		})
	}
}

func TestRestoreMarksRestoredSessionsSeen(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux is not installed")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	home := loginProfileHome(t, bash, "agent")
	isolateSQLX(t, home)
	api := bareTmuxServer(t, home)
	now := time.Now().Unix()
	shell := []WindowSnapshot{{Name: "shell", Panes: []PaneSnapshot{{Kind: "shell", CWD: home}}}}
	saved := &SavedSnapshot{
		Version:    Version,
		CapturedAt: now,
		Sessions: []SessionSnapshot{
			{Name: "alpha", LastAccessed: now, Windows: shell},
			{Name: "bar", LastAccessed: now, Windows: shell},
		},
	}
	if err := writeSavedSnapshot(home, saved); err != nil {
		t.Fatalf("write snapshot: %v", err)
	}
	// Before shutdown both agents were working and the operator saw neither.
	poll(t, home, now-100, []AgentActivity{
		{Name: "alpha", Total: 1, Working: 1},
		{Name: "bar", Total: 1, Working: 1},
	})

	// bar is still live, so restore brings back only alpha.
	result, err := RestoreSavedSessions(api)
	if err != nil {
		t.Fatalf("RestoreSavedSessions() failed: %v", err)
	}
	if len(result.RestoredSessions) != 1 || result.RestoredSessions[0] != "alpha" {
		t.Fatalf("RestoreSavedSessions() = %#v, want only alpha restored", result)
	}
	alpha := agentTestState(t, home, "alpha")
	if alpha.WasWorking || alpha.SeenAt < now || alpha.SeenAt < alpha.SettledAt || alpha.RestoredAt < now {
		t.Fatalf("restored alpha state = %#v, want seen and restored at restore and not working", alpha)
	}

	// The restored agent comes back up detached: it is idle for a poll
	// while it starts, then works and goes idle. All of it is part of the
	// restore until the operator attaches.
	idle := []AgentActivity{
		{Name: "alpha", Total: 1},
		{Name: "bar", Total: 1},
	}
	working := []AgentActivity{
		{Name: "alpha", Total: 1, Working: 1},
		{Name: "bar", Total: 1, Working: 1},
	}
	poll(t, home, now+5, idle)
	poll(t, home, now+10, working)
	for _, at := range []int64{now + 20, now + 30} {
		if unseen := poll(t, home, at, idle); unseen["alpha"] || !unseen["bar"] {
			t.Fatalf("unseen at %d = %v, want only bar, which restore did not bring back", at, unseen)
		}
	}
	if alpha := agentTestState(t, home, "alpha"); alpha.RestoredAt == 0 || alpha.SeenAt < alpha.SettledAt {
		t.Fatalf("alpha state = %#v, want still restored and seen before an attach", alpha)
	}

	// Attaching ends the restore and stays seen.
	if unseen := poll(t, home, now+40, []AgentActivity{{Name: "alpha", Attached: true, Total: 1}}); unseen["alpha"] {
		t.Fatalf("unseen = %v, want alpha seen after attach", unseen)
	}
	if alpha := agentTestState(t, home, "alpha"); alpha.RestoredAt != 0 || alpha.SeenAt != now+40 {
		t.Fatalf("alpha state after attach = %#v, want the marker cleared and seen at the attach", alpha)
	}

	// Work that starts and settles while detached after that is unseen.
	poll(t, home, now+50, []AgentActivity{{Name: "alpha", Total: 1, Working: 1}})
	if unseen := poll(t, home, now+60, idle); !unseen["alpha"] {
		t.Fatalf("unseen = %v, want alpha after work settled detached", unseen)
	}
}

func poll(t *testing.T, home string, at int64, activity []AgentActivity) map[string]bool {
	t.Helper()
	unseen, err := RecordAgentActivity(home, activity, time.Unix(at, 0))
	if err != nil {
		t.Fatalf("RecordAgentActivity() at %d failed: %v", at, err)
	}
	return unseen
}

func agentTestSnapshot() *SavedSnapshot {
	return &SavedSnapshot{
		Version:    Version,
		CapturedAt: 2_000_000_000,
		Sessions: []SessionSnapshot{
			{Name: "alpha", LastAccessed: 2_000_000_000},
		},
	}
}

func agentTestState(t *testing.T, home, name string) agentState {
	t.Helper()
	dbPath, err := openDB(home)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	states, err := readAgentStates(dbPath)
	if err != nil {
		t.Fatalf("read agent state: %v", err)
	}
	state, ok := states[name]
	if !ok {
		t.Fatalf("saved snapshot has no session %q", name)
	}
	return state
}
