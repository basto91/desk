package infra

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Desk Control's view of the infra workspace (ui's remote_infra.go): each
// tab's state, its panes' commands and the approvals it waits on, handed
// over whenever they change; and the calls that answer or edit an
// approval, write to an organization's Claude and open a pane on a server.

// TabStatus is one infra tab as Desk Control shows it.
type TabStatus struct {
	Org, Card, Name string
	State           string   // approval, working, your turn, idle
	Last            string   // its Claude's last reply
	Tools           []string // its Claude's tool calls since the user's last message, as the chat words them
	Panes           []PaneStatus
	Pending         []Approval     // oldest first
	Answered        map[int]string // the last approvals decided: approved, always, denied, "approved by Haiku"
}

// PaneStatus is one of a tab's terminals.
type PaneStatus struct {
	Name, Addr, Status string        // Status: Term.Status, "running …", "idle prompt"…
	Started            time.Time     // when the command running now started (zero: none)
	Lost               bool          // its link dropped (Term.Lost)
	Ran                []Ran         // its last commands, oldest first
	Screen             func() string `json:"-"` // its visible text now; any goroutine
	Picture            func() []byte `json:"-"` // its screen now as a PNG; any goroutine
	Stop               func()        `json:"-"` // Ctrl+C to what runs; any goroutine
	Redial             func()        `json:"-"` // connect it again; any goroutine
}

// Ran is a finished command of a pane.
type Ran struct {
	N        int // its block's number in the pane
	Cmd      string
	Exit     int
	Dur      time.Duration
	Tail     string // its output's last lines
	ByClaude bool
}

// ranKeep is how many of a pane's commands a status carries.
const ranKeep = 10

// Approval is a command or a change a tab's Claude waits on.
type Approval struct {
	ID                       int
	Host, Cmd, Reason, Title string // Title: a file change's or a servers edit's (Cmd is then its diff)
	File                     string // the file Cmd's diff changes ("host:path"), "" none
	Fixed                    bool   // approve or deny only: no always, no edit
	Keys                     bool   // keys to send, not a command line
	Context                  string // where it runs and why, as Haiku's review reads it
}

// answer is an approval decided (Tab.answered).
type answer struct {
	id      int
	verdict string
}

// decided keeps approval id's verdict for Desk Control, the last few only.
func (t *Tab) decided(id int, verdict string) {
	t.answered = append(t.answered, answer{id, verdict})
	if len(t.answered) > 10 {
		t.answered = t.answered[1:]
	}
}

// approvalSeq numbers approvals (model goroutine).
var approvalSeq int

// await adds a to t's approvals with a number of its own (model goroutine).
func (t *Tab) await(a *approval) {
	approvalSeq++
	a.id, a.since = approvalSeq, time.Now()
	t.pending = append(t.pending, a)
}

// OnStatus calls f, on a goroutine of its own, with every tab's status each
// time it changes. Call before any change matters (at start).
func (w *Workspace) OnStatus(f func([]TabStatus)) {
	w.u.d.act(func(m *model) { w.u.d.onStatus = f; w.u.d.statusSig = "" })
}

// statuses is every tab's status (model goroutine).
func (d *driver) statuses(m *model) []TabStatus {
	var out []TabStatus
	for _, t := range m.tabs {
		s := TabStatus{Org: t.org, Card: t.card, Name: t.name, State: tabState(t), Answered: map[int]string{}}
		for i := len(t.chat) - 1; i >= 0; i-- {
			if t.chat[i].who == "claude" && s.Last == "" {
				s.Last = t.chat[i].text
			}
			if t.chat[i].who == "you" {
				break
			}
			if t.chat[i].who == "tool" {
				s.Tools = append([]string{t.chat[i].text}, s.Tools...)
			}
		}
		for i := len(t.chat) - 1; s.Last == "" && i >= 0; i-- { // a reply from before the user's last message
			if t.chat[i].who == "claude" {
				s.Last = t.chat[i].text
			}
		}
		for _, a := range t.answered {
			s.Answered[a.id] = a.verdict
		}
		t.mu.Lock()
		panes := slices.Clone(t.panes)
		t.mu.Unlock()
		for _, p := range panes {
			term, t, p := p.term, t, p
			ps := PaneStatus{Name: p.name, Addr: p.addr, Status: term.Status(), Started: term.Since(), Lost: term.Lost(),
				Screen: func() string { return term.Screen().Text }, Picture: term.PNG,
				Stop: func() { term.SendKeys("<ctrl-c>") },
				Redial: func() {
					d.act(func(m *model) {
						// a link desk got back meanwhile stays: a redial would end its shell
						if slices.Contains(t.panes, p) && !p.closed && (p.term.Lost() || !p.term.Connected()) {
							m.redialPane(t, p)
						}
					})
				}}
			bs := term.Blocks()
			for _, b := range bs[max(0, len(bs)-ranKeep):] {
				ps.Ran = append(ps.Ran, Ran{N: b.N, Cmd: b.Cmd, Exit: b.Exit, Dur: b.Dur, Tail: tailLines(b.Output, 15, 3000), ByClaude: b.ByClaude})
			}
			s.Panes = append(s.Panes, ps)
		}
		for _, a := range t.pending {
			s.Pending = append(s.Pending, Approval{ID: a.id, Host: t.paneName(a.pane), Cmd: a.cmd, Reason: a.reason, Title: a.title, File: a.file,
				Fixed: a.fixed(), Keys: a.keys, Context: t.reviewContext(a)})
		}
		out = append(out, s)
	}
	return out
}

// tellStatus hands the statuses to onStatus when they changed (model
// goroutine).
func (d *driver) tellStatus(m *model) {
	if d.onStatus == nil {
		return
	}
	ss := d.statuses(m)
	var b strings.Builder
	for _, s := range ss {
		fmt.Fprintf(&b, "%s|%s|%s|%s|%s|%d|%d|", s.Org, s.Card, s.Name, s.State, s.Last, len(s.Tools), len(s.Answered))
		for _, p := range s.Panes {
			n := 0
			if len(p.Ran) > 0 {
				n = p.Ran[len(p.Ran)-1].N
			}
			fmt.Fprintf(&b, "%s|%s|%t|%d|", p.Name, p.Status, p.Lost, n)
		}
		for _, a := range s.Pending {
			fmt.Fprintf(&b, "%d %q|", a.ID, a.Cmd)
		}
		b.WriteString("\n")
	}
	if b.String() == d.statusSig {
		return
	}
	d.statusSig = b.String()
	go d.onStatus(ss)
}

// Answer decides approval id wherever it waits: verdict "y" approve, "a"
// always (approve when Fixed), "n" deny. Any goroutine; what happened shows
// in the next status.
func (w *Workspace) Answer(id int, verdict string) {
	d := w.u.d
	d.act(func(m *model) {
		for _, t := range m.tabs {
			i := slices.IndexFunc(t.pending, func(a *approval) bool { return a.id == id })
			if i < 0 {
				continue
			}
			a := t.pending[i]
			if verdict == "a" && a.fixed() {
				verdict = "y"
			}
			a.editing = false
			t.pending = append([]*approval{a}, slices.Delete(t.pending, i, i+1)...) // answer takes the first
			d.run(m.answer(t, keyOf(verdict)))
			return
		}
	})
}

// Edit makes approval id's command cmd, as the approval box's Edit and
// enter do: it still waits for an answer. A file's diff or a secret can't
// be edited. Any goroutine.
func (w *Workspace) Edit(id int, cmd string) {
	w.u.d.act(func(m *model) {
		for _, t := range m.tabs {
			for _, a := range t.pending {
				if a.id == id && !a.fixed() && cmd != "" {
					a.cmd, a.editing, a.review = cmd, false, ""
				}
			}
		}
	})
}

// orgTab is org's own infra tab, opened when it has none (the window stays
// where it is); nil when desk has no such organization. Model goroutine.
func (m *model) orgTab(org string) *Tab {
	for _, t := range m.tabs {
		if t.orgOnly && t.org == org && t.card == "" {
			return t
		}
	}
	i := slices.IndexFunc(m.tree, func(n node) bool { return n.depth == 0 && n.org == org })
	if i < 0 {
		return nil
	}
	was := m.focus
	m.openOrg(m.tree[i], "")
	t := m.focus
	m.focus = was
	return t
}

// hasOrg says desk has organization org (any goroutine).
func (w *Workspace) hasOrg(org string) bool {
	return slices.ContainsFunc(w.u.d.state.Load().Tree, func(n guiNode) bool { return n.Depth == 0 && n.Org == org })
}

// Say gives text to org's own infra Claude as the user's, opening its
// session if it has none (the window stays where it is); queued while it
// works. Any goroutine; false when desk has no such organization.
func (w *Workspace) Say(org, text string) bool {
	if !w.hasOrg(org) {
		return false
	}
	w.u.d.act(func(m *model) {
		t := m.orgTab(org)
		if t == nil {
			return
		}
		if t.busy {
			t.asked = append(t.asked, text)
			t.chat = append(t.chat, &chatEntry{who: "note", text: "queued: " + text})
			return
		}
		if err := m.send(t, text, &chatEntry{who: "you", text: text}); err != nil {
			t.chat = append(t.chat, &chatEntry{who: "error", text: err.Error()})
		}
	})
	return true
}

// Connect opens a pane on org's server host ("group/name" or a name) in
// the organization's own infra tab, the window staying where it is. Any
// goroutine; false when desk has no such organization.
func (w *Workspace) Connect(org, host string) bool {
	if !w.hasOrg(org) {
		return false
	}
	w.u.d.act(func(m *model) {
		t := m.orgTab(org)
		if t == nil {
			return
		}
		if n, err := t.findHost(host); err == nil {
			m.addPane(t, n, false)
		} else {
			t.chat = append(t.chat, &chatEntry{who: "error", text: err.Error()})
		}
	})
	return true
}
