package ui

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/keys"
	"github.com/lfdominguez/desk/internal/ui/kit"
)

// A session's conversation as an activity tree: a rail of rows, each with
// its icon on the line. The user's prompts are bands across the pane that
// start a section; tools fold under "Tools called"; what the session told a
// subagent, what that did so far and its final answer are rows of their own.

// The kinds of row.
const (
	rowYou   = iota // a prompt of the user's: the band
	rowSay          // an entry as it is: Claude's reply, another Claude's note, a shell command, an error
	rowBrief        // what the session told a subagent
	rowSoFar        // that subagent's own tools and messages, folded
	rowTools        // a run of tools, folded
	rowTool         // one tool
)

// answerName is the Name of the user's entry that answers a request of
// Claude's: a row like the others, so the bands are prompts only.
const answerName = "answer"

// treeRow is one row: what it shows (m, or a run's kids) by the id its
// buttons and texts are kept under.
type treeRow struct {
	kind, depth int
	id          string
	m           *kanban.ChatMsg
	kids        []*kanban.ChatMsg
	task        *task
	follow      bool // the same speaker as the entry before: no name line
	open        bool // folding rows
}

// opened is whether folding row id is open: as the user left it, else def.
func (u *ui) opened(id string, def bool) bool {
	if o, ok := u.treeOpen[id]; ok {
		return o
	}
	return def
}

// treeRows is card id's conversation as rows. A run of tools stays open while
// it is the last thing there, and when one of them failed; it folds once
// something follows. ponytail: built each frame, O(entries); keep it by the
// chat's length and treeGen if a session of tens of thousands drags.
func (u *ui) treeRows(id string) []treeRow {
	msgs := u.chat(id)
	rows := make([]treeRow, 0, len(msgs))
	for i := 0; i < len(msgs); i++ {
		m, mid := &msgs[i], fmt.Sprintf("%s-%d", id, i)
		switch {
		case m.Who == "you" && m.Name != answerName:
			rows = append(rows, treeRow{kind: rowYou, id: mid, m: m})
		case m.Who == "tool" && m.Brief != "":
			t := u.findTask(id, "", m.Tool)
			rows = append(rows, treeRow{kind: rowBrief, id: mid, m: m, task: t})
			if t != nil && !t.Shell && len(t.msgs) > 0 && t.ToolUse == m.Tool { // a resumed one's stay under its first brief
				rows = u.soFarRows(rows, t)
			}
		case m.Who == "tool":
			j := i + 1
			for j < len(msgs) && msgs[j].Who == "tool" && msgs[j].Brief == "" {
				j++
			}
			rows = u.toolRows(rows, id, i, msgs[i:j], j == len(msgs))
			i = j - 1
		default:
			rows = append(rows, treeRow{kind: rowSay, id: mid, m: m, follow: i > 0 && msgs[i-1].Who == m.Who && msgs[i-1].Name == m.Name})
		}
	}
	return rows
}

// toolRows adds a run of tools, the conversation's entries from first: one
// alone as its own row, more under a folding one. A line that only says a
// tool was asked about goes when the tool itself is there.
func (u *ui) toolRows(rows []treeRow, id string, first int, run []kanban.ChatMsg, last bool) []treeRow {
	var kids []*kanban.ChatMsg
	var at []int
	failed := false
	for i := range run {
		m := &run[i]
		if ask, ok := strings.CutPrefix(m.Text, "asks to run "); ok && slices.ContainsFunc(run, func(o kanban.ChatMsg) bool { return o.Text == ask }) {
			continue
		}
		kids, at = append(kids, m), append(at, first+i)
		failed = failed || m.Failed
	}
	if len(kids) == 1 {
		return append(rows, treeRow{kind: rowTool, id: fmt.Sprintf("%s-%d", id, at[0]), m: kids[0]})
	}
	rid := fmt.Sprintf("run%s-%d", id, first)
	open := u.opened(rid, last || failed)
	rows = append(rows, treeRow{kind: rowTools, id: rid, kids: kids, open: open})
	for i, m := range kids {
		if open {
			rows = append(rows, treeRow{kind: rowTool, depth: 1, id: fmt.Sprintf("%s-%d", id, at[i]), m: m})
		}
	}
	return rows
}

// soFarRows adds subagent t's own work: folded until the user opens it. Its
// final answer isn't repeated: that is a row of the conversation.
func (u *ui) soFarRows(rows []treeRow, t *task) []treeRow {
	rid := "sofar" + t.key()
	open := u.opened(rid, false)
	rows = append(rows, treeRow{kind: rowSoFar, id: rid, task: t, open: open})
	if !open {
		return rows
	}
	for i := range t.msgs {
		m := &t.msgs[i]
		kind := rowSay
		switch {
		case m.Who == "tool":
			kind = rowTool
		case t.told && i == len(t.msgs)-1:
			continue
		}
		rows = append(rows, treeRow{kind: kind, depth: 1, id: fmt.Sprintf("tree%s-%d", t.key(), i), m: m, follow: true})
	}
	return rows
}

// toolClasses are how a run's summary counts its tools and the icon of each:
// one, many.
var toolClasses = []struct {
	names     []string
	one, many string
	ico       kit.IconPath
}{
	{[]string{"Read", "NotebookRead"}, "read", "read", kit.IcoDoc},
	{[]string{"Grep", "Glob", "LS", "WebSearch", "ToolSearch"}, "search", "searches", kit.IcoSearch},
	{[]string{"Edit", "MultiEdit", "NotebookEdit"}, "edited", "edited", kit.IcoEdit},
	{[]string{"Write"}, "written", "written", kit.IcoDocNew},
	{[]string{"Bash", "BashOutput", "PowerShell"}, "command", "commands", kit.IcoTerminal},
	{[]string{"WebFetch"}, "page", "pages", kit.IcoLink},
	{nil, "other", "others", kit.IcoTools},
}

// toolClass is tool line text's place in toolClasses.
func toolClass(text string) int {
	name, _, _ := strings.Cut(text, "  ")
	for i, k := range toolClasses {
		if slices.Contains(k.names, name) {
			return i
		}
	}
	return len(toolClasses) - 1
}

// toolsSummary is "2 read, 1 search", how many of them failed, and how long
// the run took ("" when it isn't known).
func toolsSummary(ms []*kanban.ChatMsg) (what string, failed int, took string) {
	n := make([]int, len(toolClasses))
	var start, end time.Time
	for _, m := range ms {
		n[toolClass(m.Text)]++
		if m.Failed {
			failed++
		}
		if start.IsZero() || m.At.Before(start) {
			start = m.At
		}
		if e := m.At.Add(time.Duration(m.Secs) * time.Second); m.Done && e.After(end) {
			end = e
		}
	}
	var p []string
	for i, k := range toolClasses {
		if n[i] > 0 {
			p = append(p, plural(n[i], k.one, k.many))
		}
	}
	if end.Sub(start) >= time.Second {
		took = (&task{start: start, end: end}).took(end)
	}
	return strings.Join(p, ", "), failed, took
}

// toolText is tool line text as its name and argument, card's own folder and
// the home left out of its paths. A line that is no tool's has no name.
func (u *ui) toolText(card, text string) (name, arg string) {
	name, arg, ok := strings.Cut(text, "  ")
	if !ok {
		name, arg = "", text
	}
	if c := u.b.Card(card); c != nil && !c.Desk {
		arg = strings.ReplaceAll(arg, u.cardDir(c)+"/", "")
	}
	if u.home != "" {
		arg = strings.ReplaceAll(arg, u.home+"/", "~/")
	}
	if s, ok := strings.CutPrefix(name, "mcp__"); ok { // "desk card_read"
		name = strings.ReplaceAll(s, "__", " ")
	}
	return name, arg
}

// toolOut is how tool m went, for the end of its row: a change's size, its
// time, that it failed, waits for the user or still runs.
func (u *ui) toolOut(card, id string, m *kanban.ChatMsg) (string, color.NRGBA) {
	var p []string
	if len(m.Edits) > 0 {
		add, del := diffCount(u.diffOf(id, *m))
		p = append(p, fmt.Sprintf("+%d −%d", add, del))
	} else if isWrite(*m) {
		p = append(p, wrote(*m))
	}
	switch {
	case m.Failed:
		return strings.Join(append(p, "failed"), " · "), kit.CRed
	case m.Done && m.Secs > 0:
		at := time.Time{}.Add(time.Hour)
		p = append(p, (&task{start: at, end: at.Add(time.Duration(m.Secs) * time.Second)}).took(at))
	case !m.Done && m.Tool != "" && u.procs[card] != nil && !u.turnAt[card].IsZero() && !m.At.Before(u.turnAt[card]): // an earlier turn's was cut off
		if a := u.asks[card]; a != nil && a.r.Line == m.Text {
			return "waiting for you", kit.COrange
		}
		return strings.Join(append(p, "running"), " · "), kit.CPurple
	}
	return strings.Join(p, " · "), kit.CText3
}

// The tree's measures: where its rail's icons start, how far in a level
// goes, an icon's box, and how wide words run before they wrap.
const (
	treeLeft unit.Dp = 14
	treeStep unit.Dp = 30
	treeIcon unit.Dp = 22
	treeText unit.Dp = 820
)

var (
	youBand = kit.RGB(0x1d4270) // the user's prompts: the one filled row
	youIcon = kit.RGB(0x8cc8ff)
	youInk  = kit.RGB(0x0d2440)
	youDim  = kit.RGB(0xcfe5fb)
	agentC  = kit.Accents[5] // what goes between Claudes
	treeRim = kit.RGB(0x41424d)
)

// onRail draws w right of its icon, on the rail of its depth and of those
// above it, pad over and under it.
func (u *ui) onRail(gtx layout.Context, depth int, ico kit.IconPath, c color.NRGBA, pad unit.Dp, w layout.Widget) layout.Dimensions {
	gap := unit.Dp(6)
	if pad < 6 { // a tool's or a fold's: those rows have an inset of their own
		gap = 2
	}
	m := op.Record(gtx.Ops)
	d := layout.Inset{Top: pad, Bottom: pad, Left: treeLeft + unit.Dp(depth)*treeStep + treeIcon + gap, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(treeIcon))
		return w(gtx)
	})
	call := m.Stop()
	box := gtx.Dp(treeIcon)
	at := func(i int) int { return gtx.Dp(treeLeft + unit.Dp(i)*treeStep) }
	for i := range depth + 1 {
		x := at(i) + box/2
		paint.FillShape(gtx.Ops, treeRim, clip.Rect(image.Rect(x, 0, x+gtx.Dp(1), d.Size.Y)).Op())
	}
	st := op.Offset(image.Pt(at(depth), gtx.Dp(pad))).Push(gtx.Ops)
	paint.FillShape(gtx.Ops, kit.CColumn, clip.Rect{Max: image.Pt(box, box)}.Op()) // the line stops at the icon
	const sz = 15
	in := op.Offset(image.Pt((box-gtx.Dp(sz))/2, (box-gtx.Dp(sz))/2)).Push(gtx.Ops)
	kit.Icon(sz, c, ico)(gtx)
	in.Pop()
	st.Pop()
	call.Add(gtx.Ops)
	return d
}

// treeView is card id's conversation.
func (u *ui) treeView(gtx layout.Context, id string) layout.Dimensions {
	rows := u.treeRows(id)
	d := u.chatList.Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		in := layout.Inset{}
		if i == 0 && rows[i].kind != rowYou {
			in.Top = 8
		}
		if i == len(rows)-1 {
			in.Bottom = 14
		}
		return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.treeRow(gtx, id, rows[i], i == 0) })
	})
	u.pinPrompt(gtx, rows)
	return d
}

// pinPrompt keeps the prompt whose section is in view at the top, on one line,
// once it scrolled out; a click goes back to it.
func (u *ui) pinPrompt(gtx layout.Context, rows []treeRow) {
	at := min(u.chatList.Position.First, len(rows)) - 1
	for at >= 0 && rows[at].kind != rowYou {
		at--
	}
	if at < 0 || u.chatList.Position.First < len(rows) && rows[u.chatList.Position.First].kind == rowYou { // the next one is there already
		return
	}
	k := u.k
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
	_, ok := k.Button(gtx, "pnPinned", youBand, kit.Mix(youBand, kit.CWhite, .1), 0, layout.Inset{Top: 5, Bottom: 5, Left: treeLeft, Right: 12}, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.youMark), layout.Rigid(kit.HGap(8)),
			layout.Flexed(1, k.LblFill(strings.Join(strings.Fields(rows[at].m.Text), " "), chatSp-1, kit.CWhite, kit.Semi(kit.Sans))))
	})
	if ok {
		u.chatTo(gtx, at)
	}
}

// chatTo scrolls the conversation so row i is at its top, or to its end past
// the last one.
func (u *ui) chatTo(gtx layout.Context, i int) {
	u.chatList.Position = layout.Position{First: i, BeforeEnd: i < len(u.treeRows(u.chatFor))}
	gtx.Execute(op.InvalidateCmd{})
}

// promptKeys goes to the user's previous or next prompt (Alt+↑, Alt+↓),
// from the message box, where the keyboard stays.
func (u *ui) promptKeys(gtx layout.Context, id string) {
	for {
		ev, ok := gtx.Event(keys.Filters(&u.chatIn, "chat.prev", "chat.next")...)
		if !ok {
			return
		}
		e, _ := ev.(key.Event)
		rows, p := u.treeRows(id), u.chatList.Position
		switch {
		case keys.Is("chat.prev", e):
			i := min(p.First, len(rows)-1)
			if p.Offset <= 0 {
				i--
			}
			for i >= 0 && rows[i].kind != rowYou {
				i--
			}
			if i >= 0 {
				u.chatTo(gtx, i)
			}
		case keys.Is("chat.next", e):
			i := p.First + 1
			for i < len(rows) && rows[i].kind != rowYou {
				i++
			}
			u.chatTo(gtx, i)
		}
	}
}

// foldAll folds every run, subagent and change of card id's conversation, or
// opens its runs and subagents when none is open.
func (u *ui) foldAll(id string) {
	rows := u.treeRows(id)
	open := anyOpen(rows, u.treeOpen)
	for _, r := range rows {
		switch {
		case r.kind == rowTools || r.kind == rowSoFar:
			u.treeOpen[r.id] = !open
		case open && r.m != nil:
			delete(u.treeOpen, "diff"+r.id)
		}
	}
	u.treeGen++
}

// anyOpen reports whether any of rows is unfolded.
func anyOpen(rows []treeRow, open map[string]bool) bool {
	return slices.ContainsFunc(rows, func(r treeRow) bool { return r.open || open["diff"+r.id] })
}

// folds reports whether rows has anything to fold.
func folds(rows []treeRow) bool {
	return slices.ContainsFunc(rows, func(r treeRow) bool { return r.kind == rowTools || r.kind == rowSoFar })
}

// foldRow is a row that opens and closes id: a bold label, what it holds,
// how it went and a chevron. The list stays where it is as it opens.
func (u *ui) foldRow(gtx layout.Context, id string, open bool, label, text layout.Widget, out string, oc color.NRGBA) layout.Dimensions {
	k := u.k
	d, ok := k.Button(gtx, id, color.NRGBA{}, kit.CHover, kit.RCtl, layout.Inset{Top: 1, Bottom: 1, Left: 4, Right: 4}, func(gtx layout.Context) layout.Dimensions {
		w := gtx.Constraints.Max.X
		gtx.Constraints.Min = image.Pt(0, gtx.Dp(treeIcon-2))
		ico := kit.IcoRight
		if open {
			ico = kit.IcoDown
		}
		var kids []layout.FlexChild
		if label != nil {
			kids = append(kids, layout.Rigid(label), layout.Rigid(kit.HGap(8)))
		}
		kids = append(kids, layout.Flexed(1, text))
		if out != "" {
			kids = append(kids, layout.Rigid(kit.HGap(10)), layout.Rigid(k.Lbl(out, chatSp-3, oc, kit.Mono)))
		}
		kids = append(kids, layout.Rigid(kit.HGap(8)), layout.Rigid(kit.Icon(11, kit.CText2, ico)))
		d := layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
		d.Size.X = w // the whole row takes the click
		return d
	})
	if ok {
		u.treeOpen[id] = !open
		u.chatList.Position.BeforeEnd = true
		u.treeGen++
	}
	return d
}

// treeRow draws r of card's conversation; first is the one at its top.
func (u *ui) treeRow(gtx layout.Context, card string, r treeRow, first bool) layout.Dimensions {
	k := u.k
	switch r.kind {
	case rowYou:
		return u.youRow(gtx, r, first)
	case rowBrief:
		return u.onRail(gtx, r.depth, kit.IcoSwap, agentC, 6, func(gtx layout.Context) layout.Dimensions {
			return u.noteRow(gtx, "brief"+r.id, "Claude to "+cmp.Or(r.m.Name, "subagent"), agentC, r.m.At, r.m.Brief)
		})
	case rowSoFar:
		t := r.task
		label, out := t.who()+", so far", plural(max(t.Tools, len(t.uses)), "tool", "tools")
		if t.Status != "running" {
			label = t.who() + "'s work"
		}
		oc := kit.CText3
		if w, ok := u.waiting(card, t, gtx.Now); ok {
			out, oc = w.text+" "+w.held(gtx.Now), w.c
		} else {
			out += " · " + t.took(gtx.Now)
		}
		doing := t.title()
		if t.Status == "running" {
			doing = cmp.Or(t.Note, doing)
		}
		return u.onRail(gtx, r.depth, kit.IcoReply, agentC, 3, func(gtx layout.Context) layout.Dimensions {
			return u.foldRow(gtx, r.id, r.open, k.Lbl(label, chatSp-1, kit.CText, kit.Semi(kit.Sans)),
				k.Lbl(doing, chatSp-1, kit.CText2, kit.Sans), out, oc)
		})
	case rowTools:
		what, failed, took := toolsSummary(r.kids)
		oc := kit.CText3
		if failed > 0 {
			took, oc = strings.TrimSuffix(fmt.Sprintf("%d failed · %s", failed, took), " · "), kit.CRed
		}
		return u.onRail(gtx, r.depth, kit.IcoTools, kit.CPurple, 3, func(gtx layout.Context) layout.Dimensions {
			return u.foldRow(gtx, r.id, r.open, k.Lbl("Tools called", chatSp-1, kit.CText, kit.Semi(kit.Sans)),
				k.Lbl(what, chatSp-1, kit.CText2, kit.Sans), took, oc)
		})
	case rowTool:
		return u.toolRow(gtx, card, r)
	}
	ico, c := kit.IcoSwap, agentC
	switch r.m.Who {
	case "claude":
		ico, c = kit.IcoSpark, kit.COrange
	case "agent":
		ico = kit.IcoReply
	case "shell":
		ico, c = kit.IcoTerminal, kit.COrange
	case "error":
		ico, c = kit.IcoWarn, kit.CRed
	default: // another Claude's words, or the user's answer
		if r.m.Who == "you" {
			ico, c = kit.IcoUser, kit.CAccText
		}
		return u.onRail(gtx, r.depth, ico, c, 6, func(gtx layout.Context) layout.Dimensions {
			who, wc := speaker(*r.m)
			return u.noteRow(gtx, "msg"+r.id, who, wc, r.m.At, r.m.Text)
		})
	}
	return u.onRail(gtx, r.depth, ico, c, 6, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(treeText))
		return u.message(gtx, card, r.id, *r.m, r.follow)
	})
}

// youMark is the user's own mark: the one filled icon.
func (u *ui) youMark(gtx layout.Context) layout.Dimensions {
	box := gtx.Dp(treeIcon)
	kit.FillRRect(gtx.Ops, image.Rect(0, 0, box, box), gtx.Dp(kit.RCtl), youIcon)
	const sz = 15
	st := op.Offset(image.Pt((box-gtx.Dp(sz))/2, (box-gtx.Dp(sz))/2)).Push(gtx.Ops)
	kit.Icon(sz, youInk, kit.IcoUser)(gtx)
	st.Pop()
	return layout.Dimensions{Size: image.Pt(box, box)}
}

// youRow is a prompt of the user's: a band across the pane that breaks the
// rail, its words larger and bolder than any other row's.
func (u *ui) youRow(gtx layout.Context, r treeRow, first bool) layout.Dimensions {
	k := u.k
	out := layout.Inset{Top: 14, Bottom: 6}
	if first {
		out.Top = 0
	}
	return out.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return kit.Boxed(youBand, color.NRGBA{}, 0, layout.Inset{Top: 11, Bottom: 12, Left: treeLeft, Right: 12}, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(u.youMark), layout.Rigid(kit.HGap(8)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					w := gtx.Constraints.Max.X
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = 0, min(w, gtx.Dp(treeText))
					d := u.selText(gtx, "msg"+r.id, r.m.Text, chatSp+1.5, kit.CWhite, kit.Semi(kit.Sans), 0)
					d.Size.X = w
					return d
				}),
				layout.Rigid(kit.HGap(12)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 3}.Layout(gtx, k.Lbl(strings.TrimSuffix("You, "+ago(r.m.At, gtx.Now), ", "), chatSp-3, youDim, kit.Sans))
				}))
		})(gtx)
	})
}

// noteLines is how much of what one Claude tells another shows before More.
const noteLines = 4

// noteRow is what one Claude told another: who, when, and the words, cut at
// noteLines until More.
func (u *ui) noteRow(gtx layout.Context, id, who string, c color.NRGBA, at time.Time, text string) layout.Dimensions {
	k := u.k
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(treeText))
	gtx.Constraints.Min.X = 0
	open := u.treeOpen[id]
	lines := noteLines
	if open {
		lines = 0
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(k.Lbl(who, chatSp-1, c, kit.Semi(kit.Sans))), layout.Rigid(kit.HGap(8)),
				layout.Rigid(k.Lbl(ago(at, gtx.Now), chatSp-2, kit.CText3, kit.Sans)))
		}),
		layout.Rigid(kit.VGap(2)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.selText(gtx, id, text, chatSp, kit.CText, kit.Sans, lines)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			label := "More"
			if open {
				label = "Less"
			} else if !u.sels[id].Truncated() {
				return layout.Dimensions{}
			}
			d, ok := k.Button(gtx, "more"+id, color.NRGBA{}, kit.CHover, kit.RCtl, layout.Inset{Top: 1, Bottom: 1, Right: 6}, k.Lbl(label, 12, kit.CAccText, kit.Semi(kit.Sans)))
			if ok {
				u.treeOpen[id] = !open
				u.chatList.Position.BeforeEnd = true
				u.treeGen++
			}
			return d
		}))
}

// toolRow is one tool: its icon, name and argument, how it went; an edit
// opens to its change, a command also says what it does and can be explained.
func (u *ui) toolRow(gtx layout.Context, card string, r treeRow) layout.Dimensions {
	k, m := u.k, *r.m
	name, arg := u.toolText(card, m.Text)
	out, oc := u.toolOut(card, r.id, r.m)
	c := kit.CText3
	if m.Failed {
		c = kit.CRed
	}
	const sp = chatSp - 2
	var label layout.Widget
	if name != "" {
		label = k.Lbl(name, sp, kit.CText2, kit.Mono)
	}
	return u.onRail(gtx, r.depth, toolClasses[toolClass(m.Text)].ico, c, 2, func(gtx layout.Context) layout.Dimensions {
		if len(m.Edits) > 0 {
			did := "diff" + r.id
			open := u.treeOpen[did]
			row := func(gtx layout.Context) layout.Dimensions {
				return u.foldRow(gtx, did, open, label, k.Lbl(arg, sp, kit.CText, kit.Mono), out, oc)
			}
			if !open {
				return row(gtx)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(row), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 2, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.diffBlock(gtx, card, r.id, m) })
			}))
		}
		line := func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Pt(0, gtx.Dp(treeIcon))
			var kids []layout.FlexChild
			if label != nil {
				kids = append(kids, layout.Rigid(label), layout.Rigid(kit.HGap(8)))
			}
			kids = append(kids, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return u.selText(gtx, "msg"+r.id, arg, sp, kit.CText, kit.Mono, 1)
			}))
			if out != "" {
				kids = append(kids, layout.Rigid(kit.HGap(10)), layout.Rigid(k.Lbl(out, chatSp-3, oc, kit.Mono)))
			}
			if m.Cmd != "" {
				kids = append(kids, layout.Rigid(kit.HGap(4)), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.explainBtn(gtx, card, m.Cmd) }))
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
		}
		kids := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 4}.Layout(gtx, line)
		})}
		if m.Detail != "" {
			kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 4, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return k.Label(gtx, m.Detail, sp, kit.CText2, kit.Sans, 2)
				})
			}))
		}
		if m.Cmd != "" && u.explains[m.Cmd] != nil {
			kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 4, Top: 3, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.explainBox(gtx, card, m.Cmd, false) })
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	})
}
