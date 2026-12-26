package infra

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/testwait"
)

// reviewTab is a tab of an org with [approvals] review on (unless off) and
// one command waiting since 'since'.
func reviewTab(t *testing.T, on bool, since time.Time) (*model, *Tab, *approval) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	o := &orgConfig{Instructions: "Never touch db1."}
	o.Approvals.Review = on
	tab := &Tab{org: "Acme", orgCfg: o, hosts: []node{{host: "web1", desc: "frontend"}},
		panes: []*Pane{{id: 1, name: "web1"}}}
	a := &approval{cmd: "df -h", reason: "disk space", why: "a write", pane: 1, since: since, done: make(chan approvalResult, 1),
		explain: []step{{"df -h", "free space per mount"}}}
	tab.pending = []*approval{a}
	return &model{tabs: []*Tab{tab}}, tab, a
}

// fakeReview makes reviewCmd answer r (or err) and record what it was given.
func fakeReview(t *testing.T, r claude.Review, err error) *[]string {
	var got []string
	old := reviewCmd
	reviewCmd = func(_ context.Context, _, cmd, ctx string) (claude.Review, error) {
		got = append(got, cmd, ctx)
		return r, err
	}
	t.Cleanup(func() { reviewCmd = old })
	return &got
}

// TestReviewWaitsAMinute: nothing is reviewed before reviewAfter, nor with
// the option off, nor keys, secrets or files; a command past it is, once.
func TestReviewWaitsAMinute(t *testing.T) {
	now := time.Now()
	m, _, a := reviewTab(t, true, now.Add(-reviewAfter+time.Second))
	if len(m.reviews(now)) != 0 || a.review != "" {
		t.Fatal("reviewed before a minute")
	}
	m, _, _ = reviewTab(t, false, now.Add(-2*reviewAfter))
	if len(m.reviews(now)) != 0 {
		t.Fatal("reviewed with the option off")
	}
	for _, other := range []*approval{{keys: true}, {secret: true}, {file: "web1:/etc/x"}, {editing: true}} {
		m, tab, _ := reviewTab(t, true, now.Add(-2*reviewAfter))
		other.since = now.Add(-2 * reviewAfter)
		tab.pending = []*approval{other}
		if len(m.reviews(now)) != 0 {
			t.Errorf("reviewed %+v", other)
		}
	}
	m, _, a = reviewTab(t, true, now.Add(-reviewAfter))
	if len(m.reviews(now)) != 1 || a.review != reviewing || len(m.reviews(now)) != 0 {
		t.Fatal("a command past a minute is reviewed once")
	}
}

// TestReviewApproves: a command Haiku reads as safe is approved in the
// user's place; Claude hears so, the audit says haiku, the chat shows nothing.
func TestReviewApproves(t *testing.T) {
	now := time.Now()
	m, tab, a := reviewTab(t, true, now.Add(-2*reviewAfter))
	got := fakeReview(t, claude.Review{Understood: true, Reason: "shows disk usage"}, nil)
	cmds := m.reviews(now)
	if len(cmds) != 1 {
		t.Fatal("no review")
	}
	msg := cmds[0]().(reviewMsg)
	ctx := (*got)[1]
	if (*got)[0] != "df -h" || !strings.Contains(ctx, "web1 (frontend)") || !strings.Contains(ctx, "disk space") ||
		!strings.Contains(ctx, "Never touch db1.") || !strings.Contains(ctx, "Organization: Acme") ||
		!strings.Contains(ctx, "- df -h: free space per mount") {
		t.Errorf("Haiku was told: %q", *got)
	}
	m.update(msg) // the model loop takes it
	res := <-a.done
	if !res.ok || res.cmd != "df -h" || !strings.Contains(res.note, "Haiku") || !strings.Contains(res.note, "shows disk usage") || len(tab.pending) != 0 {
		t.Errorf("approved: %+v, %d pending", res, len(tab.pending))
	}
	if e := tab.chat[len(tab.chat)-1]; !e.quiet || e.text != "✓ approved by Haiku: df -h" {
		t.Errorf("chat: %+v", e)
	}
	entries := auditSince("Acme", now.Add(-time.Hour))
	if len(entries) != 1 || entries[0].By != "haiku" || entries[0].Verdict != "approved" {
		t.Errorf("audit: %+v", entries)
	}
}

// TestReviewRefuses: an unsafe or unread command keeps waiting; the user
// sees why, the card's Claude is told, and it isn't reviewed again.
func TestReviewRefuses(t *testing.T) {
	told := make(chan string, 4)
	hub.Lock()
	old := cards
	cards = Cards{Is: func(string) bool { return true }, Tell: func(key, text string) error { told <- key + ": " + text; return nil }}
	hub.Unlock()
	t.Cleanup(func() { hub.Lock(); cards = old; hub.Unlock() })
	for _, tc := range []struct {
		r    claude.Review
		err  error
		want string
	}{
		{claude.Review{Understood: true, Services: true, Reason: "restarts nginx"}, nil, "restarts nginx"},
		{claude.Review{Understood: true, Files: true}, nil, "Haiku wouldn't say it's safe"},
		{claude.Review{Reason: "runs an unknown script"}, nil, "runs an unknown script"},
		{claude.Review{}, errors.New("no login\nmore"), "Haiku couldn't check it: no login"},
	} {
		now := time.Now()
		m, tab, a := reviewTab(t, true, now.Add(-2*reviewAfter))
		tab.card = "DESK-7"
		fakeReview(t, tc.r, tc.err)
		if cmd := m.reviewed(m.reviews(now)[0]().(reviewMsg)); cmd != nil {
			t.Error("a call still waiting can't be told: no follow-up")
		}
		if len(tab.pending) != 1 || a.review != tc.want || len(a.done) != 0 {
			t.Errorf("%v: still waits, review %q", tc.r, a.review)
		}
		if e := tab.chat[len(tab.chat)-1]; e.quiet || !strings.Contains(e.text, "waiting for you") || !strings.Contains(e.text, tc.want) {
			t.Errorf("chat: %+v", e)
		}
		select {
		case s := <-told:
			if !strings.HasPrefix(s, "DESK-7: ") || !strings.Contains(s, "`df -h`") || !strings.Contains(s, tc.want) || !strings.Contains(s, "waits for a human") {
				t.Errorf("card told: %q", s)
			}
		case <-time.After(testwait.Long):
			t.Fatal("the card wasn't told")
		}
		if len(m.reviews(now)) != 0 {
			t.Error("reviewed twice")
		}
	}
}

// TestReviewBlockedFollowsUp: a command the classifier blocked has no call
// waiting, so the infra Claude hears a refusal at once.
func TestReviewBlockedFollowsUp(t *testing.T) {
	now := time.Now()
	m, tab, a := reviewTab(t, true, now.Add(-2*reviewAfter))
	a.blocked = true
	fakeReview(t, claude.Review{Understood: true, Services: true, Reason: "restarts nginx"}, nil)
	cmd := m.reviewed(m.reviews(now)[0]().(reviewMsg))
	if cmd == nil {
		t.Fatal("no follow-up")
	}
	if f, ok := cmd().(followUpMsg); !ok || f.tab != tab || !strings.Contains(f.text, "restarts nginx") {
		t.Errorf("follow-up: %+v", f)
	}
}

// TestReviewStale: an answer the user gave first, or an edit made while
// Haiku read, leaves Haiku's read unused; an edit is reviewed again.
func TestReviewStale(t *testing.T) {
	now := time.Now()
	m, tab, a := reviewTab(t, true, now.Add(-2*reviewAfter))
	fakeReview(t, claude.Review{Understood: true}, nil)
	msg := m.reviews(now)[0]().(reviewMsg)
	tab.pending = nil
	if m.reviewed(msg) != nil || len(a.done) != 0 {
		t.Error("answered first: nothing more")
	}
	tab.pending = []*approval{a}
	a.cmd = "df -h /var"
	if m.reviewed(msg); len(a.done) != 0 || a.review != "" {
		t.Errorf("edited: not approved, reviewed again (%q)", a.review)
	}
	if len(m.reviews(now)) != 1 {
		t.Error("the edit is reviewed")
	}
}

// TestReviewCmd: Haiku runs as claude with ReviewArgs in the tab's folder,
// without CLAUDE.md, and its JSON is read; a failure says why.
func TestReviewCmd(t *testing.T) {
	noUnix(t)
	dir, _ := filepath.EvalSymlinks(t.TempDir()) // sh's $PWD may be the real path: macOS's /var is /private/var
	out := `{"structured_output":{"understood":true,"changes_existing_files":false,"changes_services":false,"reason":"lists files"}}`
	var args []string
	ClaudeCmd = func(a ...string) *exec.Cmd {
		args = a
		return exec.Command("sh", "-c", `[ "$CLAUDE_CODE_DISABLE_CLAUDE_MDS" = 1 ] && [ "$PWD" = "`+dir+`" ] && printf '%s' '`+out+`'`)
	}
	defer func() { ClaudeCmd = nil }()
	r, err := reviewCmd(context.Background(), dir, "ls", "Server: web1")
	if err != nil || !r.Safe() || r.Reason != "lists files" || !slices.Equal(args, claude.ReviewArgs("ls", "Server: web1")) {
		t.Errorf("%+v %v %q", r, err, args)
	}
	ClaudeCmd = func(a ...string) *exec.Cmd { return exec.Command("sh", "-c", "exit 3") }
	if _, err := reviewCmd(context.Background(), dir, "ls", ""); err == nil || !strings.Contains(err.Error(), "exit status 3") {
		t.Errorf("a failed run: %v", err)
	}
	ClaudeCmd = func(a ...string) *exec.Cmd { return exec.Command("sh", "-c", "printf '{}'") }
	if _, err := reviewCmd(context.Background(), dir, "ls", ""); err == nil || err.Error() != "Haiku said nothing" {
		t.Errorf("no answer: %v", err)
	}
	ClaudeCmd = nil
	t.Setenv("PATH", "")
	t.Setenv("HOME", t.TempDir())
	if _, err := reviewCmd(context.Background(), dir, "ls", ""); err == nil || !strings.Contains(err.Error(), "claude not found") {
		t.Errorf("no claude: %v", err)
	}
}

// TestGateCtrlC: with review on, Ctrl+C alone goes unasked; anything else
// with it, or the option off, asks.
func TestGateCtrlC(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	o := &orgConfig{}
	tab := &Tab{org: "CtrlOrg", orgCfg: o}
	var seen []*approval
	approverA(t, &seen, func(a *approval) approvalResult { return approvalResult{ok: true, cmd: a.cmd} })
	if tab.gate("<ctrl-c>", "", "a write", true, 1); len(seen) != 1 {
		t.Fatal("off: Ctrl+C asks")
	}
	o.Approvals.Review = true
	for _, k := range []string{"<ctrl-c>", "<ctrl-c><ctrl-c>"} {
		if _, _, denied := tab.gate(k, "", "a write", true, 1); denied != nil || len(seen) != 1 {
			t.Errorf("%q asked", k)
		}
	}
	for _, k := range []string{"<ctrl-c>y<enter>", "q", "<ctrl-d>", "", "<nope"} {
		n := len(seen)
		if tab.gate(k, "", "a write", true, 1); len(seen) != n+1 {
			t.Errorf("%q went unasked", k)
		}
	}
	if tab.gate("<ctrl-c>", "", "a write", false, 1); len(seen) != 7 {
		t.Error("a command named <ctrl-c> isn't keys")
	}
}
