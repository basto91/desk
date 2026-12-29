package ui

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/kanban"
)

// zed is a fake ACP client on acpServe: lines it sends, messages it reads.
type zed struct {
	h    *harness
	conn net.Conn
	in   chan map[string]any
	id   int
}

func newZed(h *harness) *zed {
	h.u.zedOn.Store(true) // off by default (Settings → IDE)
	a, b := net.Pipe()
	go h.u.acpServe(b)
	z := &zed{h: h, conn: a, in: make(chan map[string]any, 100)}
	go func() {
		s := bufio.NewScanner(a)
		s.Buffer(nil, 1<<20)
		for s.Scan() {
			var m map[string]any
			json.Unmarshal(s.Bytes(), &m)
			z.in <- m
		}
	}()
	h.t.Cleanup(func() { a.Close() })
	return z
}

func (z *zed) write(v any) {
	b, _ := json.Marshal(v)
	go z.conn.Write(append(b, '\n')) // net.Pipe blocks until read: never on the test's goroutine
}

// call sends a request and returns its id.
func (z *zed) call(method string, params any) float64 {
	z.id++
	z.write(map[string]any{"jsonrpc": "2.0", "id": z.id, "method": method, "params": params})
	return float64(z.id)
}

// next is the next message, running frames until it comes.
func (z *zed) next() map[string]any {
	z.h.t.Helper()
	var m map[string]any
	z.h.pumpUntil("an ACP message", func() bool {
		select {
		case m = <-z.in:
			return true
		default:
			return false
		}
	})
	return m
}

// answer is the response to request id, gathering the notifications before it.
func (z *zed) answer(id float64) (map[string]any, []map[string]any) {
	z.h.t.Helper()
	var notes []map[string]any
	for {
		m := z.next()
		if m["id"] == id && m["method"] == nil {
			return m, notes
		}
		notes = append(notes, m)
	}
}

func result(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	r, ok := m["result"].(map[string]any)
	if !ok {
		t.Fatalf("no result: %v", m)
	}
	return r
}

func errCode(m map[string]any) float64 {
	e, _ := m["error"].(map[string]any)
	return e["code"].(float64)
}

func updates(notes []map[string]any) (kinds []string) {
	for _, n := range notes {
		if n["method"] == "session/update" {
			kinds = append(kinds, n["params"].(map[string]any)["update"].(map[string]any)["sessionUpdate"].(string))
		}
	}
	return kinds
}

// TestACPSession: an editor opens a session in a folder of an organization
// (an ad-hoc card), prompts it with text, an image and files, sees the
// turn's text, tools and their ends, answers a permission, and gets the
// turn's end; another editor lists and loads it.
func TestACPSession(t *testing.T) {
	h := newHarness(t)
	h.u.orgList = []string{"Acme", "Globex"}
	root := os.Getenv("DESK_ROOT")
	z := newZed(h)
	r, _ := z.answer(z.call("initialize", map[string]any{"protocolVersion": 1}))
	if res := result(t, r); res["protocolVersion"] != float64(1) || res["agentCapabilities"].(map[string]any)["loadSession"] != true {
		t.Errorf("initialize: %v", res)
	}
	r, _ = z.answer(z.call("session/new", map[string]any{"cwd": "/elsewhere", "mcpServers": []any{}}))
	if errCode(r) != -32602 {
		t.Errorf("a folder in no organization: %v", r)
	}
	r, _ = z.answer(z.call("session/new", map[string]any{"cwd": filepath.Join(root, "Acme", "api"), "mcpServers": []any{}}))
	id := result(t, r)["sessionId"].(string)
	c := h.u.b.Card(id)
	if c == nil || !c.AdHoc || c.Org != "Acme" || c.Dir != "api" {
		t.Fatalf("the session's card: %+v", c)
	}
	if r, _ = z.answer(z.call("session/new", map[string]any{"cwd": filepath.Join(root, "Globex")})); h.u.b.Card(result(t, r)["sessionId"].(string)).Dir != "" {
		t.Error("an organization's own folder: a folder inside it")
	}

	png := base64.StdEncoding.EncodeToString([]byte("\x89PNG"))
	pid := z.call("session/prompt", map[string]any{"sessionId": id, "prompt": []any{
		map[string]any{"type": "text", "text": "Fix this"},
		map[string]any{"type": "image", "data": png, "mimeType": "image/png"},
		map[string]any{"type": "resource_link", "uri": "file:///src/a.go", "name": "a.go"},
		map[string]any{"type": "resource", "resource": map[string]any{"uri": "file:///src/b.go#L3:5", "text": "x := 1\n"}},
		map[string]any{"type": "resource_link", "uri": "https://example.com/doc", "name": "doc"},
	}})
	h.pumpUntil("the card's Claude", func() bool { return len(h.claudes) == 1 && len(h.claudes[0].prompts) == 1 })
	f := h.claudes[0]
	if want := "Fix this\n[Image 1]\n@/src/a.go\n@/src/b.go:3-5:\n```\nx := 1\n```\n@https://example.com/doc"; !strings.Contains(f.prompts[0], want) {
		t.Errorf("prompt %q, want %q in it", f.prompts[0], want)
	}
	if len(f.images[0]) != 1 {
		t.Errorf("images %v", f.images)
	}
	busy := z.call("session/prompt", map[string]any{"sessionId": id, "prompt": []any{map[string]any{"type": "text", "text": "more"}}})
	if r, _ := z.answer(busy); errCode(r) != -32600 {
		t.Errorf("a prompt while the turn runs: %v", r)
	}

	f.on(claude.Event{Kind: claude.KindText, Text: "Looking.\nDESK-STATUS: done"})
	f.on(claude.Event{Kind: claude.KindText, Text: "sub", Parent: "t1"}) // a subagent's: desk's only
	f.on(claude.Event{Kind: claude.KindTool, ToolID: "t2", Tool: "Edit", Text: "Edit a.go", Path: "/src/a.go", Edits: []claude.Edit{{Old: "a", New: "b"}}})
	f.on(claude.Event{Kind: claude.KindTool, ToolID: "t3", Tool: "Bash", Text: "Bash go test", Cmd: "go test", Detail: "Run the tests"})
	f.on(claude.Event{Kind: claude.KindToolDone, ToolID: "t2"})
	f.on(claude.Event{Kind: claude.KindToolDone, ToolID: "t3", Error: true})
	f.on(claude.Event{Kind: claude.KindAsk, Ask: &claude.Request{ID: "r1", Tool: "Bash", Line: "rm x", Input: json.RawMessage(`{"command":"rm x"}`)}})
	var ask map[string]any
	var notes []map[string]any
	for ask == nil {
		m := z.next()
		if m["method"] == "session/request_permission" {
			ask = m
		} else {
			notes = append(notes, m)
		}
	}
	if got := strings.Join(updates(notes), " "); got != "agent_message_chunk tool_call tool_call tool_call_update tool_call_update" {
		t.Errorf("updates %q", got)
	}
	if txt := notes[0]["params"].(map[string]any)["update"].(map[string]any)["content"].(map[string]any)["text"]; txt != "Looking." {
		t.Errorf("text %q: desk's lines out", txt)
	}
	edit := notes[1]["params"].(map[string]any)["update"].(map[string]any)
	if edit["kind"] != "edit" || edit["content"].([]any)[0].(map[string]any)["newText"] != "b" || edit["locations"] == nil {
		t.Errorf("edit %v", edit)
	}
	if notes[4]["params"].(map[string]any)["update"].(map[string]any)["status"] != "failed" {
		t.Errorf("a failed tool: %v", notes[4])
	}
	z.write(map[string]any{"jsonrpc": "2.0", "id": ask["id"], "result": map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": "allow"}}})
	h.pumpUntil("the permission answered", func() bool { return len(f.replies) == 1 })
	if !strings.HasPrefix(f.replies[0], "r1 allow") {
		t.Errorf("replies %v", f.replies)
	}
	f.on(claude.Event{Kind: claude.KindResult})
	r, _ = z.answer(pid)
	if result(t, r)["stopReason"] != "end_turn" {
		t.Errorf("turn end: %v", r)
	}

	// another editor: its threads for the project, then the conversation
	z2 := newZed(h)
	z2.answer(z2.call("initialize", map[string]any{"protocolVersion": 1}))
	r, _ = z2.answer(z2.call("session/list", map[string]any{"cwd": filepath.Join(root, "Acme")}))
	ss := result(t, r)["sessions"].([]any)
	if len(ss) != 1 || ss[0].(map[string]any)["sessionId"] != id {
		t.Errorf("list %v", ss)
	}
	if r, _ = z2.answer(z2.call("session/list", map[string]any{"cwd": "/elsewhere"})); len(result(t, r)["sessions"].([]any)) != 0 {
		t.Errorf("another project's: %v", r)
	}
	r, notes = z2.answer(z2.call("session/load", map[string]any{"sessionId": id, "cwd": root, "mcpServers": []any{}}))
	result(t, r)
	if got := strings.Join(updates(notes), " "); !strings.HasPrefix(got, "user_message_chunk agent_message_chunk tool_call tool_call") {
		t.Errorf("replay %q", got)
	}
	if r, _ = z2.answer(z2.call("session/load", map[string]any{"sessionId": "nope"})); errCode(r) != -32002 {
		t.Errorf("load of no card: %v", r)
	}
	if r, _ = z2.answer(z2.call("session/prompt", map[string]any{"sessionId": "nope", "prompt": []any{}})); errCode(r) != -32002 {
		t.Errorf("prompt of no card: %v", r)
	}
	if r, _ = z2.answer(z2.call("bogus", nil)); errCode(r) != -32601 {
		t.Errorf("unknown method: %v", r)
	}
	if r, _ = z2.answer(z2.call("session/load", "not an object")); errCode(r) != -32602 {
		t.Errorf("bad params: %v", r)
	}
	if r, _ = z2.answer(z2.call("session/prompt", map[string]any{"sessionId": id, "prompt": []any{map[string]any{"type": "image", "data": "!!"}}})); errCode(r) != -32602 {
		t.Errorf("a broken image: %v", r)
	}
	if r, _ = z2.answer(z2.call("session/prompt", map[string]any{"sessionId": id, "prompt": []any{"x"}})); errCode(r) != -32602 {
		t.Errorf("a block that isn't one: %v", r)
	}
	z2.conn.Close()
	h.pumpUntil("the gone editor dropped", func() bool { return len(h.u.acps) == 1 })
}

// TestACPCancel: the editor's cancel stops the turn, which ends cancelled;
// one desk refuses (a "!" command running) is an error; a turn that fails
// says why.
func TestACPCancel(t *testing.T) {
	h := newHarness(t)
	c := h.u.b.Add(0, kanban.Card{Title: "T", Org: "Acme", Session: kanban.Session{ID: "s1"}})
	z := newZed(h)
	z.answer(z.call("initialize", nil))
	text := []any{map[string]any{"type": "text", "text": "go"}}
	pid := z.call("session/prompt", map[string]any{"sessionId": c.ID, "prompt": text})
	h.pumpUntil("the card's Claude", func() bool { return len(h.claudes) == 1 })
	z.write(map[string]any{"jsonrpc": "2.0", "method": "session/cancel", "params": map[string]any{"sessionId": c.ID}})
	h.pumpUntil("the stop", func() bool { return len(h.u.acps) == 1 && h.u.acps[0].stops[c.ID] })
	h.claudes[0].on(claude.Event{Kind: claude.KindResult, Error: true})
	if r, _ := z.answer(pid); result(t, r)["stopReason"] != "cancelled" {
		t.Errorf("cancelled: %v", r)
	}
	pid = z.call("session/prompt", map[string]any{"sessionId": c.ID, "prompt": text})
	h.pumpUntil("the second turn", func() bool { return len(h.claudes[0].prompts) == 2 })
	h.claudes[0].on(claude.Event{Kind: claude.KindExit, Text: "it broke"})
	r, notes := z.answer(pid)
	if result(t, r)["stopReason"] != "end_turn" || strings.Join(updates(notes), " ") != "agent_message_chunk" {
		t.Errorf("a failed turn: %v %v", r, notes)
	}
	h.u.shellStop[c.ID] = func() {}
	if r, _ := z.answer(z.call("session/prompt", map[string]any{"sessionId": c.ID, "prompt": text})); errCode(r) != -32600 {
		t.Errorf("refused: %v", r)
	}
}

// TestACPAskAnsweredInDesk: an answer the editor gives after desk's own is dropped;
// one it cancels is still desk's; an always allows the tool from then on, and
// one never asked of the editor.
func TestACPAskAnsweredInDesk(t *testing.T) {
	h := newHarness(t)
	c := h.u.b.Add(0, kanban.Card{Title: "T", Org: "Acme"})
	z := newZed(h)
	z.answer(z.call("initialize", nil))
	pid := z.call("session/prompt", map[string]any{"sessionId": c.ID, "prompt": []any{map[string]any{"type": "text", "text": "go"}}})
	h.pumpUntil("the card's Claude", func() bool { return len(h.claudes) == 1 })
	f := h.claudes[0]
	ask := func(id string) map[string]any {
		f.on(claude.Event{Kind: claude.KindAsk, Ask: &claude.Request{ID: id, Tool: "Bash", Line: "ls", Input: json.RawMessage(`{"command":"ls"}`)}})
		for {
			if m := z.next(); m["method"] == "session/request_permission" {
				return m
			}
		}
	}
	reply := func(m map[string]any, outcome map[string]any) {
		z.write(map[string]any{"jsonrpc": "2.0", "id": m["id"], "result": map[string]any{"outcome": outcome}})
	}
	m := ask("r1")
	h.u.answerAsk(c.ID, false) // desk first
	reply(m, map[string]any{"outcome": "selected", "optionId": "allow"})
	m = ask("r2")
	reply(m, map[string]any{"outcome": "cancelled"})
	h.u.answerAsk(c.ID, false) // cancelled in the editor, still desk's to answer: the next waits for it
	m = ask("r3")
	reply(m, map[string]any{"outcome": "selected", "optionId": "deny"})
	h.pumpUntil("the deny", func() bool { return len(f.replies) == 3 })
	m = ask("r4")
	reply(m, map[string]any{"outcome": "selected", "optionId": "always"})
	h.pumpUntil("the always", func() bool { return len(f.replies) == 4 })
	if !strings.HasPrefix(f.replies[0], "r1 deny") || !strings.HasPrefix(f.replies[1], "r2 deny") || !strings.HasPrefix(f.replies[2], "r3 deny") || !strings.HasPrefix(f.replies[3], "r4 allow") {
		t.Errorf("replies %v", f.replies)
	}
	f.on(claude.Event{Kind: claude.KindAsk, Ask: &claude.Request{ID: "r5", Tool: "Bash", Line: "ls", Input: json.RawMessage(`{}`)}})
	f.on(claude.Event{Kind: claude.KindResult})
	_, notes := z.answer(pid)
	for _, n := range notes {
		if n["method"] == "session/request_permission" {
			t.Errorf("asked what's allowed: %v", n)
		}
	}
	if !strings.HasPrefix(f.replies[len(f.replies)-1], "r5 allow") {
		t.Errorf("replies %v", f.replies)
	}
	if len(f.replies) != 5 { // each once: r2's cancel answered nothing, desk did
		t.Errorf("replies %v", f.replies)
	}
}

// TestACPGoneMidTurn: an editor that goes while its prompt waits leaves
// the turn to desk; the list without a folder is every card with a
// session, newest first, archived ones out.
func TestACPGoneMidTurn(t *testing.T) {
	h := newHarness(t)
	c := h.u.b.Add(0, kanban.Card{Title: "T", Org: "Acme"})
	old := h.u.b.Add(0, kanban.Card{Title: "Old", Org: "Acme", Session: kanban.Session{ID: "s0"}})
	h.u.b.ArchiveCard(old.ID)
	h.u.b.Add(0, kanban.Card{Title: "Fresh", Org: "Acme"})
	before := h.u.b.Add(0, kanban.Card{Title: "Before", Org: "Acme", Session: kanban.Session{ID: "s1"}})
	h.u.b.Card(before.ID).Updated = before.Created.AddDate(0, 0, -1) // older than T's turn
	z := newZed(h)
	z.answer(z.call("initialize", nil))
	z.call("session/prompt", map[string]any{"sessionId": c.ID, "prompt": []any{map[string]any{"type": "text", "text": "go"}}})
	h.pumpUntil("the card's Claude", func() bool { return len(h.claudes) == 1 })
	r, _ := z.answer(z.call("session/list", map[string]any{}))
	if ss := result(t, r)["sessions"].([]any); len(ss) != 2 || ss[0].(map[string]any)["sessionId"] != c.ID ||
		ss[1].(map[string]any)["sessionId"] != before.ID {
		t.Errorf("list %v", ss)
	}
	z.conn.Close()
	h.pumpUntil("the gone editor dropped", func() bool { return len(h.u.acps) == 0 })
	h.claudes[0].on(claude.Event{Kind: claude.KindResult})
	h.frame()
}

// TestACPImageNotSaved: an image desk can't keep fails the prompt.
func TestACPImageNotSaved(t *testing.T) {
	h := newHarness(t)
	os.WriteFile(h.u.imagesDir(), nil, 0o600) // a file where its folder goes
	if _, _, err := h.u.acpText([]json.RawMessage{json.RawMessage(`{"type":"image","data":"","mimeType":"image/png"}`)}); err == nil {
		t.Error("an image not saved went")
	}
}

func TestToolKind(t *testing.T) {
	for tool, want := range map[string]string{"Read": "read", "Write": "edit", "Bash": "execute", "Glob": "search", "WebFetch": "fetch", "Agent": "other"} {
		if got := toolKind(tool); got != want {
			t.Errorf("%s: %s, want %s", tool, got, want)
		}
	}
}

func TestFilePath(t *testing.T) {
	for in, want := range map[string]string{"file:///a/b.go": "/a/b.go", "file:///a/b.go#L7": "/a/b.go:7", "zed://x": "zed://x", "%zz": "%zz"} {
		if got := filePath(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}
