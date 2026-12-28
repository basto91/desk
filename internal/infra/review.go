package infra

import (
	"cmp"
	"context"
	"fmt"
	"github.com/lfdominguez/desk/internal/nowin"
	"os"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/lfdominguez/desk/internal/claude"
)

// reviewAfter is how long a command waits for the user before Haiku looks at
// it, in an organization with [approvals] review on.
const reviewAfter = time.Minute

// reviewing marks an approval Haiku is looking at (approval.review).
const reviewing = "…"

// reviewCmd asks Haiku about cmd, run from dir under its account (a var tests
// replace).
var reviewCmd = func(ctx context.Context, dir, cmd, context string) (claude.Review, error) {
	out, err := askHaiku(ctx, dir, claude.ReviewArgs(cmd, context))
	if r, perr := claude.ParseReview(out); perr == nil {
		return r, nil
	} else if err == nil {
		err = perr
	}
	return claude.Review{}, err
}

// askHaiku runs claude with args from dir under its account and gives what it
// printed.
func askHaiku(ctx context.Context, dir string, args []string) ([]byte, error) {
	c, err := claudeCmd(dir, args...)
	if err != nil {
		return nil, err
	}
	cc := nowin.CommandContext(ctx, c.Path, c.Args[1:]...) // the same, ended by ctx
	env := c.Env
	if env == nil { // nil inherits; set, it must carry the rest itself
		env = os.Environ()
	}
	// a command's words need no project's instructions (CLAUDE.md)
	cc.Dir, cc.Env = dir, append(env, "CLAUDE_CODE_DISABLE_CLAUDE_MDS=1")
	return cc.Output()
}

// reviews says o lets Haiku approve commands left waiting, and Ctrl+C go
// unasked.
func (o *orgConfig) reviews() bool { return o != nil && o.Approvals.Review }

// onlyCtrlC says keys is Ctrl+C and nothing else (once or more): what stops a
// program, never what a program acts on.
func onlyCtrlC(keys string) bool {
	evs, err := parseKeys(keys)
	want, _ := parseKeys("<ctrl-c>")
	return err == nil && len(evs) > 0 && !slices.ContainsFunc(evs, func(e uv.KeyPressEvent) bool { return e != want[0] })
}

// reviewMsg is Haiku's read of a waiting command (r, or err when it couldn't).
type reviewMsg struct {
	tab *Tab
	a   *approval
	cmd string // what it read: the user may edit a meanwhile
	r   claude.Review
	err error
}

// reviews starts Haiku on each command that has waited for the user past
// reviewAfter in an organization with [approvals] review on: once each, and
// only commands (keys, secrets and files always wait). Model goroutine.
func (m *model) reviews(now time.Time) []tea.Cmd {
	var cmds []tea.Cmd
	for _, t := range m.tabs {
		if !t.orgCfg.reviews() {
			continue
		}
		for _, a := range t.pending {
			if a.review != "" || a.keys || a.fixed() || a.editing || now.Sub(a.since) < reviewAfter {
				continue
			}
			a.review = reviewing
			t, a, cmd, ctx := t, a, a.cmd, t.reviewContext(a)
			cmds = append(cmds, func() tea.Msg {
				c, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				defer cancel()
				r, err := reviewCmd(c, t.dir, cmd, ctx)
				return reviewMsg{tab: t, a: a, cmd: cmd, r: r, err: err}
			})
		}
	}
	return cmds
}

// reviewContext is what Haiku is told besides the command: where it runs,
// why the infra Claude wants it, and the organization's own rules.
func (t *Tab) reviewContext(a *approval) string {
	var b strings.Builder
	host := t.paneName(a.pane)
	fmt.Fprintf(&b, "Organization: %s\nServer: %s", t.org, host)
	for _, n := range t.hosts {
		if n.host == host && n.desc != "" {
			b.WriteString(" (" + n.desc + ")")
		}
	}
	b.WriteString("\n")
	if a.reason != "" {
		b.WriteString("Why the assistant wants it: " + a.reason + "\n")
	}
	if a.why != "" {
		b.WriteString("Why desk asks the human: " + a.why + "\n")
	}
	if len(a.explain) > 0 {
		b.WriteString("The assistant's own breakdown of it (check it, don't trust it):\n")
		for _, s := range a.explain {
			b.WriteString("- " + s.Part + ": " + s.Does + "\n")
		}
	}
	if t.orgCfg != nil && t.orgCfg.Instructions != "" {
		b.WriteString("The organization's rules for its servers:\n" + t.orgCfg.Instructions + "\n")
	}
	return b.String()
}

// reviewed takes Haiku's read: a safe command still waiting, as Haiku read
// it, is approved in the user's place; otherwise it keeps waiting, and the
// user and the card's Claude hear why. Model goroutine.
func (m *model) reviewed(msg reviewMsg) tea.Cmd {
	t, a := msg.tab, msg.a
	i := slices.Index(t.pending, a)
	if i < 0 {
		return nil // the user answered first
	}
	if a.editing || a.cmd != msg.cmd { // the user changed it meanwhile: what Haiku read is gone
		a.review = ""
		return nil
	}
	why := msg.r.Reason
	if msg.err != nil {
		why = "Haiku couldn't check it: " + firstLine(msg.err.Error(), 200)
	}
	if msg.err == nil && msg.r.Safe() {
		a.review = why
		t.pending = append([]*approval{a}, slices.Delete(t.pending, i, i+1)...) // answer takes the first
		return m.answerAs(t, keyOf("y"), "haiku")
	}
	a.review = cmp.Or(why, "Haiku wouldn't say it's safe")
	t.chat = append(t.chat, &chatEntry{who: "note", text: "⏳ waiting for you: Haiku won't run it unasked. " + a.review})
	text := fmt.Sprintf("(desk) The infra command `%s` on %s has waited over a minute for the user, and Haiku won't approve it in their place (%s). "+
		"It waits for a human: don't try it another way meanwhile.", msg.cmd, t.paneName(a.pane), a.review)
	if t.card != "" {
		hub.Lock()
		c := cards
		hub.Unlock()
		if c.Tell != nil {
			go c.Tell(t.card, text) // onBoard waits for the window's goroutine: never from the model's
		}
	}
	if a.blocked { // its tool call already returned: the infra Claude can hear it now
		return func() tea.Msg { return followUpMsg{t, text} }
	}
	return nil
}
