package infra

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/lfdominguez/desk/internal/claude"
	deskorgs "github.com/lfdominguez/desk/internal/orgs"
	"github.com/lfdominguez/desk/internal/testwait"
)

// TestFreeRein: a command that says it reads and looks like it runs at once;
// under free rein one that hides a removal doesn't, and the prompt says how
// it works.
func TestFreeRein(t *testing.T) {
	off, on := &orgConfig{}, &orgConfig{Approvals: deskorgs.Approvals{FreeRein: true}}
	if runWhy(off, "write", "apt install nginx") == "" || keysWhy(off, "write") == "" || freeReinPrompt(off) != "" || freeReinPrompt(nil) != "" {
		t.Fatal("off: writes run unasked, or a prompt")
	}
	if runWhy(off, "read", "terraform destroy") != "" {
		t.Error("off: the word list is free rein's")
	}
	for cmd, look := range map[string]bool{
		"kubectl get pods -A":        false,
		"ls > /dev/null":             false,
		"terraform destroy":          true,
		"aws s3 rm s3://bucket/key":  true,
		"helm uninstall web":         true,
		"psql -c 'DROP TABLE users'": true,
		"echo x > /etc/hosts":        true,
	} {
		if got := runWhy(on, "read", cmd); (got != "") != look {
			t.Errorf("%q: %q, want a look: %v", cmd, got, look)
		}
	}
	for cmd, want := range map[string]string{"ls >/dev/null": "", "ls > a": "overwrites a", "iptables -F": "may remove or stop something: iptables -F"} {
		if got := critical(cmd); got != want {
			t.Errorf("%q: %q", cmd, got)
		}
	}
	if runWhy(on, "critical", "ls") == "" || keysWhy(on, "critical") == "" || keysWhy(on, "write") != "" || keysWhy(off, "read") != "" {
		t.Error("critical taken at face value, or keys asked under free rein")
	}
	if p := freeReinPrompt(on); !strings.Contains(p, "FREE REIN") || !strings.Contains(p, `"critical"`) {
		t.Errorf("prompt %q", p)
	}
}

// fakeJudge makes judgeCmd answer v (or err) and record what it was given.
func fakeJudge(t *testing.T, v claude.Verdict, err error) *[]string {
	var got []string
	old := judgeCmd
	judgeCmd = func(_ context.Context, _, cmd, ctx string) (claude.Verdict, error) {
		got = append(got, cmd, ctx)
		return v, err
	}
	t.Cleanup(func() { judgeCmd = old })
	return &got
}

// approvals answers each approval that reaches the user with no and records it.
func approvals(t *testing.T) *[]*approval {
	var seen []*approval
	old := dispatch
	dispatch = func(m tea.Msg) {
		if a, ok := m.(approvalMsg); ok {
			seen = append(seen, a.a)
			a.a.done <- approvalResult{}
		}
	}
	t.Cleanup(func() { dispatch = old })
	return &seen
}

// TestFreeReinGate: Haiku reads what isn't plainly a read before anyone is
// asked: harmless runs, told in the audit log; a change, or no answer, asks
// the user with why. Denied patterns, keys and other organizations skip it.
func TestFreeReinGate(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	seen := approvals(t)
	term, _ := fakeTermA(t, "ops")
	term.blocks = []Block{{Cmd: "kubectl run dbg", ByClaude: true}, {Cmd: "the user's own"}}
	o := &orgConfig{Instructions: "Never touch db1."}
	o.Approvals.FreeRein, o.Approvals.Deny = true, []string{"reboot*"}
	tab := &Tab{org: "Acme", orgCfg: o, panes: []*Pane{{id: 1, name: "ops", term: term}, {id: 2, name: "none"}}}

	got := fakeJudge(t, claude.Verdict{Verdict: "run", Reason: "its own pod"}, nil)
	if cmd, note, denied := tab.gate("kubectl delete pod dbg", "clean up", "a write", false, 1); denied != nil || cmd != "kubectl delete pod dbg" || note != "" || len(*seen) != 0 {
		t.Fatalf("harmless: %q %q %v, asked %d", cmd, note, denied, len(*seen))
	}
	if c := (*got)[1]; !strings.Contains(c, "Never touch db1.") || !strings.Contains(c, "clean up") || !strings.Contains(c, "on ops (exit 0): kubectl run dbg") || strings.Contains(c, "user's own") {
		t.Errorf("Haiku was told %q", c)
	}
	if e := auditSince("Acme", time.Now().Add(-time.Hour)); len(e) != 1 || e[0].By != "haiku" || e[0].Verdict != "approved" || e[0].Host != "ops" {
		t.Errorf("audit %+v", e)
	}
	if tab.gate("reboot now", "", "a write", false, 1); len(*got) != 2 || len(*seen) != 1 {
		t.Error("a denied pattern always asks the user, never Haiku")
	}
	if tab.gate("y<enter>", "", "critical keys", true, 1); len(*got) != 2 || len(*seen) != 2 {
		t.Error("keys aren't Haiku's")
	}
	for _, tc := range []struct {
		v           claude.Verdict
		err         error
		why, review string
	}{
		{claude.Verdict{Verdict: "ask", Reason: "restarts nginx"}, nil, "Haiku: restarts nginx", "restarts nginx"},
		{claude.Verdict{}, nil, "Haiku: it may remove or change something", "it may remove or change something"},
		{claude.Verdict{Verdict: "run"}, errors.New("no login\nmore"), "Haiku couldn't check it: no login", ""},
	} {
		fakeJudge(t, tc.v, tc.err)
		n := len(*seen)
		if _, _, denied := tab.gate("x", "", "a write", false, 1); denied == nil || len(*seen) != n+1 {
			t.Fatalf("%+v: not asked", tc)
		}
		if a := (*seen)[n]; a.why != tc.why || a.review != tc.review {
			t.Errorf("why %q review %q, want %q %q", a.why, a.review, tc.why, tc.review)
		}
	}
	o.Approvals.FreeRein = false
	got = fakeJudge(t, claude.Verdict{Verdict: "run"}, nil)
	if _, _, denied := tab.gate("x", "", "a write", false, 1); denied == nil || len(*got) != 0 {
		t.Error("without free rein the user is asked")
	}
}

// TestFreeReinClassifier: what Claude Code's classifier blocks goes to Haiku
// first too: harmless runs with nobody asked, a change waits for the user.
func TestFreeReinClassifier(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	msgs := make(chan tea.Msg, 4)
	old, note := dispatch, desktopNotify
	var notes []string
	dispatch = func(m tea.Msg) { msgs <- m }
	desktopNotify = func(title, _ string) { notes = append(notes, title) }
	t.Cleanup(func() { dispatch, desktopNotify = old, note })
	o := &orgConfig{}
	o.Approvals.FreeRein, o.Approvals.Deny = true, []string{"reboot*"}
	tab := &Tab{name: "ops", org: "Acme", orgCfg: o}
	first := &approval{cmd: "first", done: make(chan approvalResult, 1)}
	tab.pending = []*approval{first}
	m := &model{tabs: []*Tab{{}, tab}}
	block := func(cmd string) {
		var b blockedCall
		b.ToolName, b.ToolInput.Command = "mcp__desk__run", cmd
		m.update(claudeMsg{tab: tab, blocked: []blockedCall{b}})
	}
	judged := func() judgedMsg {
		t.Helper()
		select {
		case x := <-msgs:
			return x.(judgedMsg)
		case <-time.After(testwait.Long):
			t.Fatal("Haiku wasn't asked")
		}
		return judgedMsg{}
	}
	fakeJudge(t, claude.Verdict{Verdict: "run"}, nil)
	block("cat x")
	if len(tab.pending) != 1 {
		t.Fatal("asked before Haiku read it")
	}
	j := judged()
	cmd := m.judged(j)
	if cmd == nil || len(tab.pending) != 1 || tab.pending[0] != first || len(first.done) != 0 || len(notes) != 0 {
		t.Fatalf("harmless: %d pending, notes %q", len(tab.pending), notes)
	}
	if f := cmd().(followUpMsg); !strings.Contains(f.text, "Haiku approved it") { // no pane is open
		t.Errorf("Claude hears %q", f.text)
	}
	if e := tab.chat[len(tab.chat)-1]; e.text != "✓ let go by Haiku: cat x" || !e.quiet {
		t.Errorf("chat %+v", e)
	}
	if e := auditSince("Acme", time.Now().Add(-time.Hour)); len(e) != 1 || e[0].By != "haiku" {
		t.Errorf("logged once: %+v", e)
	}
	fakeJudge(t, claude.Verdict{Verdict: "ask", Reason: "drops data"}, nil)
	block("rm x")
	if m.update(judged()); len(tab.pending) != 2 || tab.pending[1].why != "Haiku: drops data" || len(notes) != 1 {
		t.Errorf("a change waits: %d pending, notes %q", len(tab.pending), notes)
	}
	if block("reboot"); len(tab.pending) != 3 {
		t.Error("a denied pattern waits for the user at once")
	}
	m.tabs = slices.Delete(m.tabs, 1, 2)
	if m.judged(j) != nil || len(tab.pending) != 3 {
		t.Error("a closed tab's command goes nowhere")
	}
}
