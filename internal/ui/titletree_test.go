package ui

import (
	"testing"
	"time"

	"github.com/lfdominguez/desk/internal/kanban"
)

// TestTitleTree: a session's header says the work at hand, and a click shows
// the card's titles, newest first, each over its work; another hides them.
// The editor and the archive's preview show the tree too; a card never named
// has none.
func TestTitleTree(t *testing.T) {
	h := newHarness(t)
	plain := h.u.b.Add(0, kanban.Card{Title: "plain", Org: "Acme"}).ID
	id := h.u.b.Add(0, kanban.Card{Title: "Release pipeline", Org: "Acme"}).ID
	c := h.u.b.Card(id)
	c.Titles = []kanban.Title{{Text: "Billing exports", At: time.Now(), Topics: []kanban.Topic{{Text: "Pick the region"}, {Text: "Add tests"}}}, {Text: "Release pipeline"}}
	h.u.openPanel(plain)
	if h.hasButton("pnTitles" + plain) {
		t.Error("a card without a history has the chip")
	}
	h.u.openPanel(id)
	h.frame()
	if _, ok := h.shown("Title history"); !ok {
		t.Error("no topic yet: the chip still names the history")
	}
	c.Entitle("Release pipeline", "Sign the MSI", time.Now())
	h.frame()
	if _, ok := h.shown("Now: Sign the MSI"); !ok {
		t.Error("the header doesn't say the work at hand")
	}
	tree := func() bool {
		t.Helper()
		last := -1
		for _, s := range []string{"Sign the MSI", "Billing exports", "Add tests", "Pick the region"} {
			l, ok := h.exact(s)
			if !ok {
				return false
			}
			if l.at.Min.Y <= last {
				t.Errorf("%q is out of order", s)
			}
			last = l.at.Min.Y
		}
		return true
	}
	if tree() {
		t.Error("the tree shows before it's asked for")
	}
	h.clickButton("pnTitles" + id)
	h.frame()
	if !tree() {
		t.Error("the chip doesn't show the tree")
	}
	h.clickButton("pnTitles" + id)
	h.frame()
	if tree() {
		t.Error("a second click doesn't hide it")
	}
	h.u.panel = ""
	h.u.open(id)
	h.frame()
	if !tree() {
		t.Error("the editor doesn't show it")
	}
	h.u.edit = nil
	h.u.b.ArchiveCard(id)
	h.u.view = viewArchive
	h.u.arch.cur = id
	h.frame()
	if !tree() {
		t.Error("the archive's preview doesn't show it")
	}
	if s := h.u.b.Card(id).Topic(); s != "Sign the MSI" {
		t.Errorf("archived: %q", s)
	}
}
