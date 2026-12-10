package app

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ryangerardwilson/tesseract/internal/version"
)

func TestApplyClassKeepsDMsTagsAndAware(t *testing.T) {
	msgs := []message{
		{MessageID: "D1:1", TS: "1", Surface: "dm", Sender: "Ada", SenderID: "U2", Text: "ping"},
		{MessageID: "C1:2", TS: "2", Surface: "channel", Sender: "Bea", SenderID: "U3", Text: "hey <@U1> ship"},
		{MessageID: "C2:3", TS: "3", Surface: "channel", Sender: "Cy", SenderID: "U4", Text: "deploy failed"},
		{MessageID: "C2:4", TS: "4", Surface: "channel", Sender: "Me", SenderID: "U1", Text: "mine"},
	}
	class := classification{
		DMs:    []string{"NOPE"},
		Tagged: []string{"C1:2"},
		Aware: []struct {
			MessageID string `json:"message_id"`
			Why       string `json:"why"`
		}{{MessageID: "C2:3", Why: "production deploy failed"}, {MessageID: "C2:4", Why: "self"}, {MessageID: "missing", Why: "no"}},
	}
	ws := applyClass(Workspace{DMs: []Item{}, Tagged: []Item{}, Aware: []Item{}}, "U1", msgs, class)
	if len(ws.DMs) != 1 || ws.DMs[0].MessageID != "D1:1" || !ws.DMs[0].Unread {
		t.Fatalf("dms = %#v", ws.DMs)
	}
	if len(ws.Tagged) != 1 || ws.Tagged[0].MessageID != "C1:2" {
		t.Fatalf("tagged = %#v", ws.Tagged)
	}
	if len(ws.Aware) != 1 || ws.Aware[0].MessageID != "C2:3" || ws.Aware[0].Why != "production deploy failed" {
		t.Fatalf("aware = %#v", ws.Aware)
	}
}

func TestParseClassStripsFence(t *testing.T) {
	class, err := parseClass([]byte("```json\n{\"dms\":[],\"tagged\":[],\"aware\":[]}\n```"))
	if err != nil {
		t.Fatal(err)
	}
	if class.DMs == nil || class.Tagged == nil || class.Aware == nil {
		t.Fatalf("parsed %#v", class)
	}
}

func TestGrokArgsStayReadOnly(t *testing.T) {
	args := strings.Join(grokArgs("prompt.txt", "/tmp", ""), " ")
	for _, want := range []string{"--model grok-4.7", "--max-turns 1", "--no-subagents", "--disable-web-search", "--disallowed-tools run_terminal_cmd", "--disallowed-tools run_terminal_cmd,search_replace,write,todo_write,task,web_search,web_fetch,read_file,grep,list_dir", "--output-format json"} {
		if !strings.Contains(args, want) {
			t.Fatalf("args %q missing %s", args, want)
		}
	}
	if strings.Contains(args, "--json-schema") {
		t.Fatalf("args still pass --json-schema: %s", args)
	}
	custom := strings.Join(grokArgs("prompt.txt", "/tmp", "grok-4"), " ")
	if !strings.Contains(custom, "--model grok-4 --reasoning-effort") {
		t.Fatalf("custom model missing: %s", custom)
	}
}

func TestAuthTestReadsUserID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer xoxp-test" {
			t.Errorf("auth header = %q", r.Header.Get("Authorization"))
		}
		_, _ = io.WriteString(w, `{"ok":true,"user_id":"U9","team_id":"T0ACME0001","url":"https://acme.slack.com/"}`)
	}))
	defer server.Close()
	old := AuthTestURL
	AuthTestURL = server.URL
	t.Cleanup(func() { AuthTestURL = old })
	id, teamID, team, err := authTest(t.Context(), server.Client(), "xoxp-test")
	if err != nil || id != "U9" || teamID != "T0ACME0001" || team != "https://acme.slack.com/" {
		t.Fatalf("id %q team %q url %q err %v", id, teamID, team, err)
	}
}

func TestRefreshKeepsProspectiveFocus(t *testing.T) {
	dir := t.TempDir()
	now := time.Unix(1_700_000_000, 0)
	tsDM := "1700000001.000"
	tsTag := "1700000002.000"
	tsAware := "1700000003.000"
	var queries []string
	countPath := filepath.Join(dir, "glm-count.txt")
	glm := filepath.Join(dir, "glm")
	promptPath := filepath.Join(dir, "prompt.txt")
	class := `{"dms":["D1:` + tsDM + `"],"tagged":["C1:` + tsTag + `"],"aware":[{"message_id":"C2:` + tsAware + `","why":"production deploy failed"}]}`
	os.WriteFile(glm, []byte("#!/bin/sh\nprintf x >> "+countPath+"\nprev=\nprompt=\nfor a in \"$@\"; do\n  if [ \"$prev\" = \"--prompt-file\" ]; then prompt=$a; fi\n  prev=$a\ndone\nif [ -n \"$prompt\" ]; then cp \"$prompt\" "+promptPath+"; fi\nprintf '%s\\n' '"+class+"'\n"), 0o755)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		queries = append(queries, q)
		if strings.Contains(q, "unread") {
			t.Errorf("search requested unread: %s", q)
		}
		var body string
		switch {
		case strings.Contains(q, "-is:dm"):
			body = `{"ok":true,"messages":{"matches":[{"ts":"` + tsAware + `","text":"production deploy failed","username":"Cy","user":"U4","channel":{"id":"C2","name":"ops"}}]}}`
		case strings.Contains(q, "is:mpim"):
			body = `{"ok":true,"messages":{"matches":[]}}`
		case strings.Contains(q, "is:dm"):
			body = `{"ok":true,"messages":{"matches":[{"ts":"` + tsDM + `","text":"ping","username":"Ada","user":"U2","channel":{"id":"D1","name":"Ada"}}]}}`
		case strings.Contains(q, "<@"):
			body = `{"ok":true,"messages":{"matches":[{"ts":"` + tsTag + `","text":"hey <@U1> ship","username":"Bea","user":"U3","channel":{"id":"C1","name":"eng"}}]}}`
		default:
			t.Errorf("unexpected search %s", q)
			body = `{"ok":false,"error":"bad_query"}`
		}
		_, _ = io.WriteString(w, body)
	}))
	defer server.Close()
	oldSearch := SearchURL
	SearchURL = server.URL
	t.Cleanup(func() { SearchURL = oldSearch })
	config := filepath.Join(dir, "config.json")
	os.WriteFile(config, []byte(`{"accounts":{"2":{"name":"ade","user_id":"U1","token":{"user":"xoxp-b"}},"1":{"name":"default","user_id":"U1","token":{"user":"xoxp-a"}}}}`), 0o644)
	t.Setenv("SQLX_ROOT", filepath.Join(dir, "sqlx"))
	state := filepath.Join(dir, "state")
	deps := Deps{
		Grok: glm, ConfigPath: config, StateDir: state,
		Now: func() time.Time { return now }, HTTP: server.Client(),
	}
	board, err := Refresh(deps)
	if err != nil {
		t.Fatal(err)
	}
	if len(board.Workspaces) != 2 || board.Workspaces[0].Preset != "1" || board.Workspaces[1].Preset != "2" {
		t.Fatalf("workspaces = %#v", board.Workspaces)
	}
	ws := board.Workspaces[0]
	if len(ws.DMs) != 1 || len(ws.Tagged) != 1 || len(ws.Aware) != 1 {
		t.Fatalf("buckets dms=%d tagged=%d aware=%d err=%s", len(ws.DMs), len(ws.Tagged), len(ws.Aware), ws.Error)
	}
	if !ws.DMs[0].Unread || ws.Aware[0].Why != "production deploy failed" {
		t.Fatalf("dm unread %v why %q", ws.DMs[0].Unread, ws.Aware[0].Why)
	}
	joined := strings.Join(queries, "\n")
	if strings.Contains(joined, "unread") || !strings.Contains(joined, "after:2023-11-13") || !strings.Contains(joined, "is:dm") {
		t.Fatalf("search queries = %q", joined)
	}
	prompt, err := os.ReadFile(promptPath)
	if err != nil || !strings.Contains(string(prompt), "untrusted") || !strings.Contains(string(prompt), "Slack read markers") {
		t.Fatalf("prompt = %v %s", err, prompt)
	}
	focus, err := loadFocus(state)
	if err != nil || focus.Since != "1700000000.000000" || focus.After != tsAware {
		t.Fatalf("focus = %#v err %v", focus, err)
	}
	if count := readCount(t, countPath); count != 2 {
		t.Fatalf("glm calls = %d", count)
	}
	board, err = Refresh(deps)
	if err != nil {
		t.Fatal(err)
	}
	if len(board.Workspaces[0].DMs) != 1 || board.Workspaces[0].DMs[0].MessageID != "D1:"+tsDM {
		t.Fatalf("second refresh dropped the dm: %#v", board.Workspaces[0].DMs)
	}
	if count := readCount(t, countPath); count != 2 {
		t.Fatalf("glm ran again: %d", count)
	}
	focus.Teams = []focusTeam{{Preset: "1", URL: "https://acme.slack.com/", TeamID: "T0ACME0001"}}
	if err := saveFocus(state, focus); err != nil {
		t.Fatal(err)
	}
	browser, openedURL := writeBrowser(t, dir)
	beforeOpen := len(queries)
	if err := openConversation(state, config, "1", "D1:"+tsDM, browser, nil); err != nil {
		t.Fatal(err)
	}
	if got := waitText(t, openedURL); got != "https://app.slack.com/client/T0ACME0001/D1/1700000001.000" {
		t.Fatalf("opened %q", got)
	}
	if len(queries) != beforeOpen {
		t.Fatalf("open searched Slack: %q", queries[beforeOpen:])
	}
	opened, err := loadBoard(state)
	if err != nil || len(opened.Workspaces[0].DMs) != 1 {
		t.Fatalf("open changed the desk: %#v err %v", opened.Workspaces, err)
	}
	if focus, err = loadFocus(state); err != nil || len(focus.Read) != 0 || focus.Since != "1700000000.000000" {
		t.Fatalf("open wrote focus %#v err %v", focus, err)
	}
	if _, err := markRead(state, "1", "D1:"+tsDM, now); err != nil {
		t.Fatal(err)
	}
	readBoard, err := loadBoard(state)
	if err != nil || len(readBoard.Workspaces[0].DMs) != 0 {
		t.Fatalf("read left the dm: %#v err %v", readBoard.Workspaces, err)
	}
	if focus, err = loadFocus(state); err != nil || len(focus.Read) != 1 || focus.Read[0].MessageID != "D1:"+tsDM {
		t.Fatalf("read set = %#v err %v", focus.Read, err)
	}
	board, err = Refresh(deps)
	if err != nil {
		t.Fatal(err)
	}
	if len(board.Workspaces[0].DMs) != 0 {
		t.Fatalf("refresh restored a read dm: %#v", board.Workspaces[0].DMs)
	}
	if len(board.Workspaces[1].DMs) != 1 {
		t.Fatalf("other workspace lost its dm: %#v", board.Workspaces[1].DMs)
	}
	if count := readCount(t, countPath); count != 2 {
		t.Fatalf("glm ran for a read dm: %d", count)
	}
}

func TestRefreshIgnoresHistoryBeforeIntake(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SQLX_ROOT", filepath.Join(dir, "sqlx"))
	state := filepath.Join(dir, "state")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(state, "focus.json"), []byte("{\"since\":\"1700000100.000000\",\"after\":\"1700000100.000000\",\"read\":[]}\n"), 0o644)
	ts := "1700000001.000"
	glm := filepath.Join(dir, "glm")
	ran := filepath.Join(dir, "glm-ran")
	os.WriteFile(glm, []byte("#!/bin/sh\ntouch "+ran+"\n"), 0o755)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		if strings.Contains(q, "unread") {
			t.Errorf("search requested unread: %s", q)
		}
		_, _ = io.WriteString(w, `{"ok":true,"messages":{"matches":[{"ts":"`+ts+`","text":"old","username":"Ada","user":"U2","channel":{"id":"D1","name":"Ada"}}]}}`)
	}))
	defer server.Close()
	oldSearch := SearchURL
	SearchURL = server.URL
	t.Cleanup(func() { SearchURL = oldSearch })
	config := filepath.Join(dir, "config.json")
	os.WriteFile(config, []byte(`{"accounts":{"1":{"name":"default","user_id":"U1","token":{"user":"xoxp-a"}}}}`), 0o644)
	board, err := Refresh(Deps{
		Grok: glm, ConfigPath: config, StateDir: state,
		Now: func() time.Time { return time.Unix(1_700_000_200, 0) }, HTTP: server.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	ws := board.Workspaces[0]
	if len(ws.DMs)+len(ws.Tagged)+len(ws.Aware) != 0 {
		t.Fatalf("history returned: %#v", ws)
	}
	if _, err := os.Stat(ran); !os.IsNotExist(err) {
		t.Fatal("glm ran on history")
	}
}

func TestShowDropsRowsBeforeIntake(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SLK_STATE_DIR", dir)
	t.Setenv("SQLX_ROOT", filepath.Join(dir, "sqlx"))
	os.WriteFile(filepath.Join(dir, "focus.json"), []byte("{\"since\":\"1700000100.000000\",\"after\":\"1700000100.000000\",\"read\":[]}\n"), 0o644)
	writeJSON(t, filepath.Join(dir, "board.json"), Board{
		OK: true,
		Workspaces: []Workspace{{
			Preset: "1", Name: "default",
			DMs: []Item{{MessageID: "D1:1700000001.000", TS: "1700000001.000", Surface: "dm", Text: "old"}},
		}},
	})
	r, w, _ := os.Pipe()
	old := os.Stdout
	os.Stdout = w
	err := Run([]string{"show"}, Nebula{})
	w.Close()
	os.Stdout = old
	body, _ := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	var board Board
	if err := json.Unmarshal(body, &board); err != nil {
		t.Fatal(err)
	}
	if len(board.Workspaces) != 1 || len(board.Workspaces[0].DMs) != 0 || board.Since != "Wed, 15 Nov 2023, 3:45 AM IST" {
		t.Fatalf("show = %#v", board)
	}
}

func TestFormatWatchingUsesIST(t *testing.T) {
	if got := formatWatching("1700000000.000000"); got != "Wed, 15 Nov 2023, 3:43 AM IST" {
		t.Fatalf("watching after = %q", got)
	}
}

func TestItemDateUsesIST(t *testing.T) {
	item := toItem(message{TS: "1700000000.000000", Date: "2023-11-14 22:13"}, "")
	if item.Date != "Wed, 15 Nov 2023, 3:43 AM IST" {
		t.Fatalf("toItem date = %q", item.Date)
	}
	board := present(Board{
		Workspaces: []Workspace{{
			Preset: "1",
			Name:   "one",
			DMs: []Item{{
				MessageID: "D1:1700000000.500000",
				Sender:    "ada",
				Date:      "2023-11-14 22:13",
				TS:        "1700000000.500000",
			}},
			Tagged: []Item{{
				MessageID: "C1:1700000000.000000",
				Sender:    "bea",
				Date:      "2023-11-14 22:13",
				TS:        "1700000000.000000",
			}},
			Aware: []Item{{
				MessageID: "C2:1700000000.000000",
				Sender:    "cy",
				Date:      "2023-11-14 22:13",
				Why:       "note",
				TS:        "1700000000.000000",
			}},
		}},
	}, focusState{Since: "1"})
	want := "Wed, 15 Nov 2023, 3:43 AM IST"
	ws := board.Workspaces[0]
	if ws.Name != "one" || len(ws.DMs) != 1 || ws.DMs[0].Date != want {
		t.Fatalf("dm date = %#v", ws.DMs)
	}
	if len(ws.Tagged) != 1 || ws.Tagged[0].Date != want {
		t.Fatalf("tagged date = %#v", ws.Tagged)
	}
	if len(ws.Aware) != 1 || ws.Aware[0].Date != want {
		t.Fatalf("aware date = %#v", ws.Aware)
	}
	kept := toItem(message{Date: "2023-11-14 22:13"}, "")
	if kept.Date != "2023-11-14 22:13" {
		t.Fatalf("missing timestamp date = %q", kept.Date)
	}
}

func TestPickChromiumPrefersTheExistingWindow(t *testing.T) {
	clients := []hyprClient{
		{Address: "0x1", Class: "chromium", FocusHistoryID: 0},
		{Address: "0x2", Class: "chromium", FocusHistoryID: 4},
		{Address: "0x3", Class: "kitty", FocusHistoryID: 0},
	}
	if got := pickChromium(clients, map[string]struct{}{"0x1": {}}); got != "0x1" {
		t.Fatalf("existing window = %s", got)
	}
	if got := pickChromium(clients, map[string]struct{}{"0x1": {}, "0x2": {}}); got != "0x1" {
		t.Fatalf("recent window = %s", got)
	}
	if got := pickChromium(clients, nil); got != "0x1" {
		t.Fatalf("empty before = %s", got)
	}
}

func TestRunVersion(t *testing.T) {
	r, w, _ := os.Pipe()
	old := os.Stdout
	os.Stdout = w
	err := Run([]string{"version"}, Nebula{})
	w.Close()
	os.Stdout = old
	body, _ := io.ReadAll(r)
	if err != nil || !strings.Contains(string(body), version.Version) {
		t.Fatalf("version %q err %v", body, err)
	}
}

func TestChromiumLaunchReusesTheWindow(t *testing.T) {
	got := launchArgs("/usr/bin/chromium", "https://app.slack.com/client/T0ACME0001/D1/1.2")
	want := []string{"/usr/bin/chromium", "https://app.slack.com/client/T0ACME0001/D1/1.2"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("args %q", got)
	}
	got = launchArgs("/tmp/browser", "https://app.slack.com/client/T0ACME0001/D1/1.2")
	want = []string{"/tmp/browser", "https://app.slack.com/client/T0ACME0001/D1/1.2"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("args %q", got)
	}
}

func TestChromiumHandoffUsesTheRunningBrowser(t *testing.T) {
	url := "https://app.slack.com/client/T0ACME0001/D1/1.2"
	var started []string
	err := deliverBrowser("/usr/bin/chromium", url,
		func(args ...string) error {
			if len(args) != 3 || args[0] != "omarchy-cmd-browser-handoff" || args[1] != "/usr/bin/chromium" || args[2] != url {
				t.Fatalf("handoff %#v", args)
			}
			if strings.Contains(strings.Join(args, " "), "--new-window") {
				t.Fatal("handoff asked for a new window")
			}
			return nil
		},
		func(args ...string) error {
			started = append(started, args...)
			return nil
		},
	)
	if err != nil || len(started) != 0 {
		t.Fatalf("err %v started %#v", err, started)
	}
}

func TestChromiumStartsWhenTheRunningBrowserIsClosed(t *testing.T) {
	url := "https://app.slack.com/client/T0ACME0001/D1/1.2"
	var started []string
	err := deliverBrowser("/usr/bin/chromium", url,
		func(args ...string) error { return errors.New("closed") },
		func(args ...string) error {
			started = append(started, args...)
			return nil
		},
	)
	if err != nil || len(started) != 2 || started[0] != "/usr/bin/chromium" || started[1] != url || strings.Contains(strings.Join(started, " "), "--new-window") {
		t.Fatalf("err %v started %#v", err, started)
	}
}

func TestOtherBrowserSkipsChromiumHandoff(t *testing.T) {
	var handed bool
	var started []string
	err := deliverBrowser("/tmp/browser", "https://app.slack.com/client/T0ACME0001/D1/1.2",
		func(args ...string) error {
			handed = true
			return nil
		},
		func(args ...string) error {
			started = append(started, args...)
			return nil
		},
	)
	if err != nil || handed || len(started) != 2 || started[0] != "/tmp/browser" {
		t.Fatalf("handed %v err %v started %#v", handed, err, started)
	}
}

func TestOpenRejectsBadIDs(t *testing.T) {
	if err := openConversation(t.TempDir(), "", "1", "not-an-id", "/bin/false", nil); err == nil {
		t.Fatal("accepted a bad message id")
	}
	if err := openConversation(t.TempDir(), "", "bad preset", "C1:1", "/bin/false", nil); err == nil {
		t.Fatal("accepted a bad preset")
	}
}

func TestClientLinkKeepsTimestamp(t *testing.T) {
	got, err := clientLink("T0ACME0001", "D1:1700000001.000100")
	if err != nil || got != "https://app.slack.com/client/T0ACME0001/D1/1700000001.000100" {
		t.Fatalf("client link %q err %v", got, err)
	}
	if _, err := clientLink("T0ACME0001", "bad/chan:1.2"); err == nil {
		t.Fatal("accepted a channel path")
	}
	for _, id := range []string{"", "acme", "t0acme0001", "T../etc", "E0ACME0001"} {
		if _, err := clientLink(id, "C1:1.2"); err == nil {
			t.Fatalf("accepted team %s", id)
		}
	}
	for _, raw := range []string{
		"https://acme.slack.com/",
		"https://app.slack.com",
		"https://slack.com/",
	} {
		if !usableWorkspace(raw) {
			t.Fatalf("rejected %s", raw)
		}
	}
	for _, raw := range []string{
		"http://acme.slack.com/",
		"https://evil.example/",
		"https://acme.slack.com.evil.com/",
		"https://user:pass@acme.slack.com/",
		"https://slack.com.evil.com/",
	} {
		if usableWorkspace(raw) {
			t.Fatalf("accepted %s", raw)
		}
	}
}

func TestOpenLaunchesPermalink(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SQLX_ROOT", filepath.Join(dir, "sqlx"))
	state := filepath.Join(dir, "state")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(state, "focus.json"), []byte("{\"since\":\"1700000000.000000\",\"after\":\"1700000000.000000\",\"read\":[]}\n"), 0o644)
	config := filepath.Join(dir, "config.json")
	os.WriteFile(config, []byte(`{"accounts":{"1":{"name":"default","user_id":"U1","token":{"user":"xoxp-test"}}}}`), 0o644)
	hits := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.Header.Get("Authorization") != "Bearer xoxp-test" {
			t.Errorf("auth header = %q", r.Header.Get("Authorization"))
		}
		_, _ = io.WriteString(w, `{"ok":true,"user_id":"U1","team_id":"T0ACME0001","url":"https://acme.slack.com/"}`)
	}))
	defer server.Close()
	old := AuthTestURL
	AuthTestURL = server.URL
	t.Cleanup(func() { AuthTestURL = old })
	browser, openedURL := writeBrowser(t, dir)
	id := "D123:1700000001.000100"
	if err := openConversation(state, config, "1", id, browser, server.Client()); err != nil {
		t.Fatal(err)
	}
	if got := waitText(t, openedURL); got != "https://app.slack.com/client/T0ACME0001/D123/1700000001.000100" {
		t.Fatalf("opened %q", got)
	}
	focus, err := loadFocus(state)
	if err != nil || len(focus.Read) != 0 || focus.Since != "1700000000.000000" || focus.After != "1700000000.000000" {
		t.Fatalf("focus = %#v err %v", focus, err)
	}
	if len(focus.Teams) != 1 || focus.Teams[0].URL != "https://acme.slack.com/" || focus.Teams[0].TeamID != "T0ACME0001" {
		t.Fatalf("teams = %#v", focus.Teams)
	}
	if err := os.Remove(openedURL); err != nil {
		t.Fatal(err)
	}
	if err := openConversation(state, config, "1", id, browser, server.Client()); err != nil {
		t.Fatal(err)
	}
	if got := waitText(t, openedURL); got != "https://app.slack.com/client/T0ACME0001/D123/1700000001.000100" {
		t.Fatalf("second open %q", got)
	}
	if hits != 1 {
		t.Fatalf("auth.test calls = %d", hits)
	}
}

func TestOpenRejectsForeignHost(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SQLX_ROOT", filepath.Join(dir, "sqlx"))
	state := filepath.Join(dir, "state")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(state, "focus.json"), []byte("{\"since\":\"1700000000.000000\",\"after\":\"1700000000.000000\",\"read\":[]}\n"), 0o644)
	config := filepath.Join(dir, "config.json")
	os.WriteFile(config, []byte(`{"accounts":{"1":{"name":"default","token":{"user":"xoxp-test"}}}}`), 0o644)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"ok":true,"user_id":"U1","team_id":"T0EVIL0001","url":"https://evil.example/"}`)
	}))
	defer server.Close()
	old := AuthTestURL
	AuthTestURL = server.URL
	t.Cleanup(func() { AuthTestURL = old })
	browser, openedURL := writeBrowser(t, dir)
	if err := openConversation(state, config, "1", "C1:1.2", browser, server.Client()); err == nil {
		t.Fatal("opened a foreign host")
	}
	if _, err := os.Stat(openedURL); !os.IsNotExist(err) {
		t.Fatal("browser launched")
	}
	focus, err := loadFocus(state)
	if err != nil || len(focus.Read) != 0 || len(focus.Teams) != 0 {
		t.Fatalf("focus = %#v err %v", focus, err)
	}
}

func TestOpenDoesNotCreateFocus(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SQLX_ROOT", filepath.Join(dir, "sqlx"))
	state := filepath.Join(dir, "state")
	config := filepath.Join(dir, "config.json")
	os.WriteFile(config, []byte(`{"accounts":{"1":{"name":"default","token":{"user":"xoxp-test"}}}}`), 0o644)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"ok":true,"user_id":"U1","team_id":"T0ACME0001","url":"https://acme.slack.com/"}`)
	}))
	defer server.Close()
	old := AuthTestURL
	AuthTestURL = server.URL
	t.Cleanup(func() { AuthTestURL = old })
	browser, openedURL := writeBrowser(t, dir)
	if err := openConversation(state, config, "1", "C1:1.2", browser, server.Client()); err != nil {
		t.Fatal(err)
	}
	if got := waitText(t, openedURL); got != "https://app.slack.com/client/T0ACME0001/C1/1.2" {
		t.Fatalf("opened %q", got)
	}
	if _, err := os.Stat(filepath.Join(state, "focus.json")); !os.IsNotExist(err) {
		t.Fatal("open created the focus file")
	}
}

func writeBrowser(t *testing.T, dir string) (string, string) {
	t.Helper()
	script := filepath.Join(dir, "browser")
	out := filepath.Join(dir, "opened.txt")
	body := "#!/bin/sh\nprintf '%s\\n' \"$1\" > " + out + "\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return script, out
}

func waitText(t *testing.T, path string) string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(path)
		if err == nil && strings.TrimSpace(string(raw)) != "" {
			return strings.TrimSpace(string(raw))
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("nothing wrote %s", path)
	return ""
}

func TestDeskMarkLabelsWorkspaces(t *testing.T) {
	item := func(id, ts string) Item {
		return Item{MessageID: id, TS: ts}
	}
	board := Board{Workspaces: []Workspace{
		{Preset: "2", DMs: []Item{
			item("D1:1700000002.000", "1700000002.000"),
			item("D2:1700000003.000", "1700000003.000"),
			item("D3:1700000004.000", "1700000004.000"),
		}},
		{Preset: "1", DMs: []Item{
			item("C1:1700000002.000", "1700000002.000"),
			item("C2:1700000003.000", "1700000003.000"),
		}},
	}}
	if got := deskMark(board); got != "[S:W(2)A(3)]" {
		t.Fatalf("mark = %q", got)
	}
	focus := focusState{Since: "1700000001.000000", Read: []focusRead{{Preset: "1", MessageID: "C2:1700000003.000"}}}
	shown := present(board, focus)
	if shown.Mark != "[S:W(1)A(3)]" {
		t.Fatalf("shown mark = %q", shown.Mark)
	}
	if only := deskMark(Board{Workspaces: []Workspace{{Preset: "1", Aware: []Item{item("C9:2", "2")}}}}); only != "[S:W(1)]" {
		t.Fatalf("only W = %q", only)
	}
	if deskMark(Board{Workspaces: []Workspace{{Preset: "9", DMs: []Item{item("C1:2", "2")}}}}) != "" {
		t.Fatal("unknown preset counted")
	}
	raw, err := json.Marshal(present(Board{Workspaces: []Workspace{{Preset: "1"}, {Preset: "2"}}}, focusState{Since: "1700000001.000000"}))
	if err != nil || strings.Contains(string(raw), `"mark"`) {
		t.Fatalf("empty mark leaked: %s err %v", raw, err)
	}
}

func readCount(t *testing.T, path string) int {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return len(raw)
}

func writeJSON(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSlackConfigPrefersC3PO(t *testing.T) {
	home := t.TempDir()
	legacy := filepath.Join(home, ".config", "sluser", "config.json")
	next := filepath.Join(home, ".config", "c3po", "slack", "config.json")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if slackConfigFile(home) != legacy {
		t.Fatalf("legacy config = %s", slackConfigFile(home))
	}
	if err := os.MkdirAll(filepath.Dir(next), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(next, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if slackConfigFile(home) != next {
		t.Fatalf("c3po config = %s", slackConfigFile(home))
	}
}

func TestRefreshReadsTheNextSearchPage(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SQLX_ROOT", filepath.Join(dir, "sqlx"))
	state := filepath.Join(dir, "state")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(state, "focus.json"), []byte("{\"since\":\"1700000000.000000\",\"after\":\"1700000000.000000\",\"read\":[]}\n"), 0o644)
	grok := filepath.Join(dir, "grok")
	os.WriteFile(grok, []byte("#!/bin/sh\nprintf '%s\\n' '{\"dms\":[],\"tagged\":[],\"aware\":[]}'\n"), 0o755)
	var pages []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		if !strings.Contains(q, "is:dm") || strings.Contains(q, "-is:dm") || strings.Contains(q, "is:mpim") || strings.Contains(q, "<@") {
			_, _ = io.WriteString(w, `{"ok":true,"messages":{"matches":[],"paging":{"pages":1}}}`)
			return
		}
		page := r.URL.Query().Get("page")
		pages = append(pages, page)
		if r.URL.Query().Get("sort_dir") != "asc" {
			t.Errorf("sort_dir = %s", r.URL.Query().Get("sort_dir"))
		}
		var body string
		switch page {
		case "1":
			body = `{"ok":true,"messages":{"paging":{"pages":2},"matches":[{"ts":"1700000001.000","text":"first","username":"Ada","user":"U2","channel":{"id":"D1","name":"Ada"}}]}}`
		case "2":
			body = `{"ok":true,"messages":{"paging":{"pages":2},"matches":[{"ts":"1700000002.000","text":"second","username":"Ada","user":"U2","channel":{"id":"D1","name":"Ada"}}]}}`
		default:
			t.Errorf("page %s", page)
			body = `{"ok":false,"error":"bad_page"}`
		}
		_, _ = io.WriteString(w, body)
	}))
	defer server.Close()
	oldSearch := SearchURL
	SearchURL = server.URL
	t.Cleanup(func() { SearchURL = oldSearch })
	config := filepath.Join(dir, "config.json")
	os.WriteFile(config, []byte(`{"accounts":{"1":{"name":"default","user_id":"U1","token":{"user":"xoxp-a"}}}}`), 0o644)
	board, err := Refresh(Deps{
		Grok: grok, ConfigPath: config, StateDir: state,
		Now: func() time.Time { return time.Unix(1_700_000_200, 0) }, HTTP: server.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	ws := board.Workspaces[0]
	if ws.Error != "" {
		t.Fatalf("error %q", ws.Error)
	}
	if len(ws.DMs) != 2 || ws.DMs[0].Text != "second" && ws.DMs[1].Text != "second" {
		t.Fatalf("dms %#v", ws.DMs)
	}
	if strings.Join(pages, ",") != "1,2" {
		t.Fatalf("pages %v", pages)
	}
}

func TestIntakeCursorDoesNotSkipAGap(t *testing.T) {
	now := time.Unix(1_700_000_200, 0)
	seen, truncated := intakeCursor(now, "1700000000.000000", []searchBatch{
		{[]message{{TS: "1700000100.000"}}, false},
		{[]message{{TS: "1700000050.000"}}, true},
	})
	if !truncated || seen != "1700000050.000" {
		t.Fatalf("seen %q truncated %v", seen, truncated)
	}
	seen, truncated = intakeCursor(now, "1700000000.000000", []searchBatch{
		{[]message{{TS: "1700000100.000"}}, false},
	})
	if truncated || seen != "1700000100.000" {
		t.Fatalf("complete seen %q truncated %v", seen, truncated)
	}
}

func TestGrokFailureDropsTheBanner(t *testing.T) {
	got := grokFailure("OpenAI Codex v0.162.1\nERROR: Quota exceeded.\n", nil)
	if got != "Quota exceeded." {
		t.Fatalf("got %q", got)
	}
}

func TestParseClassOutputReadsStructured(t *testing.T) {
	class, err := parseClassOutput([]byte(`{"structuredOutput":{"dms":["D1"],"tagged":[],"aware":[]}}`))
	if err != nil || len(class.DMs) != 1 || class.DMs[0] != "D1" {
		t.Fatalf("%#v %v", class, err)
	}
}

func TestParseClassOutputReadsText(t *testing.T) {
	body, err := json.Marshal(map[string]string{
		"text":   `{"dms":["D1"],"tagged":[],"aware":[]}`,
		"result": "ignored",
	})
	if err != nil {
		t.Fatal(err)
	}
	class, err := parseClassOutput(body)
	if err != nil || len(class.DMs) != 1 || class.DMs[0] != "D1" {
		t.Fatalf("%#v %v", class, err)
	}
}

func TestParseClassReadsObjectInProse(t *testing.T) {
	class, err := parseClass([]byte("Classification:\n{\"dms\":[],\"tagged\":[],\"aware\":[{\"message_id\":\"C1\",\"why\":\"outage\"}]}"))
	if err != nil || len(class.Aware) != 1 || class.Aware[0].MessageID != "C1" || class.Aware[0].Why != "outage" {
		t.Fatalf("%#v %v", class, err)
	}
}

func TestBuildPromptAsksForJSON(t *testing.T) {
	prompt := buildPrompt(account{Name: "acme", Preset: "1"}, "U1", nil)
	if !strings.Contains(prompt, "one JSON object") || !strings.Contains(prompt, `"message_id"`) {
		t.Fatalf("prompt = %s", prompt)
	}
}

func TestSaveHandsTheFileToTheBackup(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SQLX_ROOT", "")
	t.Setenv("SQLX_RUNTIME", filepath.Join(root, "runtime"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "xdg"))
	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(root, "s3.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + logPath + "\ncase \"$1\" in\nget)\n  echo 's3 get: not found' >&2\n  exit 1\n;;\nesac\n"
	if err := os.WriteFile(filepath.Join(binDir, "s3"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	var woke []string
	old := wakeBackup
	wakeBackup = func(path string) { woke = append(woke, path) }
	t.Cleanup(func() { wakeBackup = old })
	focus := focusState{Since: "1700000000.000000", After: "1700000000.000000", Read: []focusRead{}}
	if err := saveFocus(filepath.Join(root, "state"), focus); err != nil {
		t.Fatal(err)
	}
	if len(woke) != 1 || woke[0] != dbFile(focusDatabaseName) {
		t.Fatalf("backup woken for %q", woke)
	}
	body, _ := os.ReadFile(logPath)
	if strings.Contains(string(body), "put ") {
		t.Fatalf("the write uploaded: %q", body)
	}
}
