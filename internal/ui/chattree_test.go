package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/orgs"
)

// treeCard is a card with msgs as its conversation, its session open.
func treeCard(h *harness, msgs ...kanban.ChatMsg) string {
	c := h.u.b.Add(0, kanban.Card{Title: "Limit the API", Org: "Acme", Dir: "api"})
	h.u.chats[c.ID] = msgs
	h.u.openSession(c.ID)
	return c.ID
}

// kindsOf is rows as "you say tools(2) .tool": a dot per level, + when open.
func kindsOf(rows []treeRow) string {
	names := []string{"you", "say", "brief", "sofar", "tools", "tool"}
	var out []string
	for _, r := range rows {
		s := strings.Repeat(".", r.depth) + names[r.kind]
		if r.open {
			s += "+"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func tool(line string) kanban.ChatMsg { return kanban.ChatMsg{Who: "tool", Text: line} }

// TestTreeRows: a run of tools is one row, open while it is the last thing
// there or when one failed, folded once something follows; one tool alone is
// its own row, and a request's line goes once its tool runs.
func TestTreeRows(t *testing.T) {
	h := newHarness(t)
	say, you := kanban.ChatMsg{Who: "claude", Text: "ok"}, kanban.ChatMsg{Who: "you", Text: "go"}
	bad := tool("Bash  go test ./...")
	bad.Failed = true
	for want, msgs := range map[string][]kanban.ChatMsg{
		"you tools+ .tool .tool":     {you, tool("Read  a.go"), tool("Read  b.go")},
		"you tools say":              {you, tool("Read  a.go"), tool("Read  b.go"), say},
		"tools+ .tool .tool say":     {tool("Read  a.go"), bad, say},
		"tool say tool":              {tool("Read  a.go"), say, tool("Read  b.go")},
		"you tool say tool":          {you, tool("asks to run Bash  ls"), {Who: "you", Name: answerName, Text: "Allowed: Bash  ls"}, tool("Bash  ls")},
		"say tool":                   {say, tool("asks to run Bash  ls"), tool("Bash  ls")},
		"say tool say":               {say, tool("asks to run Bash  ls"), say},
		"tool brief tool":            {tool("Read  a.go"), {Who: "tool", Text: "Agent  look", Brief: "Look."}, tool("Read  b.go")},
		"you say say you say brief ": {you, {Who: "peer", Text: "x"}, {Who: "agent", Text: "y"}, you, {Who: "error", Text: "z"}, {Who: "tool", Text: "SendMessage", Brief: "More."}},
	} {
		id := treeCard(h, msgs...)
		if got := kindsOf(h.u.treeRows(id)); got != strings.TrimSpace(want) {
			t.Errorf("%q, want %q", got, want)
		}
	}
	id := treeCard(h, say, say, you, say)
	if r := h.u.treeRows(id); r[0].follow || !r[1].follow || r[3].follow {
		t.Error("Claude's name shows once per run of its messages")
	}
}

// TestTreeSubagent: a subagent's own work folds under its brief, its final
// answer is a row of the conversation and kept on disk, once; resumed, its
// next answer is told too, and the message that resumed it names it.
func TestTreeSubagent(t *testing.T) {
	h := newHarness(t)
	id := treeCard(h)
	on := func(lines ...string) {
		for _, l := range lines {
			for _, e := range claude.Parse([]byte(l)) {
				h.u.onEvent(id, 0, e)
			}
		}
	}
	on(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Agent","input":{"description":"Find limits","subagent_type":"Explore","prompt":"Find how the others limit."}}]}}`,
		`{"type":"system","subtype":"task_started","task_id":"a1","tool_use_id":"t1","description":"Find limits","subagent_type":"Explore","task_type":"local_agent","prompt":"Find how the others limit."}`,
		`{"type":"assistant","parent_tool_use_id":"t1","message":{"content":[{"type":"tool_use","id":"s1","name":"Grep","input":{"pattern":"limiter"}}]}}`,
		`{"type":"user","parent_tool_use_id":"t1","message":{"content":[{"type":"tool_result","tool_use_id":"s1","is_error":true}]}}`)
	rows := h.u.treeRows(id)
	if m := rows[0].m; kindsOf(rows) != "brief sofar" || m.Name != "Explore" || m.Brief != "Find how the others limit." || m.Tool != "t1" {
		t.Fatalf("%s %+v", kindsOf(rows), m)
	}
	if m := h.u.tasks[id][0].msgs[0]; !m.Done || !m.Failed {
		t.Fatalf("the subagent's tool %+v", m)
	}
	h.frame()
	for _, s := range []string{"Claude to Explore", "Explore, so far"} {
		if !h.has(s) {
			t.Errorf("%q isn't shown", s)
		}
	}
	if s := h.u.sels["brief"+id+"-0"]; s == nil || s.Text() != "Find how the others limit." {
		t.Error("the brief isn't shown")
	}
	h.u.tasks[id][0].act = time.Now().Add(-10 * time.Minute)
	h.frame()
	if !h.has("No activity") {
		t.Error("a held subagent doesn't say so")
	}
	h.clickButton("sofara1")
	if got := kindsOf(h.u.treeRows(id)); got != "brief sofar+ .tool" || !h.has("Grep") {
		t.Fatalf("opened: %s", got)
	}
	on(`{"type":"assistant","parent_tool_use_id":"t1","message":{"content":[{"type":"text","text":"Billing has a limiter."}]}}`)
	if got := kindsOf(h.u.treeRows(id)); got != "brief sofar+ .tool .say" {
		t.Fatalf("its message so far: %s", got)
	}
	done := `{"type":"system","subtype":"task_notification","task_id":"a1","status":"completed","summary":"Agent \"Find limits\" completed"}`
	on(done, done)
	if got := kindsOf(h.u.treeRows(id)); got != "brief sofar+ .tool say" { // not shown twice
		t.Fatalf("ended: %s", got)
	}
	h.frame()
	if !h.has("Explore, final answer") || !h.has("Explore's work") {
		t.Error("the final answer isn't named")
	}
	disk := kanban.LoadChat(h.u.chatFile(id))
	if m := disk[len(disk)-1]; len(disk) != 2 || m.Who != "agent" || m.Name != "Explore" || m.Text != "Billing has a limiter." {
		t.Fatalf("on disk %+v", disk)
	}
	on(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t2","name":"SendMessage","input":{"to":"a1","message":"And search?"}}]}}`)
	if m := h.u.chat(id)[2]; m.Name != "Explore" || m.Brief != "And search?" {
		t.Fatalf("resuming %+v", m)
	}
	on(`{"type":"assistant","parent_tool_use_id":"t2","message":{"content":[{"type":"tool_use","id":"s2","name":"Read","input":{"file_path":"x.go"}}]}}`,
		`{"type":"system","subtype":"task_notification","task_id":"a1","status":"completed","summary":"Search has one too."}`)
	if m := h.u.chat(id)[3]; m.Who != "agent" || m.Text != "Search has one too." {
		t.Fatalf("its next answer %+v", m)
	}
}

// TestTaskAnswer: a subagent's last words are its answer, else a summary
// that says more than that it ended.
func TestTaskAnswer(t *testing.T) {
	said := []kanban.ChatMsg{{Who: "claude", Text: "Found it."}}
	for i, c := range []struct {
		t    task
		want string
	}{
		{task{msgs: said, Task: claude.Task{Summary: "s"}}, "Found it."},
		{task{msgs: []kanban.ChatMsg{tool("Read  a")}, Task: claude.Task{Summary: "Two places."}}, "Two places."},
		{task{Task: claude.Task{Summary: `Agent "x" completed`}}, ""},
	} {
		if got := c.t.answer(); got != c.want {
			t.Errorf("%d: %q", i, got)
		}
	}
	if (&task{}).who() != "subagent" {
		t.Error("a subagent of no kind")
	}
}

// TestToolOutcome: a tool's end is kept with it, in memory and on disk, and
// one that can't be written says so.
func TestToolOutcome(t *testing.T) {
	h := newHarness(t)
	id := treeCard(h)
	h.u.onEvent(id, 0, claude.Event{Kind: claude.KindTool, Tool: "Read", Text: "Read  a.go", ToolID: "r1"})
	h.u.onEvent(id, 0, claude.Event{Kind: claude.KindToolDone, ToolID: "r1", Error: true})
	h.u.onEvent(id, 0, claude.Event{Kind: claude.KindToolDone, ToolID: "gone"})
	for _, m := range [][]kanban.ChatMsg{h.u.chat(id), kanban.LoadChat(h.u.chatFile(id))} {
		if len(m) != 1 || !m[0].Done || !m[0].Failed {
			t.Fatalf("%+v", m)
		}
	}
	h.u.onEvent(id, 0, claude.Event{Kind: claude.KindTool, Tool: "Read", Text: "Read  b.go", ToolID: "r2"})
	dir := filepath.Dir(h.u.chatFile(id))
	os.RemoveAll(dir)
	os.WriteFile(dir, nil, 0o600) // a file where the folder goes
	h.u.toolEnded(id, "r2", false)
	if h.u.toast == "" || !strings.Contains(h.u.toast, "Chat not saved") {
		t.Fatalf("toast %q", h.u.toast)
	}
}

// TestToolsSummary: a run counts its tools by kind, its failures and its time.
func TestToolsSummary(t *testing.T) {
	at := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	ms := []*kanban.ChatMsg{
		{Text: "Bash  go vet", At: at.Add(3 * time.Second), Done: true, Failed: true, Secs: 9},
		{Text: "Read  a.go", At: at, Done: true, Secs: 1},
		{Text: "Read  b.go", At: at.Add(time.Second)},
		{Text: "Grep  x", At: at.Add(time.Second)},
		{Text: "allowed Bash", At: at.Add(time.Second)},
	}
	if what, failed, took := toolsSummary(ms); what != "2 read, 1 search, 1 command, 1 other" || failed != 1 || took != "12s" {
		t.Fatalf("%q %d %q", what, failed, took)
	}
	if _, _, took := toolsSummary(ms[2:]); took != "" { // an older log: no ends
		t.Fatalf("took %q", took)
	}
}

// TestToolText: a path loses the card's folder, else the home; an MCP tool
// reads as its server and name; a line of desk's own has no name.
func TestToolText(t *testing.T) {
	h := newHarness(t)
	id := treeCard(h)
	dir := h.u.cardDir(h.u.b.Card(id))
	h.u.home = "/home/me"
	for in, want := range map[string][2]string{
		"Read  " + dir + "/main.go":        {"Read", "main.go"},
		"Bash  cat /home/me/notes.md":      {"Bash", "cat ~/notes.md"},
		"mcp__desk__card_read  ABC-1":      {"desk card_read", "ABC-1"},
		"compacted the conversation: 400k": {"", "compacted the conversation: 400k"},
	} {
		if n, a := h.u.toolText(id, in); n != want[0] || a != want[1] {
			t.Errorf("%q: %q %q", in, n, a)
		}
	}
}

// TestToolOut: the end of a tool's row.
func TestToolOut(t *testing.T) {
	h := newHarness(t)
	id := treeCard(h)
	edit := []kanban.Edit{{Old: "a\nb\n", New: "a\nc\nd\n"}}
	for i, c := range []struct {
		m    kanban.ChatMsg
		want string
	}{
		{kanban.ChatMsg{Text: "Edit  a", Edits: edit}, "+2 −1"},
		{kanban.ChatMsg{Text: "Edit  a", Edits: edit, Done: true, Failed: true}, "+2 −1 · failed"},
		{kanban.ChatMsg{Text: "Write  a", Path: "a", Lines: 3, Bytes: 20}, "3 lines · 20 B"},
		{kanban.ChatMsg{Text: "Bash  a", Tool: "t", Done: true, Secs: 72}, "1m 12s"},
		{kanban.ChatMsg{Text: "Bash  a", Tool: "t", Done: true}, ""},
		{kanban.ChatMsg{Text: "Bash  a", Tool: "t"}, ""}, // no session: cut off, not running
	} {
		if got, _ := h.u.toolOut(id, fmt.Sprint("m", i), &c.m); got != c.want {
			t.Errorf("%d: %q, want %q", i, got, c.want)
		}
	}
	now := time.Now()
	h.u.procs[id], h.u.turnAt[id] = &fakeClaude{}, now
	m := kanban.ChatMsg{Text: "Bash  a", Tool: "t", At: now.Add(-time.Hour)}
	if got, _ := h.u.toolOut(id, "r", &m); got != "" {
		t.Errorf("cut off in an earlier turn: %q", got)
	}
	m.At = now
	if got, _ := h.u.toolOut(id, "r", &m); got != "running" {
		t.Errorf("running: %q", got)
	}
	h.u.asks[id] = newAsk(&claude.Request{ID: "p", Tool: "Bash", Line: m.Text})
	if got, _ := h.u.toolOut(id, "r", &m); got != "waiting for you" {
		t.Errorf("asked: %q", got)
	}
}

// TestTreeFold: a run opens and folds on a click, an edit's change with it;
// Fold all closes everything and then opens the runs.
func TestTreeFold(t *testing.T) {
	h := newHarness(t)
	edit := tool("Edit  main.go")
	edit.Path, edit.Edits = "main.go", []kanban.Edit{{Old: "one\n", New: "two\n"}}
	bash := kanban.ChatMsg{Who: "tool", Text: "Bash  go test ./...", Cmd: "go test ./...", Detail: "Run the tests", Tool: "b", Done: true, Failed: true}
	id := treeCard(h, kanban.ChatMsg{Who: "you", Text: "go"}, tool("Read  a.go"), edit, kanban.ChatMsg{Who: "claude", Text: "Done."}, bash)
	run, diff := "run"+id+"-1", "diff"+id+"-2"
	open := func() bool { return h.u.treeRows(id)[1].open }
	h.frame()
	if open() || h.has("main.go") || !h.has("1 read, 1 edited") || !h.has("Run the tests") || !h.has("failed") {
		t.Fatal("folded, the run shows what it holds only")
	}
	h.clickButton(run)
	if !open() || !h.has("main.go") || h.has("Unified") {
		t.Fatal("the run didn't open, or its change did")
	}
	h.clickButton(diff)
	if !h.has("Unified") {
		t.Fatal("the change didn't open")
	}
	h.clickButton("pnFold" + id)
	if open() || h.u.treeOpen[diff] {
		t.Fatal("Fold all left something open")
	}
	h.clickButton("pnFold" + id)
	if !open() || h.u.treeOpen[diff] {
		t.Fatal("Unfold all opens the runs, not the changes")
	}
	h.clickButton(run)
	if open() {
		t.Fatal("the run didn't fold")
	}
	h.u.explain(id, bash.Cmd)
	h.pumpUntil("the explanation's failure", func() bool { h.frame(); return h.has("no Haiku in tests") })
}

// TestTreeFailed: a run with a failure stays open and counts it.
func TestTreeFailed(t *testing.T) {
	h := newHarness(t)
	bad := tool("Bash  go vet")
	bad.Failed = true
	id := treeCard(h, tool("Read  a.go"), bad, kanban.ChatMsg{Who: "claude", Text: "Broken."})
	h.frame()
	if !h.u.treeRows(id)[0].open || !h.has("1 failed") {
		t.Fatal("the failure is hidden")
	}
}

// TestTreeNote: what one Claude tells another is cut to a few lines, More
// shows it whole.
func TestTreeNote(t *testing.T) {
	h := newHarness(t)
	id := treeCard(h, kanban.ChatMsg{Who: "peer", Text: strings.Repeat("a line of the note\n", 20)}, kanban.ChatMsg{Who: "peer", Text: "short"})
	h.frame()
	if !h.has("Infra Claude") || !h.has("More") {
		t.Fatal("a long note isn't cut")
	}
	h.clickButton("moremsg" + id + "-0")
	if !h.u.treeOpen["msg"+id+"-0"] || !h.has("Less") {
		t.Fatal("More didn't open it")
	}
	h.clickButton("moremsg" + id + "-0")
	if h.has("Less") {
		t.Fatal("Less didn't cut it")
	}
}

// TestPromptKeys: Alt+Up goes back a prompt at a time, Alt+Down on to the
// end; out of view, a section's prompt is pinned at the top, a click goes to it.
func TestPromptKeys(t *testing.T) {
	h := newHarness(t)
	var msgs []kanban.ChatMsg
	for i := range 3 {
		msgs = append(msgs, kanban.ChatMsg{Who: "you", Text: fmt.Sprintf("prompt %d", i)},
			kanban.ChatMsg{Who: "claude", Text: strings.Repeat("A paragraph.\n\n", 60)})
	}
	id := treeCard(h, msgs...)
	h.u.chatFocus = true
	h.frame()
	h.frame()
	at := func(want int, pinned string) {
		t.Helper()
		h.frame()
		p := h.u.chatList.Position
		if p.First != want {
			t.Fatalf("at row %d, want %d", p.First, want)
		}
		if pinned != "" && !h.has(pinned) {
			t.Fatalf("%q isn't pinned", pinned)
		}
	}
	at(5, "prompt 2")
	h.send(press(key.NameUpArrow, key.ModAlt))
	at(4, "")
	h.send(press(key.NameUpArrow, key.ModAlt))
	at(2, "")
	h.send(press(key.NameUpArrow, key.ModAlt))
	h.send(press(key.NameUpArrow, key.ModAlt)) // none before the first
	at(0, "")
	h.send(press(key.NameDownArrow, key.ModAlt))
	at(2, "")
	h.u.chatList.Position.First, h.u.chatList.Position.Offset = 3, 50
	at(3, "prompt 1")
	h.clickButton("pnPinned")
	at(2, "")
	h.send(press(key.NameDownArrow, key.ModAlt))
	h.send(press(key.NameDownArrow, key.ModAlt)) // past the last: the end
	at(5, "prompt 2")
	if h.u.chatList.Position.BeforeEnd {
		t.Fatal("not at the end")
	}
	if !h.r.Source().Focused(&h.u.chatIn) {
		t.Fatal("the message box lost the keyboard")
	}
	_ = id
}

// TestTreeMirror: a subagent's answer stays out of the card's phone topic.
func TestTreeMirror(t *testing.T) {
	h := newHarness(t)
	posts, _, _ := h.u.rmPosts("c", orgs.MirrorFull, []kanban.ChatMsg{{Who: "agent", Name: "Explore", Text: "inner"}, {Who: "claude", Text: "outer"}}, nil)
	if got := strings.Join(posts, "|"); got != "**Claude**\n\nouter" {
		t.Fatalf("%q", got)
	}
}
