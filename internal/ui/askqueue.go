package ui

import "github.com/lfdominguez/desk/internal/claude"

// queueAsk holds request e back while card id shows another, and says so.
// Claude asks for parallel tool uses at once (a subagent's batch, two
// subagents) and each waits for its own answer: one replaced unanswered
// left the turn waiting forever.
func (u *ui) queueAsk(id string, e claude.Event) bool {
	if e.Kind != claude.KindAsk || e.Ask == nil || u.asks[id] == nil {
		return false
	}
	if len(e.Ask.Questions) == 0 && u.procs[id] != nil && u.allowed[id][e.Ask.Tool] { // onEvent lets it through at once
		return false
	}
	if u.askQ == nil {
		u.askQ = map[string][]claude.Event{}
	}
	u.askQ[id] = append(u.askQ[id], e)
	return true
}

// askNext shows card id's next waiting request once none is shown, through
// onEvent as if it came now: one a later "Allow every" covers goes through.
func (u *ui) askNext(id string) {
	for u.asks[id] == nil && len(u.askQ[id]) > 0 {
		e := u.askQ[id][0]
		u.askQ[id] = u.askQ[id][1:]
		u.onEvent(id, 0, e)
	}
	if len(u.askQ[id]) == 0 {
		delete(u.askQ, id)
	}
}

// asksVoid drops card id's shown and waiting requests: the process or turn
// they belong to is gone.
func (u *ui) asksVoid(id string) {
	delete(u.asks, id)
	delete(u.askQ, id)
}

// asksRefuse answers card id's shown and waiting requests with why (the
// user wrote instead of picking), so none is left waiting.
func (u *ui) asksRefuse(id string, p session, why string) {
	if a := u.asks[id]; a != nil {
		p.Respond(a.r.ID, false, nil, why)
	}
	for _, e := range u.askQ[id] {
		p.Respond(e.Ask.ID, false, nil, why)
	}
	u.asksVoid(id)
}
