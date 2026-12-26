package ui

import (
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/tgbot"
)

// TestAdHocSession: Ctrl+Shift+N with two organizations asks through the
// palette; the session opens off the board, listed in Agent Sessions as
// "New session"; its Claude hears the user's words alone under the ad-hoc
// prompt, no worktree, and the first line names it; its turn's end moves
// it nowhere; Put it on the board makes it a card.
func TestAdHocSession(t *testing.T) {
	h := newHarness(t)
	h.orgToml("Acme", "[git]\nworktrees = true\n")
	h.send(press("N", key.ModShortcut|key.ModShift))
	if h.u.pal == nil || h.u.pal.scope != palAction || h.u.pal.q.Text() != "New session in " {
		t.Fatalf("palette %+v", h.u.pal)
	}
	h.palGo("New session in Acme", "act:session:Acme")
	id := strings.TrimPrefix(h.u.view, "sess:")
	c := h.u.b.Card(id)
	if c == nil || !c.AdHoc || c.Org != "Acme" {
		t.Fatalf("view %q card %+v", h.u.view, c)
	}
	for ci := range h.u.b.Columns {
		if slices.ContainsFunc(h.u.visible(ci), func(j int) bool { return h.u.b.Columns[ci].Cards[j].ID == id }) {
			t.Fatal("on the board")
		}
	}
	if h.u.count("") != 0 {
		t.Fatal("counted on the board")
	}
	listed := func(label string) bool {
		for _, s := range h.u.sections() {
			for _, it := range s.items {
				if it.view == "sess:"+id && it.label == c.Key()+" "+label {
					return true
				}
			}
		}
		return false
	}
	if !listed(adhocName) || !h.has(adhocName) {
		t.Fatal("not listed as a new session")
	}

	h.u.send(id, "why is the build slow?\nit takes ages")
	f := h.claudeOf(id)
	if f == nil || len(f.prompts) != 1 || f.prompts[0] != "why is the build slow?\nit takes ages" {
		t.Fatalf("prompts %v", f)
	}
	if !strings.HasPrefix(f.opts.System, claude.AdHoc("Acme")) || strings.Contains(f.opts.System, "DESK-STATUS") || f.opts.Dir != h.u.cardDir(c) || c.Worktree != "" {
		t.Fatalf("system %q dir %q worktree %q", f.opts.System, f.opts.Dir, c.Worktree)
	}
	if c = h.u.b.Card(id); c.Title != "why is the build slow?" || !listed(c.Title) {
		t.Fatalf("title %q", c.Title)
	}
	col, _ := h.u.b.Find(id)
	f.on(claude.Event{Kind: claude.KindResult, Text: "It caches nothing."})
	h.frame()
	if now, _ := h.u.b.Find(id); now != col || h.u.b.Card(id).Status != kanban.StatusWaiting {
		t.Fatalf("moved to %d, status %q", now, h.u.b.Card(id).Status)
	}
	if h.u.moveTo(id, "Done"); func() bool { now, _ := h.u.b.Find(id); return now != col }() {
		t.Fatal("an ad-hoc session moved columns")
	}
	h.u.b.Card(id).Status = kanban.StatusReview

	h.clickTop("pnBoard")
	c = h.u.b.Card(id)
	if col, _ := h.u.b.Find(id); c.AdHoc || col != h.u.b.Column("Review") || !strings.Contains(h.u.toast, "on the board") || h.u.count("") != 1 {
		t.Fatalf("on the board: %+v col %d toast %q", c, col, h.u.toast)
	}
	h.u.toBoard(id) // a card already: nothing
	h.u.toBoard("gone")
}

// TestAdHocStart: an organization in view or a lone one starts at once;
// on the board, an untitled one that never started goes to To do, a
// blocked one to Blocked, one at work to In progress.
func TestAdHocStart(t *testing.T) {
	h := newHarness(t)
	h.u.view = "org:Globex"
	h.u.startSession()
	a := h.u.b.Card(strings.TrimPrefix(h.u.view, "sess:"))
	if a == nil || a.Org != "Globex" || h.u.pal != nil {
		t.Fatalf("view %q pal %v", h.u.view, h.u.pal)
	}
	h.u.orgList = []string{"Acme"}
	h.u.view = ""
	h.u.startSession()
	b := h.u.b.Card(strings.TrimPrefix(h.u.view, "sess:"))
	if b == nil || b.Org != "Acme" {
		t.Fatalf("view %q", h.u.view)
	}
	b.Status = kanban.StatusBlocked
	h.u.view = ""
	h.u.startSession()
	w := h.u.b.Card(strings.TrimPrefix(h.u.view, "sess:"))
	w.Status = kanban.StatusWorking
	for id, want := range map[string]string{a.ID: "To do", b.ID: "Blocked", w.ID: "In progress"} {
		h.u.toBoard(id)
		if col, _ := h.u.b.Find(id); col != h.u.b.Column(want) || h.u.b.Card(id).Title != adhocName {
			t.Fatalf("%s: column %d, title %q", want, col, h.u.b.Card(id).Title)
		}
	}
	if cardTitle(&kanban.Card{Title: "x", AdHoc: true}) != "x" || adhocTitle("  \n") != "" {
		t.Fatal("titles")
	}
}

// TestAdHocFolder: the palette offers each organization's folders, and the
// session starts in the one picked.
func TestAdHocFolder(t *testing.T) {
	h := newHarness(t)
	h.u.openPalette()
	h.u.pal.scope = palAction
	h.palGo("New session in Acme / api", "act:session:Acme/api")
	c := h.u.b.Card(strings.TrimPrefix(h.u.view, "sess:"))
	if c == nil || c.Org != "Acme" || c.Dir != "api" || !strings.HasSuffix(h.u.cardDir(c), "api") {
		t.Fatalf("card %+v", c)
	}
}

// TestAdHocTelegram: /session with an organization and folder opens one
// and asks its question; without an organization, buttons ask which; a
// reply to its message goes to it; an unknown folder isn't read as one.
func TestAdHocTelegram(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "")
	got := h.ask(f, "/session acme/api why is the build slow?")
	var c *kanban.Card
	for i := range h.u.b.Columns[h.u.b.Column("In progress")].Cards {
		c = &h.u.b.Columns[h.u.b.Column("In progress")].Cards[i]
	}
	if c == nil || !c.AdHoc || c.Org != "Acme" || c.Dir != "api" || !strings.Contains(got, "**"+c.Key()+"** · an ad-hoc session in Acme · `api`") || !strings.Contains(got, "Asked.") {
		t.Fatalf("%s %+v", got, c)
	}
	if fk := h.claudeOf(c.ID); fk == nil || fk.prompts[0] != "why is the build slow?" {
		t.Fatal("not asked")
	}
	got = h.ask(f, "/session acme/nope what now")
	if !strings.Contains(got, "Which organization") {
		t.Fatalf("unknown folder: %s", got)
	}
	data := buttonData(t, f, "Globex")
	n := len(posted(f))
	h.u.phoneUpdate(tgbot.Update{Callback: &tgbot.Callback{ID: "cb", Data: data, From: tgbot.User{ID: 42}, Message: &tgbot.Message{ID: 78, Chat: tgbot.Chat{ID: 42, Type: "private"}}}})
	h.pumpUntil("opened", func() bool { return len(posted(f)) > n && strings.Contains(lastPosted(f), "in Globex") })
	if !strings.Contains(lastPosted(f), "Asked.") {
		t.Fatalf("%s", lastPosted(f))
	}
	h.u.orgList = []string{"Acme"}
	if got := h.ask(f, "/session"); !strings.Contains(got, "in Acme\n\nReply to this message with what to ask.") {
		t.Fatalf("lone org: %s", got)
	}
}
