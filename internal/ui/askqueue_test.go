package ui

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/kanban"
)

// askCard starts a card's session on a fake Claude and returns them, with
// ask sending one of its permission requests.
func askCard(t *testing.T) (*harness, string, *fakeClaude, func(req, tool, line string)) {
	h := newHarness(t)
	fake := &fakeClaude{}
	startClaude = func(o claude.Options, on func(claude.Event)) (session, error) {
		fake.opts, fake.on = o, on
		return fake, nil
	}
	c := h.u.b.Add(0, kanban.Card{Title: "Explore", Org: "Acme"})
	h.u.send(c.ID, "start")
	ask := func(req, tool, line string) {
		h.u.onEvent(c.ID, 0, claude.Event{Kind: claude.KindAsk, Ask: &claude.Request{ID: req, Tool: tool, Line: line, Input: []byte(`{}`)}})
	}
	return h, c.ID, fake, ask
}

// TestAskQueueParallel: a request that comes while another is shown waits
// for it instead of replacing it; answering one shows the next, and every
// one gets its answer.
func TestAskQueueParallel(t *testing.T) {
	h, id, fake, ask := askCard(t)
	ask("r1", "Bash", "Bash git status")
	ask("r2", "Bash", "Bash git log")
	if a := h.u.asks[id]; a == nil || a.r.ID != "r1" || len(h.u.askQ[id]) != 1 || h.u.b.Card(id).Note != "Wants to run Bash git status: allow or deny" {
		t.Fatalf("shown %+v, queued %d, note %q", h.u.asks[id], len(h.u.askQ[id]), h.u.b.Card(id).Note)
	}
	h.u.answerAsk(id, true)
	c := h.u.b.Card(id)
	if a := h.u.asks[id]; a == nil || a.r.ID != "r2" || c.Status != kanban.StatusWaiting || c.Note != "Wants to run Bash git log: allow or deny" {
		t.Fatalf("next %+v, card %s %q", h.u.asks[id], c.Status, c.Note)
	}
	h.u.answerAsk(id, false)
	if want := []string{"r1 allow {}", "r2 deny The user denied it."}; !slices.Equal(fake.replies, want) {
		t.Fatalf("replies %q, want %q", fake.replies, want)
	}
	if h.u.asks[id] != nil || h.u.askQ[id] != nil || h.u.b.Card(id).Status != kanban.StatusWorking {
		t.Fatalf("left %+v %v, status %s", h.u.asks[id], h.u.askQ[id], h.u.b.Card(id).Status)
	}
}

// TestAskQueueAllowEvery: Allow every lets the waiting requests of that
// tool through and shows the first of another.
func TestAskQueueAllowEvery(t *testing.T) {
	h, id, fake, ask := askCard(t)
	ask("r1", "Bash", "Bash ls")
	ask("r2", "Bash", "Bash pwd")
	ask("r3", "Write", "Write notes.md")
	h.u.allowAll(id)
	if want := []string{"r1 allow {}", "r2 allow {}"}; !slices.Equal(fake.replies, want) {
		t.Fatalf("replies %q, want %q", fake.replies, want)
	}
	if a := h.u.asks[id]; a == nil || a.r.ID != "r3" || h.u.askQ[id] != nil {
		t.Fatalf("shown %+v, queued %v", a, h.u.askQ[id])
	}
}

// TestAskQueueTyped: words typed instead of picking answer the shown
// request and the waiting ones alike.
func TestAskQueueTyped(t *testing.T) {
	h, id, fake, ask := askCard(t)
	ask("r1", "Bash", "Bash ls")
	ask("r2", "Bash", "Bash pwd")
	h.u.send(id, "use the other folder")
	if len(fake.replies) != 2 || !strings.HasPrefix(fake.replies[0], "r1 deny ") || !strings.HasPrefix(fake.replies[1], "r2 deny ") ||
		!strings.Contains(fake.replies[1], "use the other folder") {
		t.Fatalf("replies %q", fake.replies)
	}
	if h.u.asks[id] != nil || h.u.askQ[id] != nil {
		t.Fatalf("left %+v %v", h.u.asks[id], h.u.askQ[id])
	}
}

// TestAskQueueVoid: a turn's end or the process's exit drops the waiting
// requests with the shown one.
func TestAskQueueVoid(t *testing.T) {
	for _, end := range []string{claude.KindResult, claude.KindExit} {
		h, id, _, ask := askCard(t)
		ask("r1", "Bash", "Bash ls")
		ask("r2", "Bash", "Bash pwd")
		h.u.onEvent(id, 0, claude.Event{Kind: end})
		if h.u.asks[id] != nil || h.u.askQ[id] != nil {
			t.Fatalf("after %v: left %+v %v", end, h.u.asks[id], h.u.askQ[id])
		}
	}
}

// TestAskQueueAllowedPasses: a request for a tool already allowed goes
// through at once, without waiting behind the one shown.
func TestAskQueueAllowedPasses(t *testing.T) {
	h, id, fake, ask := askCard(t)
	h.u.allowed[id] = map[string]bool{"Bash": true}
	ask("r1", "Write", "Write notes.md")
	ask("r2", "Bash", "Bash ls")
	if !slices.Equal(fake.replies, []string{"r2 allow {}"}) || h.u.asks[id].r.ID != "r1" || h.u.askQ[id] != nil {
		t.Fatalf("replies %q, shown %+v, queued %v", fake.replies, h.u.asks[id], h.u.askQ[id])
	}
}

// brokenClaude is a session whose pipe is gone: every answer fails.
type brokenClaude struct{ fakeClaude }

func (*brokenClaude) Respond(string, bool, json.RawMessage, string) error {
	return errors.New("broken pipe")
}

// TestAskAllowedFails: an allowed tool's answer that can't be sent shows
// as an error, never as allowed.
func TestAskAllowedFails(t *testing.T) {
	h, id, _, ask := askCard(t)
	h.u.procs[id] = &brokenClaude{}
	h.u.allowed[id] = map[string]bool{"Bash": true}
	ask("r1", "Bash", "Bash ls")
	ms := h.u.chat(id)
	if last := ms[len(ms)-1]; last.Who != "error" || !strings.Contains(last.Text, "Couldn't allow Bash ls: broken pipe") {
		t.Fatalf("last %+v", last)
	}
}
