package ui

import (
	"os/exec"
	"slices"
	"testing"

	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/term"
)

// TestRemoteControl: the terminal header's Remote restarts the card's
// Claude Code with --remote-control, and again without it.
func TestRemoteControl(t *testing.T) {
	h := newHarness(t)
	var args []string
	replace(t, &startTerm, func(cmd *exec.Cmd, w, ht int, notify func()) (*term.Term, error) {
		args = cmd.Args
		return term.Start(prog("cat"), w, ht, notify)
	})
	t.Cleanup(func() {
		for id := range h.u.terms {
			h.u.closeTerm(id)
		}
	})
	c := h.u.b.Add(0, kanban.Card{Title: "Fix login", Org: "Acme"})
	h.u.remoteControl("gone")
	h.u.terminal(c.ID)
	if slices.Contains(args, "--remote-control") {
		t.Fatalf("on by itself: %q", args)
	}
	for _, on := range []bool{true, false} {
		was := h.u.terms[c.ID]
		h.clickButton("termRemote")
		i := slices.Index(args, "--remote-control")
		if h.u.b.Card(c.ID).Remote != on || i >= 0 != on || h.u.terms[c.ID] == was {
			t.Fatalf("on %v: card %v, args %q", on, h.u.b.Card(c.ID).Remote, args)
		}
		if on && args[i+1] != c.Key()+" Fix login" {
			t.Errorf("named %q", args[i+1])
		}
		if h.has("Remote · on") != on {
			t.Errorf("on %v: the header doesn't show it", on)
		}
	}
}
