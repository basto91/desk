package ui

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/orgs"
	"github.com/lfdominguez/desk/internal/tgbot"
)

// agentRows is the sidebar's Agent Sessions rows.
func (h *harness) agentRows() []sideItem {
	for _, s := range h.u.sections() {
		if s.title == "Agent Sessions" {
			return s.items
		}
	}
	return nil
}

// TestDeskAgent: the sidebar's Desk row, the palette and Ctrl+Shift+A open
// the Desk agent's one session, off the board, on the user's own profile in
// desk's root with desk's tools; a config change it asks for shows its diff;
// its header has no card buttons and Start fresh forgets the session; it is
// never edited, archived, put on the board or in a terminal.
func TestDeskAgent(t *testing.T) {
	h := newHarness(t)
	var fakes []*fakeClaude
	replace(t, &startClaude, func(o claude.Options, on func(claude.Event)) (session, error) {
		fk := &fakeClaude{opts: o, on: on}
		fakes = append(fakes, fk)
		return fk, nil
	})
	h.u.cardSock = "/run/x.sock"
	if rows := h.agentRows(); len(rows) == 0 || rows[0].view != viewDesk {
		t.Fatalf("no Desk row first: %+v", rows)
	}
	h.clickButton("side" + viewDesk)
	id := h.u.deskID()
	c := h.u.b.Card(id)
	if id == "" || h.u.view != "sess:"+id || !c.Desk || !c.AdHoc || h.agentRows()[0].view != "sess:"+id || h.u.count("") != 0 {
		t.Fatalf("opened %q, view %q", id, h.u.view)
	}
	h.frame()
	if h.hasButton("pnStart"+id) || !h.has("Ask in plain words") {
		t.Fatal("the Desk session offers a card's Start working")
	}
	h.u.view = ""
	h.send(press("A", key.ModShortcut|key.ModShift))
	h.u.openPalette()
	if i := slices.IndexFunc(h.u.palItems(), func(p *palItem) bool { return p.id == "act:desk" }); i < 0 {
		t.Fatal("not in the palette")
	}
	h.u.pal = nil
	n := 0
	for _, col := range h.u.b.Columns {
		for _, x := range col.Cards {
			if x.Desk {
				n++
			}
		}
	}
	if h.u.view != "" || !h.u.float.open || n != 1 { // the key opens its floating card
		t.Fatalf("the key: view %q, %d Desk cards", h.u.view, n)
	}
	h.u.floatClose()
	h.u.openDesk()

	h.u.send(id, "turn on worktrees for Acme")
	o := fakes[0].opts
	args := strings.Join(o.Args, " ")
	if len(fakes) != 1 || o.Org != "" || o.Dir != h.u.root || !o.Strict || !strings.Contains(o.System, "Desk agent") || o.Resume != "" || o.New != c.Session.ID ||
		!strings.Contains(args, "mcp__desk__card_move") || strings.Contains(args, "mcp__desk__config_set") || strings.Contains(args, "mcp__desk__card_delete") {
		t.Fatalf("started %+v", o)
	}
	fakes[0].on(claude.Event{Kind: claude.KindAsk, Ask: &claude.Request{ID: "r1", Tool: "mcp__desk__config_set",
		Input: json.RawMessage(`{"org":"acme","key":"git.worktrees","value":true}`)}})
	h.frame()
	a := h.u.asks[id]
	if a == nil || a.r.Line != "Change acme's desk.toml: git.worktrees" || !strings.Contains(a.preview, "+[git]") || !strings.Contains(a.preview, "+  worktrees = true") {
		t.Fatalf("ask %+v", a)
	}
	h.u.answerAsk(id, true)
	if fakes[0].replies[0] != `r1 allow {"org":"acme","key":"git.worktrees","value":true}` {
		t.Fatalf("answer %v", fakes[0].replies)
	}

	for _, b := range []string{"pnArchive", "pnEdit", "pnTerm", "pnWS", "pnBoard"} {
		if h.hasButton(b) {
			t.Errorf("a card's %s on the Desk", b)
		}
	}
	h.u.open(id)
	h.u.terminal(id)
	h.u.archiveCard(id)
	h.u.toBoard(id)
	if h.u.edit != nil || h.u.terms[id] != nil || h.u.deskID() != id || !h.u.b.Card(id).AdHoc {
		t.Fatal("the Desk agent was treated as a card")
	}
	h.clickButton("pnFresh")
	if c := h.u.b.Card(id); c.Session.ID != "" || h.u.procs[id] != nil || c.Status != kanban.StatusIdle {
		t.Fatalf("not afresh: %+v", c.Session)
	}
	if len(h.u.chat(id)) != 0 || len(kanban.LoadChat(h.u.chatFile(id))) != 0 {
		t.Fatalf("the conversation stayed: %+v", h.u.chat(id))
	}
	h.u.send(id, "hello again")
	if len(fakes) != 2 || fakes[1].opts.New == "" || fakes[1].opts.New == o.New {
		t.Fatalf("a new conversation: %+v", fakes[1].opts)
	}
	h.u.deskForget()
	h.u.deskForget() // twice is fine
}

// TestDeskGuide: the Desk agent's prompt makes it desk's guide, with every
// page of the docs listed and the interview to ask with; its docs tools
// search and read them.
func TestDeskGuide(t *testing.T) {
	h := newHarness(t)
	var o claude.Options
	replace(t, &startClaude, func(opts claude.Options, on func(claude.Event)) (session, error) {
		o = opts
		return &fakeClaude{opts: opts, on: on}, nil
	})
	h.u.send(h.u.deskCard(), "how do I start?")
	for _, want := range []string{"desk's guide", "docs_search", "AskUserQuestion", "start/ pages", "At most one suggestion",
		"sessions/desk-agent — Desk agent: ", "start/quick-start — "} {
		if !strings.Contains(o.System, want) {
			t.Errorf("no %q in the prompt", want)
		}
	}
	if !strings.Contains(strings.Join(o.Args, "|"), "|--tools|AskUserQuestion") || strings.Contains(strings.Join(o.Args, " "), "mcp__desk__docs_read,AskUserQuestion") {
		t.Errorf("tools %v", o.Args)
	}
	call := func(name, args string) (string, bool) { return h.tool("desk:", name, args) }
	if s, ok := call("docs_search", `{"query":"floating card"}`); !ok || !strings.Contains(s, "1. Desk agent › The floating card — sessions/desk-agent#the-floating-card (https://desk.domivega.com/sessions/desk-agent/#the-floating-card)\n   ") ||
		strings.Count(s, "\n   ") != docsHits {
		t.Errorf("search %v %s", ok, s)
	}
	if s, _ := call("docs_search", `{"query":"floating card","max":2}`); strings.Count(s, "\n   ") != 2 {
		t.Errorf("search max %s", s)
	}
	if s, ok := call("docs_search", `{"query":"zzqqxx"}`); !ok || !strings.Contains(s, "Nothing in desk's documentation") {
		t.Errorf("search none %s", s)
	}
	if s, ok := call("docs_lookup", `{"kind":"key","name":"ctrl+k"}`); !ok || !strings.HasPrefix(s, "1. Keys › Anywhere › Ctrl+K — reference/keys#anywhere (") {
		t.Errorf("lookup %v %s", ok, s)
	}
	if s, ok := call("docs_lookup", `{"kind":"tool","name":"zzqqxx"}`); !ok || !strings.HasPrefix(s, "No tool named like") {
		t.Errorf("lookup none %s", s)
	}
	if s, ok := call("docs_lookup", `{"kind":"button","name":"x"}`); ok || !strings.Contains(s, "no kind") {
		t.Errorf("lookup kind %s", s)
	}
	if s, ok := call("docs_read", `{"path":"sessions/desk-agent#opening-it","section":"The floating card"}`); !ok || !strings.HasPrefix(s, "From sessions/desk-agent (Desk agent):\n\n## The floating card") {
		t.Errorf("read section %v %.80q", ok, s)
	}
	if s, ok := call("docs_read", `{}`); !ok || !strings.Contains(s, "reference/keys — ") {
		t.Errorf("index %.80q", s)
	}
	if s, ok := call("docs_read", `{"path":"nowhere"}`); ok || !strings.Contains(s, "docs_search") {
		t.Errorf("no page %s", s)
	}
}

// TestDeskInterview: the Desk agent's AskUserQuestion is answered in its
// floating card, by a click or by keys, and from the General chat by an
// option's button, after what it said before asking.
func TestDeskInterview(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "")
	var fakes []*fakeClaude
	replace(t, &startClaude, func(o claude.Options, on func(claude.Event)) (session, error) {
		fk := &fakeClaude{opts: o, on: on}
		fakes = append(fakes, fk)
		return fk, nil
	})
	var qs []claude.Question
	json.Unmarshal([]byte(`[{"question":"Which organization?","options":[{"label":"Acme"},{"label":"Globex"}]}]`), &qs)
	ask := func(rid string, qs []claude.Question) {
		fakes[0].on(claude.Event{Kind: claude.KindAsk, Ask: &claude.Request{ID: rid, Tool: "AskUserQuestion", Input: json.RawMessage(`{}`), Questions: qs}})
		h.frame()
		h.frame()
	}

	h.u.phoneUpdate(dm("make a card for the login bug"))
	id := h.u.deskID()
	fakes[0].on(claude.Event{Kind: claude.KindText, Text: "Sure."})
	n := len(posted(f))
	ask("r1", qs)
	h.pumpUntil("the question", func() bool { return len(posted(f)) > n+1 })
	if got := posted(f)[n:]; got[0] != "Sure." || !strings.HasPrefix(got[1], `❓ 1\. Which organization? \(Acme / Globex\)`) {
		t.Fatalf("posted %q", got)
	}
	h.u.phoneUpdate(tgbot.Update{Callback: &tgbot.Callback{ID: "cb", Data: buttonData(t, f, "Globex"), From: tgbot.User{ID: 42}, Message: &tgbot.Message{ID: 80, Chat: tgbot.Chat{ID: 42, Type: "private"}}}})
	if r := fakes[0].replies; len(r) != 1 || !strings.HasPrefix(r[0], "r1 allow ") || !strings.Contains(r[0], `"Which organization?":"Globex"`) {
		t.Fatalf("phone answer %v", r)
	}
	var two []claude.Question // more than one question: in words, no buttons
	json.Unmarshal([]byte(`[{"question":"A?","options":[{"label":"a"}]},{"question":"B?","options":[{"label":"b"}]}]`), &two)
	n = len(posted(f))
	ask("r2", two)
	h.pumpUntil("two questions", func() bool { return len(posted(f)) > n })
	if got := posted(f)[n]; !strings.Contains(got, "own words") || f.Last("sendRichMessage")["reply_markup"] != nil {
		t.Fatalf("two questions %q %v", got, f.Last("sendRichMessage")["reply_markup"])
	}
	h.u.phoneUpdate(dm("a, then b"))
	if r := fakes[0].replies; len(r) != 2 || !strings.Contains(r[1], "own words instead: a, then b") {
		t.Fatalf("words %v", r)
	}
	fakes[0].on(claude.Event{Kind: claude.KindResult})
	h.frame()

	h.clickButton("floatBtn") // the window's floating card
	ask("r3", qs)
	if !h.has("Which organization?") || !h.hasButton("float:ask"+id+"-0-1") {
		t.Fatal("no interview in the floating card")
	}
	h.clickButton("float:ask" + id + "-0-0")
	h.clickButton("float:askSend" + id)
	if r := fakes[0].replies; len(r) != 3 || !strings.Contains(r[2], `"Which organization?":"Acme"`) {
		t.Fatalf("clicked %v", r)
	}
	ask("r4", qs)
	h.u.blur = true // the keys answer once the box doesn't have them
	h.frame()
	h.send(press("2", 0))
	h.send(press(key.NameReturn, 0))
	if r := fakes[0].replies; len(r) != 4 || !strings.Contains(r[3], `"Which organization?":"Globex"`) {
		t.Fatalf("keys %v", r)
	}
}

// TestDeskForgetNone: start fresh with no Desk agent yet does nothing.
func TestDeskForgetNone(t *testing.T) {
	h := newHarness(t)
	h.u.deskForget()
	if h.u.deskID() != "" {
		t.Fatal("made one")
	}
	h.u.orgList = nil
	if s := h.u.orgsText(); !strings.HasPrefix(s, "No organizations") {
		t.Fatalf("no orgs: %s", s)
	}
	if _, _, _, _, err := h.u.configChange("", "x", json.RawMessage("tru")); err == nil || !strings.HasPrefix(err.Error(), "value:") {
		t.Fatalf("bad value: %v", err)
	}
}

// TestDeskBoardTools: the Desk agent's card tools move, edit, archive,
// restore, start, stop and delete cards, each undone by the toast where it
// can be, and refuse what doesn't check out.
func TestDeskBoardTools(t *testing.T) {
	h := newHarness(t)
	fake := &fakeClaude{}
	replace(t, &startClaude, func(o claude.Options, on func(claude.Event)) (session, error) { fake.on = on; return fake, nil })
	a := h.u.b.Add(h.u.b.Column("To do"), kanban.Card{Title: "Fix login", Org: "Acme"})
	adhoc := h.u.b.Add(h.u.b.Column("In progress"), kanban.Card{Org: "Acme", AdHoc: true})
	call := func(name, args string) (string, bool) { return h.tool("desk:", name, args) }
	key := a.Key()
	col := func() string { c, _ := h.u.b.Find(a.ID); return h.u.b.Columns[c].Title }
	for _, x := range []struct {
		name, args, want string
		ok               bool
	}{
		{"card_move", `{"key":"` + key + `","column":"review"}`, "Moved " + key + " from To do to Review.", true},
		{"card_move", `{"key":"` + key + `","column":"Review"}`, "is in Review already", true},
		{"card_move", `{"key":"` + key + `","column":"Later"}`, `no column "Later"`, false},
		{"card_move", `{"key":"` + adhoc.Key() + `","column":"Done"}`, "ad-hoc session", false},
		{"card_move", `{"key":"DESK-404","column":"Done"}`, "no card DESK-404", false},
		{"card_edit", `{"key":"` + key + `","title":" "}`, "needs a title", false},
		{"card_edit", `{"key":"` + key + `","priority":"urgent"}`, "priority:", false},
		{"card_edit", `{"key":"` + key + `","due":"soon"}`, "due:", false},
		{"card_edit", `{"key":"` + key + `","org":"Nowhere"}`, "no organization", false},
		{"card_edit", `{"key":"` + key + `","folder":"nope"}`, `no folder "nope"`, false},
		{"card_edit", `{"key":"` + key + `","labels":1}`, "cannot unmarshal", false},
		{"card_stop", `{"key":"` + key + `"}`, "isn't on a turn", true},
		{"orgs", `{}`, "- Acme · ", true},
		{"tickets", `{}`, "", true},
		{"alerts", `{"org":"Acme"}`, "", true},
		{"ci", `{}`, "", true},
		{"card_read", `{"org":"Nowhere"}`, "no organization", false},
		{"nonesuch", `{"key":"` + key + `"}`, "no tool nonesuch", false},
	} {
		if s, ok := call(x.name, x.args); ok != x.ok || !strings.Contains(s, x.want) {
			t.Errorf("%s %s: %v %s", x.name, x.args, ok, s)
		}
	}
	h.frame()
	h.u.runUndo()
	if col() != "To do" {
		t.Fatalf("move not undone: %s", col())
	}
	if s, ok := call("card_edit", `{"key":"`+key+`","title":"Fix the login","notes":"n","labels":["web"],"priority":"High","due":"2030-01-02","folder":"api/v2"}`); !ok {
		t.Fatal(s)
	}
	if c := h.u.b.Card(a.ID); c.Title != "Fix the login" || !c.Named || c.Notes != "n" || c.Labels[0] != "web" || c.Priority != kanban.PrioHigh || c.Due != "2030-01-02" || c.Dir != "api/v2" {
		t.Fatalf("edited %+v", c)
	}
	h.u.runUndo()
	if c := h.u.b.Card(a.ID); c.Title != "Fix login" || c.Dir != "" || c.Named {
		t.Fatalf("edit not undone %+v", c)
	}
	if s, ok := call("card_edit", `{"key":"`+key+`","org":"globex"}`); !ok || h.u.b.Card(a.ID).Org != "Globex" {
		t.Fatal(s)
	}
	if s, _ := call("card_start", `{"key":"`+key+`"}`); s != "Started "+key+"." || len(fake.prompts) != 1 {
		t.Fatalf("start %s", s)
	}
	h.u.b.Card(a.ID).Status = kanban.StatusWorking
	if s, _ := call("card_stop", `{"key":"`+key+`"}`); s != "Stopped "+key+"'s turn." {
		t.Fatalf("stop %s", s)
	}
	if s, _ := call("card_archive", `{"key":"`+key+`"}`); !strings.HasPrefix(s, "Archived") || h.u.b.Card(a.ID) != nil && h.u.b.Card(a.ID).Archived.IsZero() {
		t.Fatalf("archive %s", s)
	}
	if s, ok := call("card_archive", `{"key":"DESK-404","restore":true}`); ok || !strings.Contains(s, "no archived card") {
		t.Fatalf("restore none %s", s)
	}
	if s, ok := call("card_archive", `{"key":"`+key+`","restore":true}`); !ok || h.u.cardOfKey(key) == nil {
		t.Fatalf("restore %s", s)
	}
	h.u.sel = a.ID
	if s, ok := call("card_delete", `{"key":"`+key+`"}`); !ok || h.u.cardOfKey(key) != nil || h.u.sel != "" {
		t.Fatalf("delete %s", s)
	}
	h.u.runUndo()
	if h.u.cardOfKey(key) == nil {
		t.Fatal("delete not undone")
	}
	if s, ok := call("card_message", `{"key":"`+h.u.deskCard()+`"}`); ok || !strings.Contains(s, "no card") { // the Desk agent isn't a card to work
		t.Fatalf("desk as a card: %s", s)
	}
	if s, ok := call("card_read", `{"key":"`+h.u.b.Card(h.u.deskID()).Key()+`"}`); ok {
		t.Fatalf("desk as a card: %s", s)
	}
}

// TestDeskUsage: the usage tool lists each account's plan limits.
func TestDeskUsage(t *testing.T) {
	h := newHarness(t)
	replace(t, &planLimits, func(ctx context.Context, home, acct string) ([]claude.Limit, error) {
		return []claude.Limit{{Name: "5h", Percent: 12}}, nil
	})
	if s, ok := h.tool("desk:", "usage", `{}`); !ok || !strings.Contains(s, "5h · 12") {
		t.Fatalf("usage %v %s", ok, s)
	}
}

// TestDeskConfig: config_read hides secrets; config_set changes one key of
// an organization's desk.toml or desk's settings.toml, keys desk doesn't
// know kept, adds and removes entries, and refuses a secret's value and
// paths that don't fit.
func TestDeskConfig(t *testing.T) {
	h := newHarness(t)
	h.orgToml("Acme", "custom = \"kept\"\n[[jira]]\nurl = \"https://globex.atlassian.net\"\ntoken = \"s3cret\"\n")
	call := func(name, args string) (string, bool) { return h.tool("desk:", name, args) }
	if s, ok := call("config_read", `{"org":"Acme"}`); !ok || strings.Contains(s, "s3cret") || !strings.Contains(s, "(set, hidden)") || !strings.Contains(s, "custom") {
		t.Fatalf("read %s", s)
	}
	if s, ok := call("config_read", `{}`); !ok || !strings.Contains(s, "settings.toml") || !strings.Contains(s, "(empty)") {
		t.Fatalf("read settings %s", s)
	}
	for _, x := range []struct{ args, want string }{
		{`{"org":"Acme","key":"jira.0.token","value":"abc"}`, "never writes a secret"},
		{`{"org":"Acme","key":"jira.1","value":{"url":"u","password":{"token":"x"}}}`, "never writes a secret"},
		{`{"org":"Acme","key":"git..worktrees","value":true}`, "dotted path"},
		{`{"org":"Acme","key":"custom.x","value":1}`, "parent is a value"},
		{`{"org":"Acme","key":"jira.5.url","value":"u"}`, "an entry's number"},
		{`{"org":"Acme","key":"jira.0","value":"u"}`, "is a table"},
		{`{"org":"Acme","key":"git","value":"on"}`, "not saved"},
		{`{"org":"Nowhere","key":"x","value":1}`, "no organization"},
	} {
		if s, ok := call("config_set", x.args); ok || !strings.Contains(s, x.want) {
			t.Errorf("%s: %v %s", x.args, ok, s)
		}
	}
	for _, args := range []string{
		`{"org":"Acme","key":"git.worktrees","value":true}`,
		`{"org":"Acme","key":"company.day_budget","value":5}`,
		`{"org":"Acme","key":"jira.1","value":{"url":"https://acme.example.com","token_env":"ACME_JIRA"}}`,
		`{"org":"Acme","key":"jira.0.labels","value":["a","b"]}`,
		`{"org":"Acme","key":"jira.0.labels.2","value":"c"}`,
		`{"org":"Acme","key":"jira.0.labels.0"}`,
		`{"org":"Acme","key":"trigger.0","value":{"name":"nightly","kind":"schedule","at":"02:00"}}`,
		`{"org":"Acme","key":"nothing.here","value":null}`,
	} {
		if s, ok := call("config_set", args); !ok {
			t.Fatalf("%s: %s", args, s)
		}
	}
	if s, _ := call("config_set", `{"org":"Acme","key":"git.worktrees","value":true}`); !strings.Contains(s, "Nothing to change") {
		t.Fatalf("same %s", s)
	}
	cfg, err := orgs.Load(h.u.root, "Acme")
	raw, _ := orgs.LoadRaw(h.u.root, "Acme")
	if err != nil || !cfg.Git.Worktrees || cfg.Company.DayBudget != 5 || len(cfg.Jira) != 2 || cfg.Jira[0].Token != "s3cret" || cfg.Jira[1].TokenEnv != "ACME_JIRA" ||
		raw["custom"] != "kept" || raw["nothing"] != nil || len(cfg.Triggers) != 1 {
		t.Fatalf("saved %+v %v %v", cfg, raw, err)
	}
	if got := raw["jira"].([]map[string]any)[0]["labels"]; len(got.([]any)) != 2 {
		t.Fatalf("labels %v", got)
	}
	if s, ok := call("config_set", `{"org":"Acme","key":"jira.1"}`); !ok || !strings.Contains(s, "-  token_env") {
		t.Fatalf("remove an entry %s", s)
	}
	if s, ok := call("config_set", `{"key":"chat_lang","value":"Spanish"}`); !ok || !strings.Contains(s, `+chat_lang = "Spanish"`) {
		t.Fatalf("settings %s", s)
	}
	if _, chat := orgs.Langs(); chat != "Spanish" {
		t.Fatalf("chat %s", chat)
	}
	// settings.toml's live parts take effect at once, as after Settings' Save
	if s, ok := call("config_set", `{"key":"editor.tree","value":333}`); !ok {
		t.Fatalf("editor %s", s)
	}
	if h.u.wsEd.Tree != 333 {
		t.Fatalf("editor not applied %+v", h.u.wsEd)
	}
	zset := zedSettings
	t.Cleanup(func() { zedSettings = zset })
	zp := filepath.Join(t.TempDir(), "zed.json")
	zedSettings = func() string { return zp }
	if _, ok := call("config_set", `{"key":"ide.zed","value":true}`); !ok || !h.u.zedOn.Load() {
		t.Fatal("zed not applied")
	}
	if s, ok := call("config_set", `{"key":"telegram.token","value":"123:abc"}`); ok {
		t.Fatalf("a bot token written %s", s)
	}
	if s, _ := call("config_set", `{"key":"folder","value":3}`); !strings.Contains(s, "not saved") {
		t.Fatalf("bad settings %s", s)
	}
	h.orgToml("Globex", "not toml =")
	if s, ok := call("config_read", `{"org":"Globex"}`); ok {
		t.Fatalf("broken %s", s)
	}
	if s := h.u.deskPreview(&claude.Request{Tool: "mcp__desk__config_set", Input: json.RawMessage(`{"org":"Globex","key":"x","value":1}`)}); !strings.HasPrefix(s, "It won't work") {
		t.Fatalf("preview broken %s", s)
	}
	if s := h.u.deskPreview(&claude.Request{Tool: "mcp__desk__config_set", Input: json.RawMessage(`{"org":"Nowhere","key":"x"}`)}); !strings.HasPrefix(s, "It won't work") {
		t.Fatalf("preview nowhere %s", s)
	}
	if s := h.u.deskPreview(&claude.Request{Tool: "mcp__desk__cards"}); s != "" {
		t.Fatalf("preview other %s", s)
	}
	if s := h.u.deskPreview(&claude.Request{Tool: "mcp__desk__config_set", Input: json.RawMessage(`{"key":"chat_lang","value":"Spanish"}`)}); !strings.HasSuffix(s, "(no change)") {
		t.Fatalf("preview same %s", s)
	}
	if s := h.u.deskAsk(&claude.Request{Tool: "mcp__desk__card_delete", Input: json.RawMessage(`{"key":"desk-3"}`)}); s != "Delete DESK-3 for good" {
		t.Fatalf("delete line %s", s)
	}
	if s := h.u.deskAsk(&claude.Request{Tool: "mcp__desk__config_set", Input: json.RawMessage(`{"key":"zoom"}`)}); s != "Change desk's settings.toml: zoom" {
		t.Fatalf("settings line %s", s)
	}
	if s := h.u.deskAsk(&claude.Request{Tool: "mcp__desk__cards"}); s != "" {
		t.Fatalf("other line %s", s)
	}
}

// TestSetIn: setIn's paths through tables, arrays of tables and plain lists.
func TestSetIn(t *testing.T) {
	raw := map[string]any{"l": []any{1, 2}, "t": []map[string]any{{"a": 1}}}
	for _, x := range []struct {
		path string
		v    any
		del  bool
		ok   bool
	}{
		{"l.2", 3, false, true},
		{"l.0", 9, false, true},
		{"l.3.x", 1, false, true}, // a list's new entry as a table
		{"l.3.y", 2, false, true},
		{"l.9", 1, false, false},
		{"l.x", 1, false, false},
		{"l.0.x", 1, false, false},
		{"t.0.a", nil, true, true},
		{"t.1.b", 2, false, true}, // a new table entry, then its key
		{"t.0", nil, true, true},
		{"t.1", nil, true, false},
		{"t.0.b.c", 1, false, false},
		{"n.0.k", "v", false, true}, // a new array of tables
		{"gone.deep", nil, true, true},
	} {
		_, err := setIn(raw, strings.Split(x.path, "."), x.v, x.del)
		if (err == nil) != x.ok {
			t.Errorf("%s: %v", x.path, err)
		}
	}
	if l := raw["l"].([]any); len(l) != 4 || l[0] != 9 || l[3].(map[string]any)["y"] != 2 {
		t.Fatalf("list %v", l)
	}
	if tb := raw["t"].([]map[string]any); len(tb) != 1 || tb[0]["b"] != 2 {
		t.Fatalf("tables %v", tb)
	}
	if raw["n"].([]map[string]any)[0]["k"] != "v" || raw["gone"] != nil {
		t.Fatalf("new %v", raw)
	}
	if v := tomlish([]any{1.5, map[string]any{"n": 2.0}}); v.([]any)[0] != 1.5 || v.([]any)[1].(map[string]any)["n"] != int64(2) {
		t.Fatalf("tomlish %v", v)
	}
	if v, ok := tomlish([]any{map[string]any{}, map[string]any{"n": 1.0}}).([]map[string]any); !ok || v[1]["n"] != int64(1) {
		t.Fatalf("tomlish tables %v", v)
	}
	if _, err := setIn(raw, []string{"t", "0"}, map[string]any{"z": 1}, false); err != nil || raw["t"].([]map[string]any)[0]["z"] != 1 {
		t.Fatalf("replace an entry: %v %v", err, raw["t"])
	}
	if !hasSecret("x", []any{map[string]any{"dsn": "d"}}) || hasSecret("token", "") || hasSecret("x", []map[string]any{{"token_env": "E"}}) {
		t.Fatal("hasSecret")
	}
	if m := masked([]any{map[string]any{"token": "t"}}).([]any)[0].(map[string]any); m["token"] != "(set, hidden)" {
		t.Fatalf("masked %v", m)
	}
}
