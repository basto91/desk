package ui

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/kanban"
)

// TestTimeRange: each range's first day, to the end of today.
func TestTimeRange(t *testing.T) {
	now := time.Date(2026, 3, 12, 15, 0, 0, 0, time.UTC) // a Thursday
	for span, want := range []string{"2026-03-12", "2026-03-09", "2026-03-06", "2026-03-01"} {
		from, to := timeRange(span, now)
		if from.Format(time.DateOnly) != want || to.Format(time.DateOnly) != "2026-03-13" {
			t.Fatalf("span %d: %v – %v", span, from, to)
		}
	}
	if from, _ := timeRange(1, time.Date(2026, 3, 15, 9, 0, 0, 0, time.UTC)); from.Format(time.DateOnly) != "2026-03-09" { // a Sunday: since Monday
		t.Fatalf("sunday %v", from)
	}
}

// TestTimeReport: the totals and days, by organization, card and label,
// and the finished cards' phases, cycle and lead time.
func TestTimeReport(t *testing.T) {
	d0 := time.Date(2026, 3, 9, 0, 0, 0, 0, time.UTC)
	h := func(n float64) time.Time { return d0.Add(time.Duration(n * float64(time.Hour))) }
	cards := []kanban.Card{
		{ID: "a", Num: 1, Title: "Fix login", Org: "Acme", Labels: []string{"bug"}, Created: h(-48), Finished: h(30),
			Moves: []kanban.Move{{"To do", h(-48)}, {"In progress", h(2)}, {"Review", h(10)}, {"In progress", h(12)}, {"Done", h(30)}}},
		{ID: "b", Num: 2, Title: "Docs", Org: "Globex", Created: h(0), Finished: h(50),
			Moves: []kanban.Move{{"In progress", h(0)}, {"Done", h(50)}}},
		{ID: "c", Num: 3, Title: "Old", Org: "Acme", Created: h(-100), Finished: h(-1), Moves: []kanban.Move{{"Done", h(-1)}}}, // before the range
		{ID: "d", Num: 4, Title: "Open", Org: "Acme", Created: h(0), Moves: []kanban.Move{{"To do", h(0)}}},
	}
	log := []kanban.TimeEntry{
		{Kind: kanban.TimeYou, Card: "a", Org: "Acme", At: h(9), Secs: 1800},
		{Kind: kanban.TimeClaude, Card: "a", Org: "Acme", At: h(9.5), Secs: 3600},
		{Kind: kanban.TimeYou, Card: "b", Org: "Globex", At: h(26), Secs: 600},
		{Kind: kanban.TimeYou, Card: "", At: h(27), Secs: 60},
		{Kind: kanban.TimeClaude, Card: "gone", Org: "Acme", At: h(28), Secs: 120},
		{Kind: kanban.TimeYou, Card: "a", Org: "Acme", At: h(-2), Secs: 999},     // before
		{Kind: kanban.TimeYou, Card: "a", Org: "Acme", At: h(24 * 7), Secs: 999}, // after
	}
	cols := []string{"Backlog", "To do", "In progress", "Blocked", "Review", "Done"}
	r := buildTimeReport(cards, log, d0, d0.AddDate(0, 0, 7), "", cols)
	if r.you != 2460*time.Second || r.claude != 3720*time.Second || len(r.days) != 7 {
		t.Fatalf("totals %v %v %d", r.you, r.claude, len(r.days))
	}
	if r.days[0].you != 30*time.Minute || r.days[0].claude != time.Hour || r.days[1].you != 11*time.Minute || r.days[1].claude != 2*time.Minute {
		t.Fatalf("days %+v", r.days[:2])
	}
	if len(r.orgs) != 3 || r.orgs[0].name != "Acme" || r.orgs[0].claude != 62*time.Minute || r.orgs[2].name != "No organization" {
		t.Fatalf("orgs %+v", r.orgs)
	}
	if len(r.cards) != 4 || r.cards[0].name != "DESK-1 Fix login" || r.cards[0].card != "a" || r.cards[3].name != "No card" {
		t.Fatalf("cards %+v", r.cards)
	}
	if !strings.Contains(r.cards[1].name+r.cards[2].name, "A deleted card") {
		t.Fatalf("cards %+v", r.cards)
	}
	if len(r.labels) != 1 || r.labels[0].name != "#bug" || r.labels[0].total() != 90*time.Minute {
		t.Fatalf("labels %+v", r.labels)
	}
	// a: To do 50h, In progress 8h+18h, Review 2h; b: In progress 50h;
	// cycle 28h and 50h, lead 78h and 50h
	if r.finished != 2 || r.cycle != 39*time.Hour || r.lead != 64*time.Hour {
		t.Fatalf("finished %d cycle %v lead %v", r.finished, r.cycle, r.lead)
	}
	want := []phaseTime{{"To do", 50 * time.Hour, 50 * time.Hour, 1}, {"In progress", 18 * time.Hour, 76 * time.Hour / 3, 3}, {"Review", 2 * time.Hour, 2 * time.Hour, 1}}
	if len(r.phases) != len(want) {
		t.Fatalf("phases %+v", r.phases)
	}
	for i := range want {
		if r.phases[i] != want[i] {
			t.Fatalf("phase %d %+v, want %+v", i, r.phases[i], want[i])
		}
	}
	if o := buildTimeReport(cards, log, d0, d0.AddDate(0, 0, 7), "Globex", cols); o.you != 10*time.Minute || o.finished != 1 || len(o.orgs) != 1 {
		t.Fatalf("Globex %+v", o)
	}
	text := timeText(r)
	for _, s := range []string{"You (active in desk): 41m", "Claude (turns): 1h 2m", "Median cycle time: 1d 15h", "- #bug: you 30m, Claude 1h", "In progress: 18h, 1d 1h (3 cards)"} {
		if !strings.Contains(text, s) {
			t.Fatalf("no %q in\n%s", s, text)
		}
	}
}

// TestMedianAndDur: an even count's middle pair; durations as the view
// writes them.
func TestMedianAndDur(t *testing.T) {
	if m := median([]time.Duration{4, 1, 3, 2}); m != 2 {
		t.Fatalf("median %v", m)
	}
	if median(nil) != 0 {
		t.Fatal("median of none")
	}
	for d, want := range map[time.Duration]string{0: "–", 30 * time.Second: "<1m", 83 * time.Minute: "1h 23m", 48 * time.Hour: "2d", 52 * time.Hour: "2d 4h"} {
		if got := dur(d); got != want {
			t.Fatalf("dur(%v) %q, want %q", d, got, want)
		}
	}
}

// TestHeartbeats: heartbeats within activeIdle make one span; an idle gap
// ends it at its last heartbeat, another card at the switch, a long one
// every activeChunk; quitting ends the open one; all go to time.jsonl.
func TestHeartbeats(t *testing.T) {
	h := newHarness(t)
	a := h.u.b.Add(0, kanban.Card{Title: "a", Org: "Acme"})
	t0 := time.Date(2026, 3, 9, 9, 0, 0, 0, time.UTC)
	at := func(m float64) time.Time { return t0.Add(time.Duration(m * float64(time.Minute))) }
	for _, m := range []float64{0, 1, 2} {
		h.u.heartbeat(at(m), a.ID)
	}
	h.u.heartbeat(at(10), a.ID) // idle 8 minutes: the first span is 0–2
	h.u.heartbeat(at(11), "")   // another: 10–11
	for m := 12.0; m <= 17; m++ {
		h.u.heartbeat(at(m), "") // 11–16 is a chunk, then 16–17 open
	}
	h.u.quitting()
	got := kanban.LoadTime(kanban.TimePath(h.u.path))
	want := []kanban.TimeEntry{
		{Kind: kanban.TimeYou, Card: a.ID, Org: "Acme", At: at(0), Secs: 120},
		{Kind: kanban.TimeYou, Card: a.ID, Org: "Acme", At: at(10), Secs: 60},
		{Kind: kanban.TimeYou, At: at(11), Secs: 300},
		{Kind: kanban.TimeYou, At: at(16), Secs: 60},
	}
	if len(got) != len(want) {
		t.Fatalf("log %+v", got)
	}
	for i := range want {
		if g := got[i]; g.Kind != want[i].Kind || g.Card != want[i].Card || g.Org != want[i].Org || !g.At.Equal(want[i].At) || g.Secs != want[i].Secs {
			t.Fatalf("entry %d %+v, want %+v", i, g, want[i])
		}
	}
	if !h.u.act.from.IsZero() || len(h.u.timeLog()) != 4 {
		t.Fatal("span left open")
	}
}

// TestTimeLogRestart: a desk that starts again reads the log written
// before, once, and adds to it.
func TestTimeLogRestart(t *testing.T) {
	h := newHarness(t)
	at := time.Date(2026, 3, 9, 9, 0, 0, 0, time.UTC)
	kanban.AppendTime(kanban.TimePath(h.u.path), kanban.TimeEntry{Kind: kanban.TimeYou, At: at, Secs: 60})
	h.u.heartbeat(at.Add(time.Hour), "")
	h.u.heartbeat(at.Add(time.Hour+time.Minute), "")
	h.u.endActive(h.u.act.last)
	if n := len(kanban.LoadTime(kanban.TimePath(h.u.path))); n != 2 || len(h.u.timeLog()) != 2 {
		t.Fatalf("%d entries on disk, %d kept", n, len(h.u.timeLog()))
	}
}

// TestClaudeTimeLogged: a turn's result logs its time on the card.
func TestClaudeTimeLogged(t *testing.T) {
	h := newHarness(t)
	c := h.u.b.Add(0, kanban.Card{Title: "x", Org: "Acme"})
	h.u.procs[c.ID] = &fakeClaude{}
	h.u.send(c.ID, "go")
	h.u.turnAt[c.ID] = time.Now().Add(-90 * time.Second)
	h.u.onEvent(c.ID, 0, claude.Event{Kind: claude.KindResult})
	log := h.u.timeLog()
	if len(log) != 1 || log[0].Kind != kanban.TimeClaude || log[0].Card != c.ID || log[0].Org != "Acme" || log[0].Secs != 90 {
		t.Fatalf("log %+v", log)
	}
}

// TestActivity: the pointer over the focused window beats on the card in
// view; unfocused, nothing; typing in the composer beats too.
func TestActivity(t *testing.T) {
	h := newHarness(t)
	c := h.u.b.Add(0, kanban.Card{Title: "x", Org: "Acme"})
	h.u.view = "sess:" + c.ID
	h.frame()
	h.send(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(800, 400)})
	if !h.u.act.from.IsZero() {
		t.Fatal("counted while unfocused")
	}
	h.u.focused = true
	h.send(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(810, 400)})
	if h.u.act.from.IsZero() || h.u.act.card != c.ID || h.u.act.org != "Acme" {
		t.Fatalf("span %+v", h.u.act)
	}
	h.u.act = activeSpan{}
	h.u.chatIn.SetText("hello")
	h.frame()
	if h.u.act.card != c.ID {
		t.Fatalf("typing: span %+v", h.u.act)
	}
}

// TestMovesFromUI: a card moved with the keys gets the column in its Moves.
func TestMovesFromUI(t *testing.T) {
	h := newHarness(t)
	c := h.u.b.Add(1, kanban.Card{Title: "x"})
	h.u.sel = c.ID
	h.send(press(key.NameRightArrow, key.ModShortcut))
	if m := h.u.b.Card(c.ID).Moves; len(m) != 2 || m[0].Col != "To do" || m[1].Col != "In progress" {
		t.Fatalf("moves %+v", m)
	}
}

// TestTimeView: the sidebar's Time opens it; the range chips switch it, a
// card's row opens its session, Copy copies the report.
func TestTimeView(t *testing.T) {
	h := newHarness(t)
	now := time.Now()
	c := h.u.b.Add(0, kanban.Card{Title: "Fix login", Org: "Acme"})
	h.u.addTime(kanban.TimeEntry{Kind: kanban.TimeYou, Card: c.ID, Org: "Acme", At: now, Secs: 600})
	found := false
	for _, s := range h.u.sections() {
		for _, it := range s.items {
			found = found || it.view == viewTime
		}
	}
	if !found {
		t.Fatal("no Time row")
	}
	h.u.view = viewTime
	h.frame()
	if !h.has("By day") || !h.has("By card") || !h.has("10m") || h.u.viewTitle() != "Time" {
		t.Fatalf("view %q", h.u.viewTitle())
	}
	h.clickTop("tmSpan3")
	if h.u.tmSpan != 3 {
		t.Fatalf("span %d", h.u.tmSpan)
	}
	h.clickTop("tmCopy")
	if h.u.toast != "Time report copied" {
		t.Fatalf("toast %q", h.u.toast)
	}
	h.clickTop("tmCard0")
	if h.u.view != "sess:"+c.ID && h.u.panel != c.ID {
		t.Fatalf("view %q panel %q", h.u.view, h.u.panel)
	}
}

// TestDeskTimeReport: the Desk agent's time_report, by range and org.
func TestDeskTimeReport(t *testing.T) {
	h := newHarness(t)
	h.u.addTime(kanban.TimeEntry{Kind: kanban.TimeClaude, Org: "Acme", At: time.Now(), Secs: 3600})
	raw, _ := json.Marshal(map[string]string{"range": "week", "org": "Acme"})
	text, err := h.u.deskBoard("time_report", deskArgs{Range: "week", Org: "Acme"}, raw)
	if err != nil || !strings.Contains(text, "Claude (turns): 1h") {
		t.Fatalf("%q %v", text, err)
	}
	if _, err := h.u.deskBoard("time_report", deskArgs{Range: "year"}, nil); err == nil {
		t.Fatal("a bad range accepted")
	}
}

// TestTimeViewPhases: a month's bars name their days by date, a day's
// Claude time and the span being measured count, and the cards finished
// show their phases with cycle and lead time.
func TestTimeViewPhases(t *testing.T) {
	h := newHarness(t)
	now := time.Date(2026, 3, 20, 12, 0, 0, 0, time.Local)
	defer func(f func() time.Time) { timeNow = f }(timeNow)
	timeNow = func() time.Time { return now }
	done := 0
	for i, c := range h.u.b.Columns {
		if c.Title == "Done" {
			done = i
		}
	}
	at := func(hours float64) time.Time { return now.Add(time.Duration(hours * float64(time.Hour))) }
	c := h.u.b.Add(done, kanban.Card{Title: "Fix login", Org: "Acme", Created: at(-50), Finished: at(-2)})
	h.u.b.Card(c.ID).Moves = []kanban.Move{{"To do", at(-50)}, {"In progress", at(-30)}, {"Review", at(-10)}, {"Done", at(-2)}} // Add makes its own
	h.u.save()
	h.u.addTime(kanban.TimeEntry{Kind: kanban.TimeClaude, Card: c.ID, Org: "Acme", At: at(-3), Secs: 1800})
	h.u.act = activeSpan{card: c.ID, org: "Acme", from: at(-0.5), last: now}
	h.u.view, h.u.tmSpan = viewTime, 3
	h.frame()
	if !h.has("Phases of the cards finished") || !h.has("cycle time") || h.has("No card finished in this range.") {
		t.Fatal("no phases")
	}
	if r := h.u.report(3, "", now); r.you != 30*time.Minute || r.claude != 30*time.Minute || len(r.phases) == 0 {
		t.Fatalf("report %v %v %+v", r.you, r.claude, r.phases)
	}
}
