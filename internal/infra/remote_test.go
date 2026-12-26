package infra

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/lfdominguez/desk/internal/testwait"
	"time"
)

// drain runs the actions queued for the model on m.
func drain(d *driver, m *model) {
	for len(d.in) > 0 {
		if f, ok := (<-d.in).(func(*model)); ok {
			f(m)
		}
	}
}

// TestRemoteStatus: OnStatus hears each change once, with every tab's
// state, Claude's last reply, panes and numbered approvals; Answer decides
// any tab's approval by number (always becomes approve when it's fixed);
// Say writes to an organization's Claude, queued while it works, opening
// its session if needed without moving the window.
func TestRemoteStatus(t *testing.T) {
	stateC(t)
	h := newGM(t)
	w := &Workspace{u: h.u}
	got := make(chan []TabStatus, 8)
	w.OnStatus(func(ss []TabStatus) { got <- ss })
	term, _ := fakeTermA(t, "web1")
	busy := &Tab{org: "Acme", name: "Acme", orgOnly: true, busy: true, term: term, panes: []*Pane{{id: 1, term: term, name: "web1"}},
		chat: []*chatEntry{{who: "claude", text: "checking"}, {who: "you", text: "go"}}}
	other := &Tab{org: "Globex", name: "Globex · DESK-3", card: "DESK-3"}
	m := &model{tabs: []*Tab{busy, other}}
	drain(h.d, m)
	other.await(&approval{cmd: "rm -rf /tmp/x", reason: "clean", done: make(chan approvalResult, 1)})
	other.await(&approval{cmd: "--- a\n+++ b", file: "/etc/x", title: "Edit /etc/x", done: make(chan approvalResult, 1)})
	h.d.tellStatus(m)
	h.d.tellStatus(m) // the same: not told again
	var ss []TabStatus
	select {
	case ss = <-got:
	case <-time.After(testwait.Long):
		t.Fatal("not told")
	}
	if len(ss) != 2 || ss[0].State != "working" || ss[0].Last != "checking" || len(ss[0].Panes) != 1 || ss[0].Panes[0].Name != "web1" ||
		ss[1].State != "approval" || len(ss[1].Pending) != 2 || ss[1].Pending[0].Cmd != "rm -rf /tmp/x" || ss[1].Pending[1].Title != "Edit /etc/x" || !ss[1].Pending[1].Fixed {
		t.Fatalf("status %+v", ss)
	}
	if ss[0].Panes[0].Screen == nil {
		t.Fatal("no screen")
	}
	ss[0].Panes[0].Screen()
	if p := ss[0].Panes[0].Picture(); !bytes.HasPrefix(p, []byte("\x89PNG")) {
		t.Fatalf("picture %q", p[:min(8, len(p))])
	}
	select {
	case <-got:
		t.Fatal("told twice")
	default:
	}

	fixed, rm := other.pending[1], other.pending[0]
	w.Answer(fixed.id, "a") // the second first: always on a diff is approve
	drain(h.d, m)
	if r := <-fixed.done; !r.ok || len(other.pending) != 1 || other.pending[0] != rm {
		t.Fatalf("fixed: %+v, left %v", r, other.pending)
	}
	w.Answer(rm.id, "n")
	w.Answer(999, "y") // gone: nothing
	drain(h.d, m)
	if r := <-rm.done; r.ok || len(other.pending) != 0 {
		t.Fatalf("denied: %+v", r)
	}

	h.d.state.Store(&guiState{Tree: []guiNode{{Depth: 0, Org: "Acme"}, {Depth: 0, Org: "Globex"}}})
	if w.Say("Initech", "hi") {
		t.Fatal("no such org")
	}
	if !w.Say("Acme", "restart nginx") {
		t.Fatal("Acme refused")
	}
	drain(h.d, m)
	if len(busy.asked) != 1 || busy.asked[0] != "restart nginx" {
		t.Fatalf("queued %v", busy.asked)
	}
	t.Setenv("PATH", t.TempDir()) // no claude: the send fails, in its chat
	m.tree = []node{{depth: 0, org: "Globex", label: "Globex", dir: t.TempDir()}}
	m.focus = busy
	w.Say("Globex", "uptime?")
	drain(h.d, m)
	if len(m.tabs) != 3 || m.focus != busy || m.tabs[2].org != "Globex" || len(m.tabs[2].chat) == 0 {
		t.Fatalf("opened %d tabs, focus %v", len(m.tabs), m.focus)
	}
	if e := m.tabs[2].chat[len(m.tabs[2].chat)-1]; e.who != "error" && !strings.Contains(e.text, "uptime?") {
		t.Fatalf("chat %+v", e)
	}
	h.d.state.Store(&guiState{Tree: []guiNode{{Depth: 0, Org: "Initech"}}})
	m.tree = nil
	w.Say("Initech", "x") // its node gone from the model meanwhile: nothing
	drain(h.d, m)
	if len(m.tabs) != 3 {
		t.Fatalf("%d tabs", len(m.tabs))
	}
	if other.answered[0] != (answer{fixed.id, "approved"}) || other.answered[1] != (answer{rm.id, "denied"}) {
		t.Fatalf("answered %v", other.answered)
	}
}

// TestRemoteStatusTurn: a status carries this turn's tool lines, the
// approvals decided, each pane's last commands, when its command started
// and whether its link dropped; Stop sends Ctrl+C and Redial leaves a live
// link alone. Edit changes a command's approval, never a diff's.
func TestRemoteStatusTurn(t *testing.T) {
	stateC(t)
	h := newGM(t)
	w := &Workspace{u: h.u}
	term, _ := fakeTermA(t, "web1")
	term.up = true
	for i := range 12 {
		term.blocks = append(term.blocks, Block{N: i + 1, Cmd: fmt.Sprint("echo ", i), Output: "a\nb\n", Exit: i % 2, ByClaude: true})
	}
	p := &Pane{id: 1, term: term, name: "web1"}
	tab := &Tab{org: "Acme", name: "Acme", orgOnly: true, panes: []*Pane{p},
		chat: []*chatEntry{{who: "tool", text: "old"}, {who: "you", text: "go"}, {who: "tool", text: "pane 1 · df -h"}, {who: "claude", text: "done"}}}
	for i := range 12 {
		tab.decided(i, "approved")
	}
	m := &model{tabs: []*Tab{tab}}
	ss := h.d.statuses(m)
	s := ss[0]
	if s.Last != "done" || strings.Join(s.Tools, "|") != "pane 1 · df -h" || len(s.Answered) != 10 || s.Answered[11] != "approved" || s.Answered[0] != "" {
		t.Fatalf("status %+v", s)
	}
	ps := s.Panes[0]
	if len(ps.Ran) != ranKeep || ps.Ran[0].N != 3 || ps.Ran[9].Cmd != "echo 11" || ps.Ran[9].Tail != "a\nb" || !ps.Started.IsZero() || ps.Lost {
		t.Fatalf("pane %+v", ps)
	}
	term.c, term.cAt = &pos{}, time.Now()
	if !h.d.statuses(m)[0].Panes[0].Started.Equal(term.cAt) {
		t.Fatal("no start")
	}
	keys := make(chan []byte, 1)
	go func() { buf := make([]byte, 8); n, _ := term.emu.Read(buf); keys <- buf[:n] }() // what the emulator sends its program
	ps.Stop()
	if k := <-keys; string(k) != "\x03" {
		t.Fatalf("Ctrl+C: %q", k)
	}
	ps.Redial()
	drain(h.d, m)
	if p.term != term {
		t.Fatal("a live link redialed")
	}

	tab.await(&approval{cmd: "rm -rf /tmp/x", done: make(chan approvalResult, 1)})
	tab.await(&approval{cmd: "--- a", file: "/etc/x", title: "Edit /etc/x", done: make(chan approvalResult, 1)})
	w.Edit(tab.pending[0].id, "rm -rf /tmp/x/cache")
	w.Edit(tab.pending[1].id, "rm -rf /")
	drain(h.d, m)
	if tab.pending[0].cmd != "rm -rf /tmp/x/cache" || tab.pending[1].cmd != "--- a" {
		t.Fatalf("edited %q %q", tab.pending[0].cmd, tab.pending[1].cmd)
	}
	if a := h.d.statuses(m)[0].Pending[0]; a.Cmd != "rm -rf /tmp/x/cache" || !strings.Contains(a.Context, "Organization: Acme") {
		t.Fatalf("approval %+v", a)
	}
}

// TestRemoteConnect: Connect opens a pane on an organization's server in
// its own tab without moving the window; an unknown server is said in its
// chat, an unknown organization refused.
func TestRemoteConnect(t *testing.T) {
	stateC(t)
	h := newGM(t)
	w := &Workspace{u: h.u}
	HostCmd = func(string) *exec.Cmd { return exec.Command("bash", "-c", "printf 'web1$ '; sleep 30") }
	t.Cleanup(func() { HostCmd = nil })
	dir := t.TempDir()
	m := &model{}
	closePanesC(t, m)
	tab := m.newTab("Acme", "g", dir, "Acme")
	tab.orgOnly, tab.hosts = true, []node{{host: "web1", dir: dir, label: "web1", group: "g"}}
	other := m.newTab("Globex", "g", dir, "Globex")
	m.focus = other
	h.d.state.Store(&guiState{Tree: []guiNode{{Depth: 0, Org: "Acme"}}})
	if w.Connect("Initech", "web1") {
		t.Fatal("no such org")
	}
	if !w.Connect("Acme", "web1") || !w.Connect("Acme", "web9") {
		t.Fatal("Acme refused")
	}
	drain(h.d, m)
	if len(tab.panes) != 1 || tab.panes[0].name != "web1" || m.focus != other {
		t.Fatalf("panes %d, focus %v", len(tab.panes), m.focus)
	}
	if e := tab.chat[len(tab.chat)-1]; e.who != "error" || !strings.Contains(e.text, "web9") {
		t.Fatalf("chat %+v", e)
	}
}
