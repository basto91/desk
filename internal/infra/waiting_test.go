package infra

import (
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/lfdominguez/desk/internal/keys"
	"github.com/lfdominguez/desk/internal/testwait"
)

// cardTabs is Acme's own tab, two cards' and Globex's own.
func cardTabs() []guiTab {
	tabs := append(gmTabs("Acme", 3), gmTabs("Globex", 1)...)
	tabs[1].Card, tabs[2].Card = "DESK-1", "DESK-2"
	return tabs
}

// TestLayoutCard: beside a card's chat only the card's own tab shows, and it
// is kept active; closed, nothing of the org's others shows or takes the
// keys. Layout shows them all again.
func TestLayoutCard(t *testing.T) {
	h := newGM(t)
	u, w := h.u, &Workspace{u: h.u}
	st := h.set(&guiState{Tabs: cardTabs(), Active: 0})
	st.Approval = &guiApproval{Tab: "Acme", Cmd: "ls", Org: "Acme", key: st.Tabs[0].Key}
	m := &model{tabs: tabsA(4), group: "g"}
	card := func() {
		h.draw(func(gtx layout.Context) { w.LayoutCard(gtx, "Acme", "DESK-2") })
	}
	card()
	if ts := u.orgTabs(); len(ts) != 1 || ts[0] != 2 || u.tab() != nil || u.sheetSig != "" {
		t.Fatalf("tabs %v, tab %v, sheet %q", ts, u.tab(), u.sheetSig)
	}
	h.runActs(m)
	if m.active() != 2 || m.group != "" {
		t.Fatalf("the card's tab isn't active: %d", m.active())
	}
	st.Active = 2
	card()
	if u.tab() == nil || len(h.acts()) != 0 {
		t.Error("its tab active: nothing more to do")
	}
	st.Tabs, st.Active = st.Tabs[:2], 1 // closed: another card's tab took the focus
	pane := key.Event{Name: "W", Modifiers: keys.Mod, State: key.Press}
	card()
	if u.tab() != nil || len(u.orgTabs()) != 0 || u.shortcut(pane) || len(h.acts()) != 0 {
		t.Error("the keys act on a tab that isn't on screen")
	}
	if !u.shortcut(key.Event{Name: "K", Modifiers: keys.Mod, State: key.Press}) {
		t.Error("the palette opens there too")
	}
	u.pal = false
	h.draw(func(gtx layout.Context) { w.Layout(gtx, "Acme") })
	if len(u.orgTabs()) != 2 || u.tab() == nil {
		t.Error("the servers view shows every tab")
	}
}

// TestLeftCard: picking another session, server or group in the palette
// beside a card's chat asks to leave it, once; the card's own tab and the
// actions don't, nor does any pick in the servers view.
func TestLeftCard(t *testing.T) {
	h := newGM(t)
	u, w := h.u, &Workspace{u: h.u}
	h.set(&guiState{Tabs: cardTabs(), Pal: []guiPal{{Kind: "sessions", Tab: 2}, {Kind: "sessions", Tab: 1}, {Kind: "hosts"}, {Kind: "orgs"}, {Kind: "groups"}, {Kind: "actions"}}})
	u.org = "Acme"
	for i, want := range []bool{false, true, true, true, true, false} {
		u.onlyCard = "DESK-2"
		u.pick(i, 6)
		if got := w.LeftCard(); got != want || w.LeftCard() {
			t.Errorf("item %d: left %v", i, got)
		}
		u.onlyCard = ""
		u.pick(i, 6)
		if w.LeftCard() {
			t.Errorf("item %d: left the servers view", i)
		}
	}
}

// TestWaiting: every tab's approvals and desk's own question are listed,
// without what the sheet on screen shows; a change is told once, after the
// snapshot has it; OpenWaiting goes to the approval's tab.
func TestWaiting(t *testing.T) {
	stateC(t)
	h := newGM(t)
	w := &Workspace{u: h.u}
	own := &Tab{org: "Acme", name: "Acme", orgOnly: true}
	card := &Tab{org: "Acme", name: "Acme · DESK-3", card: "DESK-3", orgOnly: true}
	m := &model{tabs: []*Tab{own, card}, focus: own, group: "g"}
	told := make(chan int, 8)
	w.OnWaiting(func() { told <- len(w.Waiting(false)) })
	drain(h.d, m)
	hears := func(n int) {
		t.Helper()
		select {
		case got := <-told:
			if got != n {
				t.Fatalf("told of %d, want %d", got, n)
			}
		case <-time.After(testwait.Long):
			t.Fatal("not told")
		}
	}
	emit := func() { h.d.dirty = true; h.d.emit(m); h.u.st = h.d.state.Load() }
	emit()
	own.await(&approval{cmd: "df -h", done: make(chan approvalResult, 1)})
	card.await(&approval{cmd: "+a", file: "web1:/etc/x", title: "Claude wants to edit a file", done: make(chan approvalResult, 1)})
	emit()
	hears(2)
	emit()
	if len(told) != 0 {
		t.Error("told again of the same")
	}
	ws := w.Waiting(false)
	if a := ws[0]; a.ID != own.pending[0].id || a.Org != "Acme" || a.Card != "" || a.Host != "Acme" || a.What != "Claude wants to run a command" || a.Cmd != "df -h" {
		t.Errorf("the org's: %+v", a)
	}
	if a := ws[1]; a.Card != "DESK-3" || a.What != "Claude wants to edit a file" || a.Cmd != "web1:/etc/x" {
		t.Errorf("the card's: %+v", a)
	}
	h.u.org = "Acme"
	if ws := w.Waiting(true); len(ws) != 1 || ws[0].Card != "DESK-3" {
		t.Errorf("the sheet shows the org's: %+v", ws)
	}
	h.u.org = "Globex"
	if ws := w.Waiting(true); len(ws) != 2 {
		t.Errorf("no sheet over Globex: %+v", ws)
	}
	w.OpenWaiting(999)
	drain(h.d, m)
	if m.focus != own || m.group != "g" {
		t.Error("one that's gone moves nothing")
	}
	h.u.sheetSig, h.u.editing = "approval", true
	if w.OpenWaiting(999); h.u.sheetSig == "" {
		t.Error("the edit under way is lost")
	}
	h.u.editing = false
	w.OpenWaiting(card.pending[0].id)
	if h.u.sheetSig != "" {
		t.Error("the sheet doesn't take the keyboard back")
	}
	drain(h.d, m)
	if m.focus != card || m.group != "" {
		t.Error("not at the card's tab")
	}
	m.asks = append(m.asks, &question{title: "Master password · acme-vault"})
	emit()
	hears(3)
	if q := w.Waiting(false)[0]; q.ID != 0 || q.What != "Unlock acme-vault" || q.Cmd != "Master password" {
		t.Errorf("question %+v", q)
	}
	h.u.org = "Acme"
	if ws := w.Waiting(true); len(ws) != 1 || ws[0].ID == 0 { // over any org's workspace
		t.Errorf("the question is on screen: %+v", ws)
	}
}
