package ui

import (
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/key"

	"github.com/lfdominguez/desk/internal/infra"
	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/keys"
)

// waitingHarness is a board with an infra workspace where ws waits; here
// records whether the last window asking had drawn the workspace.
func waitingHarness(t *testing.T, ws *[]infra.Wait) (h *harness, here *bool) {
	h, here = newHarness(t), new(bool)
	localServer(t, h.u.root, "Acme")
	h.u.infra = infra.New(h.u.root, func() {})
	h.u.infra.SetCards(infra.Cards{Is: cardKey.MatchString})
	t.Cleanup(h.u.infra.Close)
	old := infraWaiting
	t.Cleanup(func() { infraWaiting = old })
	infraWaiting = func(_ *infra.Workspace, on bool) []infra.Wait { *here = on; return *ws }
	return h, here
}

// TestWaitingCard: an infra approval shows over the board until it's
// answered, how many more wait too; a click goes to the card's session with
// its servers beside it, Chat only or not. Under a dialog it only tells.
func TestWaitingCard(t *testing.T) {
	var ws []infra.Wait
	h, here := waitingHarness(t, &ws)
	h.frame()
	if h.hasButton("waitOpen") {
		t.Fatal("nothing waits")
	}
	c := h.u.b.Add(h.u.b.Column("In progress"), kanban.Card{Title: "Check web", Org: "Acme"})
	id := c.ID
	h.u.noSplit[id] = true
	ws = []infra.Wait{{ID: 7, Org: "Acme", Card: c.Key(), Host: "web1", What: "Claude wants to run a command", Cmd: "systemctl restart nginx"}, {ID: 8, Org: "Acme", Host: "db1", What: "x", Cmd: "y"}}
	h.frame()
	for _, s := range []string{c.Key() + " · web1", "Claude wants to run a command", "systemctl restart nginx", "+1 more"} {
		if _, ok := h.shown(s); !ok {
			t.Errorf("%q isn't shown", s)
		}
	}
	h.u.openConfig("Acme")
	if h.hasButton("waitOpen") {
		t.Error("a click under a dialog would seem to do nothing")
	}
	if _, ok := h.shown("systemctl restart nginx"); !ok {
		t.Error("it stays over a dialog")
	}
	h.u.cfg = nil
	h.clickButton("waitOpen")
	h.frame()
	if h.u.view != "sess:"+id || h.u.noSplit[id] || !h.u.splitShown || !*here {
		t.Errorf("view %q, split %v", h.u.view, h.u.splitShown)
	}
	h.u.view = ""
	h.frame()
	if *here {
		t.Error("the board draws no servers")
	}
}

// TestWaitingOpensServers: what no card on the board waits for opens in the
// servers view; a question, of no organization, over any.
func TestWaitingOpensServers(t *testing.T) {
	ws := []infra.Wait{{ID: 7, Org: "Acme", Host: "Acme", What: "x", Cmd: "ls"}}
	h, here := waitingHarness(t, &ws)
	h.clickButton("waitOpen")
	h.frame()
	if h.u.view != "srv:Acme" || !*here {
		t.Errorf("view %q", h.u.view)
	}
	h.u.view, ws = "", []infra.Wait{{What: "Unlock acme-vault", Cmd: "Master password"}}
	h.clickButton("waitOpen")
	if h.u.infraOrg(h.u.view[len("srv:"):]) == nil {
		t.Errorf("question: view %q", h.u.view)
	}
}

// TestWaitingDetached: a detached window tells too; a click there on its own
// card's shows its session, on another's brings the main window to it, and
// the main window's click on a detached card's raises that window.
func TestWaitingDetached(t *testing.T) {
	var ws []infra.Wait
	h, _ := waitingHarness(t, &ws)
	win := fakeWindows(t)
	c := h.u.b.Add(h.u.b.Column("In progress"), kanban.Card{Title: "Check web", Org: "Acme"})
	id := c.ID
	mine, other := infra.Wait{ID: 7, Org: "Acme", Card: c.Key(), Host: "web1", What: "x", Cmd: "ls"}, infra.Wait{ID: 8, Org: "Acme", Host: "db1", What: "x", Cmd: "ls"}
	h.u.detach(id)
	d := h.u.detached[id]
	w := &dwin{h: h, d: d}
	ws = []infra.Wait{mine}
	w.frame()
	raised := win.raised
	d.p.view = "ws:" + id
	h.clickButton("waitOpen") // in the main window
	if d.p.view != "" || win.raised != raised+1 {
		t.Errorf("its window: view %q, raised %d", d.p.view, win.raised-raised)
	}
	h.u.inPane(&d.p, func() { h.u.openWaiting(other) })
	if h.u.mainPane.view != "srv:Acme" || win.raised != raised+2 || d.p.view != "" {
		t.Errorf("the main window: view %q, raised %d", h.u.mainPane.view, win.raised-raised)
	}
}

// TestSplitPaletteLeaves: a server picked in the infra palette beside a
// card's chat, which shows only the card's own tab, opens in the servers
// view; from a detached window, in the main one, and that window keeps the
// chat alone.
func TestSplitPaletteLeaves(t *testing.T) {
	var ws []infra.Wait
	h, _ := waitingHarness(t, &ws)
	win := fakeWindows(t)
	c := h.u.b.Add(h.u.b.Column("In progress"), kanban.Card{Title: "Check web", Org: "Acme"})
	id := c.ID
	h.u.cardInfra[id] = "Acme"
	h.u.openSession(id)
	h.frame()
	pick := func(r *input.Router, frame func()) { // the palette's first server or group
		r.Queue(key.Event{Name: "K", Modifiers: keys.Mod, State: key.Press})
		frame()
		frame()
		r.Queue(key.EditEvent{Text: "› web"})
		h.pumpUntil("the palette's servers", func() bool {
			frame()
			hosts, orgs := false, false
			for _, n := range r.AppendSemantics(nil) {
				hosts = hosts || n.Desc.Label == "open ssh tab"
				orgs = orgs || n.Desc.Label == "Orgs" // listed until the query is in
			}
			return hosts && !orgs
		})
		frame()
		r.Queue(key.Event{Name: key.NameReturn, State: key.Press})
		frame()
		frame()
	}
	pick(&h.r, h.frame)
	if h.u.view != "srv:Acme" {
		t.Fatalf("view %q", h.u.view)
	}
	h.u.detach(id)
	d := h.u.detached[id]
	h.u.mainPane.view, d.p.focused = "", true
	w := &dwin{h: h, d: d}
	w.frame()
	raised := win.raised
	pick(&w.r, w.frame)
	if h.u.mainPane.view != "srv:Acme" || !h.u.noSplit[id] || win.raised != raised+1 {
		t.Errorf("main view %q, chat only %v, raised %d", h.u.mainPane.view, h.u.noSplit[id], win.raised-raised)
	}
}
