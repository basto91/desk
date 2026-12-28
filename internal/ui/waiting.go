package ui

import (
	"cmp"
	"fmt"
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lfdominguez/desk/internal/infra"
	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/ui/kit"
)

// waitingCard: what waits on the user in the infra workspace, over every
// view and in every window, since its sheet shows only over its own tab.

// infraWaiting is what waits there; tests replace it.
var infraWaiting = (*infra.Workspace).Waiting

// waitingTop is the card's distance from the window's top: under the toolbar.
const waitingTop = 52

// mainTitle is the main window's title.
func mainTitle() string {
	if demo {
		return "desk demo" // apart from a real desk's window (and its window rules)
	}
	return "desk"
}

// infraLayout draws org's infra workspace here: beside c's chat only c's own
// tab, all of them with c nil.
func (u *ui) infraLayout(gtx layout.Context, org string, c *kanban.Card) layout.Dimensions {
	u.infraHere = true
	if c == nil {
		return u.infra.Layout(gtx, org)
	}
	id := c.ID
	d := u.infra.LayoutCard(gtx, org, c.Key())
	if u.infra.LeftCard() { // the palette picked another session: the servers view shows it
		u.post = func() {
			if u.win != nil { // or this window would take the workspace straight back
				u.noSplit[id] = true
			}
			u.inMain(func() { u.view, u.panel = "srv:"+org, "" })
		}
	}
	return d
}

// inMain runs f, which changes what the main window shows, bringing that
// window to the front when this is another.
func (u *ui) inMain(f func()) {
	if u.win == nil {
		f()
		return
	}
	u.inPane(&u.mainPane, f)
	u.w.Invalidate()
	raise(&detached{title: mainTitle(), w: u.w})
}

// waitingCard draws the oldest approval or question waiting out of sight, at
// the top of the window, over everything; a click goes to it. It stays until
// it's answered. Under a dialog's reach (it would open beneath) it only tells.
func (u *ui) waitingCard(gtx layout.Context) {
	if u.infra == nil {
		return
	}
	ws := infraWaiting(u.infra, u.infraHere)
	if len(ws) == 0 {
		return
	}
	w, k := ws[0], u.k
	where := w.Host
	if who := cmp.Or(w.Card, w.Org); who != "" && who != where {
		where = who + " · " + where
	}
	more := ""
	if n := len(ws) - 1; n > 0 {
		more = fmt.Sprintf("+%d more", n)
	}
	open := !u.dialogUp()
	content := func(gtx layout.Context) layout.Dimensions {
		row := []layout.FlexChild{
			layout.Rigid(kit.Icon(16, kit.COrange, kit.IcoWarn)), layout.Rigid(kit.HGap(10)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				kids := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return k.Label(gtx, w.What, 13, kit.CText, kit.Semi(kit.Sans), 1)
				})}
				if where != "" {
					kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return k.Label(gtx, where, 11, kit.CText2, kit.Sans, 1)
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, append(kids, layout.Rigid(kit.VGap(2)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return k.Label(gtx, w.Cmd, 12, kit.COrange, kit.Mono, 1) }))...)
			}),
		}
		if more != "" {
			row = append(row, layout.Rigid(kit.HGap(10)), layout.Rigid(k.Lbl(more, 11, kit.CText3, kit.Sans)))
		}
		if open {
			row = append(row, layout.Rigid(kit.HGap(12)), layout.Rigid(k.Lbl("Open", 13, kit.CAccText, kit.Semi(kit.Sans))))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
	}
	m := op.Record(gtx.Ops)
	cgtx := gtx
	cgtx.Constraints.Max.X = min(gtx.Constraints.Max.X-gtx.Dp(24), gtx.Dp(460))
	cgtx.Constraints.Min = image.Pt(cgtx.Constraints.Max.X, 0)
	in := layout.Inset{Top: 9, Bottom: 9, Left: 14, Right: 14}
	var d layout.Dimensions
	clicked := false
	if open {
		d, clicked = k.RimButton(cgtx, "waitOpen", kit.CPanelCard, kit.CHover, kit.COrange, kit.RCard, in, content)
	} else {
		d = kit.Boxed(kit.CPanelCard, kit.COrange, kit.RCard, in, content)(cgtx)
	}
	call := m.Stop()
	st := op.Offset(image.Pt((gtx.Constraints.Max.X-d.Size.X)/2, gtx.Dp(waitingTop))).Push(gtx.Ops)
	call.Add(gtx.Ops)
	st.Pop()
	if clicked {
		u.openWaiting(w)
	}
}

// openWaiting shows where w waits: a card's beside its chat (in its own
// window when detached), any other in the servers view. A question shows
// over any org's servers.
func (u *ui) openWaiting(w infra.Wait) {
	u.infra.OpenWaiting(w.ID)
	c := u.cardOfKey(w.Card)
	if c != nil {
		u.cardInfra[c.ID] = w.Org
		delete(u.noSplit, c.ID)
		if d := u.detached[c.ID]; d != nil {
			d.p.view = "" // its session
			if d.w != nil {
				d.w.Invalidate()
			}
			raise(d)
			return
		}
	}
	u.inMain(func() {
		if c != nil && u.splitOrg(c.ID) != "" {
			u.openSession(c.ID)
			return
		}
		org := cmp.Or(w.Org, u.infra.ActiveOrg())
		if org == "" && len(u.tree) > 0 {
			org = u.tree[0].Name
		}
		u.view, u.panel = "srv:"+org, ""
	})
}
