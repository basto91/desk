package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/kanban"
)

// TestRetitle: a turn's end asks Haiku with the card's request and latest
// messages, and its title lands on the card; one the user wrote stays.
func TestRetitle(t *testing.T) {
	h := newHarness(t)
	defer func(f func(context.Context, string, string, string, string, ...string) (claude.Naming, error)) {
		nameCard = f
	}(nameCard)
	asked := make(chan string, 4)
	reply, fail := claude.Naming{Title: "Login", Topic: "Fix the login redirect"}, error(nil)
	nameCard = func(_ context.Context, _, _, _, about string, _ ...string) (claude.Naming, error) {
		asked <- about
		return reply, fail
	}
	c := h.u.b.Add(h.u.b.Column("In progress"), kanban.Card{Title: "login", Notes: "the login loops", Org: "Acme"})
	id := c.ID
	h.u.say(id, "you", "please look")
	h.u.say(id, "tool", "ls")
	h.u.titleSoon(id) // a newer rest replaces this one: one ask
	h.u.onEvent(id, 0, claude.Event{Kind: claude.KindResult})
	h.pumped(func() bool { return h.u.b.Card(id).Topic() == "Fix the login redirect" })
	if c := h.u.b.Card(id); c.Title != "Login" || len(c.Titles) != 1 || len(c.Titles[0].Topics) != 1 {
		t.Fatalf("title %q, history %+v", c.Title, c.Titles)
	}
	if a := <-asked; !strings.Contains(a, "Current title: login") || !strings.Contains(a, "the login loops") || !strings.Contains(a, "you: please look") || strings.Contains(a, "titles so far") || strings.Contains(a, "tool") {
		t.Fatalf("Haiku read %q", a)
	}
	rested := func() {
		t.Helper()
		h.u.onEvent(id, 0, claude.Event{Kind: claude.KindResult})
		h.pumped(func() bool { return len(h.u.titleWait) == 0 && !h.u.titling[id] })
	}
	if rested(); len(asked) != 0 {
		t.Fatal("asked again about the same conversation")
	}

	h.u.say(id, "claude", "found it")
	fail = errors.New("limit") // a failed ask keeps the title, and asks at the next rest
	rested()
	<-asked
	if h.u.b.Card(id).Title != "Login" {
		t.Fatalf("after a failure %q", h.u.b.Card(id).Title)
	}
	fail = nil
	if rested(); len(asked) != 1 {
		t.Fatal("a failed ask should be asked again")
	}
	if a := <-asked; !strings.Contains(a, "titles so far, oldest first, each with its pieces of work:\n- Login\n  - Fix the login redirect\n") {
		t.Fatalf("Haiku doesn't read the history: %q", a)
	}

	h.u.say(id, "you", "more")
	h.u.b.Card(id).Status = kanban.StatusWorking // at work: not now
	h.u.retitle(id)
	h.u.b.Card(id).Status = ""
	h.u.b.Card(id).Desk = true
	h.u.retitle(id)
	h.u.b.Card(id).Desk = false
	if h.u.titling[id] || len(asked) != 0 {
		t.Fatal("a card at work or the Desk agent's should not be asked about")
	}

	mine := h.u.b.Card(id)
	mine.Title, mine.Named = "My title", true // the user's: it stays, the work goes on under it
	reply = claude.Naming{Title: "Sessions", Topic: "Expire old sessions"}
	rested()
	if c := h.u.b.Card(id); c.Title != "My title" || len(c.Titles) != 2 || c.Titles[1].Text != "My title" || c.Topic() != "Expire old sessions" {
		t.Fatalf("the user's title: %q, history %+v", c.Title, c.Titles)
	}
}

// TestRenameNames: changing a card's title in its editor makes it the user's.
func TestRenameNames(t *testing.T) {
	h := newHarness(t)
	c := h.u.b.Add(h.u.b.Column("Backlog"), kanban.Card{Title: "old", Org: "Acme"})
	h.u.open(c.ID)
	h.u.edit.title.SetText("mine")
	h.u.commit()
	if c := h.u.b.Card(c.ID); !c.Named || c.Title != "mine" {
		t.Fatalf("%+v", c)
	}
}

// TestTitleTextNew: Haiku reads the request, without notes the first message,
// and only what was said since it last named the card; nothing new is no
// text, and a conversation shorter than what it read is another one.
func TestTitleTextNew(t *testing.T) {
	h := newHarness(t)
	id := h.u.b.Add(0, kanban.Card{Title: "x", AdHoc: true}).ID
	c := h.u.b.Card(id)
	if s, n := h.u.titleText(c); s != "" || n != 0 {
		t.Fatalf("nothing said: %q %d", s, n)
	}
	long := strings.Repeat("a", askedAgain) + "tail"
	h.u.say(id, "you", long)
	for range titleMsgs {
		h.u.say(id, "claude", "old")
	}
	s, n := h.u.titleText(c)
	if !strings.Contains(s, "What was asked:\n"+long+"\n") || strings.Count(s, "claude: old") != titleMsgs || n != titleMsgs+1 {
		t.Fatalf("first: %d %q", n, s)
	}
	c.TitleRead = n
	if s, _ := h.u.titleText(c); s != "" {
		t.Fatalf("nothing new: %q", s)
	}
	h.u.say(id, "you", "new")
	if s, n := h.u.titleText(c); strings.Contains(s, "old") || strings.Contains(s, "tail") || !strings.Contains(s, "conversation:\nyou: new\n") || n != titleMsgs+2 {
		t.Fatalf("since: %d %q", n, s)
	}
	c.TitleRead = 99
	if s, _ := h.u.titleText(c); !strings.Contains(s, "claude: old") {
		t.Fatalf("another conversation: %q", s)
	}
}
