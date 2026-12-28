package infra

import (
	"cmp"
	"fmt"
	"slices"
)

// What waits on the user in the workspace, for desk to say over any view
// (ui's waiting.go): the sheets show only over the tab that asks.

// Wait is an approval a tab's Claude waits on, or a question of desk's
// own (a password, a code).
type Wait struct {
	ID              int    // the approval's number; 0 a question, which shows over any org's workspace
	Org, Card, Host string // Host: the server, or the tab's name without one
	What, Cmd       string // "Claude wants to run a command", and which (a file change's file)
	tab             *Tab
}

// waitingIn is every tab's approvals, and first the question waiting (model
// goroutine).
func waitingIn(m *model) []Wait {
	var out []Wait
	if len(m.asks) > 0 {
		v := askFor(m.asks[0].title)
		out = append(out, Wait{What: v.title, Cmd: cmp.Or(v.sub, v.caption)})
	}
	for _, t := range m.tabs {
		for _, a := range t.pending {
			ga := guiApprovalOf(t, a)
			what, _, _, _, _ := approvalText(ga)
			out = append(out, Wait{ID: a.id, Org: t.org, Card: t.card, Host: cmp.Or(ga.Host, t.name), What: what, Cmd: cmp.Or(a.file, a.cmd), tab: t})
		}
	}
	return out
}

// approvalUp says whether the approval sheet's approval is of a tab on screen.
func (u *ui) approvalUp() bool {
	a := u.st.Approval
	return a != nil && a.Org == u.org && (u.onlyCard == "" || u.tab() != nil)
}

// Waiting is what waits on the user. here: the window asking has just drawn
// the workspace (Layout), so without what its sheet shows: a question, or
// the approvals of the sheet's tab. UI goroutine.
func (w *Workspace) Waiting(here bool) []Wait {
	u := w.u
	if !here {
		return u.d.state.Load().Waiting
	}
	return slices.DeleteFunc(slices.Clone(u.st.Waiting), func(x Wait) bool {
		return x.ID == 0 || u.approvalUp() && x.tab == u.st.Approval.key
	})
}

// OnWaiting calls f, on a goroutine of its own, each time what waits
// changes, once Waiting says so. Call at start.
func (w *Workspace) OnWaiting(f func()) {
	w.u.d.act(func(*model) { w.u.d.onWaiting = f })
}

// tellWaiting calls onWaiting when the published snapshot's Waiting changed
// (model goroutine).
func (d *driver) tellWaiting() {
	sig := ""
	for _, x := range d.state.Load().Waiting {
		sig += fmt.Sprintf("%d %q %q|", x.ID, x.What, x.Cmd)
	}
	if sig != d.waitSig && d.onWaiting != nil {
		d.waitSig = sig
		go d.onWaiting()
	}
}

// OpenWaiting makes the tab waiting on approval id the active one; nothing
// when it's gone. Its sheet takes the keyboard, also when it was up before
// the user went elsewhere. UI goroutine.
func (w *Workspace) OpenWaiting(id int) {
	if !w.u.editing { // an edit under way is kept
		w.u.sheetSig = ""
	}
	w.u.d.act(func(m *model) {
		for _, t := range m.tabs {
			if slices.ContainsFunc(t.pending, func(a *approval) bool { return a.id == id }) {
				m.focus, m.group = t, ""
			}
		}
	})
}
