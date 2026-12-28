package ui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/tgfmt"
	"github.com/lfdominguez/desk/internal/ui/kit"
)

// titleTree is a card's history as a tree (kanban's Card.Titles): the wide
// titles it had, and hanging from each the work done under it. Newest first,
// so the top line is what the card is and the one under it what it does now.
// The session's header, the editor and the archive's preview draw it.

// titleTreeRows are the tree's lines.
func (u *ui) titleTreeRows(c *kanban.Card, now time.Time) []layout.Widget {
	k := u.k
	line := func(text string, at time.Time, sp unit.Sp, ink color.NRGBA, wide bool, gutter layout.Widget) layout.Widget {
		face := kit.Sans
		if wide {
			face = kit.Semi(kit.Sans)
		}
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(gutter),
				layout.Flexed(1, k.LblFill(text, sp, ink, face)),
				layout.Rigid(kit.HGap(10)),
				layout.Rigid(k.Lbl(ago(at, now), 11, kit.CText3, kit.Sans)))
		}
	}
	var rows []layout.Widget
	for i := len(c.Titles) - 1; i >= 0; i-- {
		t, cur := c.Titles[i], i == len(c.Titles)-1
		ink, dot := kit.CText2, kit.CText3
		if cur {
			ink, dot = kit.CText, kit.CAcc
		}
		rows = append(rows, line(t.Text, t.At, 13, ink, true, treeDot(dot)))
		for j := len(t.Topics) - 1; j >= 0; j-- {
			ink := kit.CText2
			if cur && j == len(t.Topics)-1 {
				ink = kit.CAccText // the work at hand
			}
			rows = append(rows, line(t.Topics[j].Text, t.Topics[j].At, 12, ink, false, treeBranch(j == 0)))
		}
	}
	return rows
}

// titleTree draws the whole tree.
func (u *ui) titleTree(gtx layout.Context, c *kanban.Card) layout.Dimensions {
	var kids []layout.FlexChild
	for _, w := range u.titleTreeRows(c, time.Now()) {
		kids = append(kids, layout.Rigid(w))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

// treeRowH is the height of a line of the tree.
const treeRowH = unit.Dp(22)

// treeDot is a title's dot, where its topics' line starts.
func treeDot(c color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		h, s := gtx.Dp(treeRowH), gtx.Dp(7)
		kit.FillRRect(gtx.Ops, image.Rect(0, (h-s)/2, s, (h-s)/2+s), s/2, c)
		return layout.Dimensions{Size: image.Pt(gtx.Dp(16), h)}
	}
}

// treeBranch joins a topic to its title; the last one ends the line.
func treeBranch(last bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		h, x, w := gtx.Dp(treeRowH), gtx.Dp(3), max(1, gtx.Dp(1))
		end := h
		if last {
			end = h/2 + w
		}
		kit.FillRRect(gtx.Ops, image.Rect(x, 0, x+w, end), 0, kit.CKeyRim)
		kit.FillRRect(gtx.Ops, image.Rect(x, h/2, gtx.Dp(14), h/2+w), 0, kit.CKeyRim)
		return layout.Dimensions{Size: image.Pt(gtx.Dp(20), h)}
	}
}

// titleChip is the session header's chip: the work at hand under c's title;
// a click shows or hides the tree under the header.
func (u *ui) titleChip(c *kanban.Card, act *func()) layout.Widget {
	id, label := c.ID, "Title history"
	if t := c.Topic(); t != "" {
		label = "Now: " + tgfmt.Clip(t, 60)
	}
	open := u.titlesOf == id
	return func(gtx layout.Context) layout.Dimensions {
		bg, ico := kit.CPanelCard, kit.IcoClock
		if open {
			bg = kit.CAccSoft
		}
		d, ok := u.k.Button(gtx, "pnTitles"+id, bg, kit.CHover, kit.RCtl, layout.Inset{Top: 3, Bottom: 3, Left: 8, Right: 8}, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(kit.Icon(12, kit.CAccText, ico)), layout.Rigid(kit.HGap(6)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.k.Label(gtx, label, 12, kit.CText2, kit.Medium(kit.Sans), 1)
				}))
		})
		u.k.Tip(gtx, "pnTitles"+id, d, "The card's titles so far and the work under each", false)
		if ok {
			*act = func() {
				u.titlesOf = id
				if open {
					u.titlesOf = ""
				}
				u.titleList.Position = layout.Position{}
			}
		}
		return d
	}
}

// titlePanel is the tree under the session's header, scrolling past 220dp.
func (u *ui) titlePanel(gtx layout.Context, c *kanban.Card) layout.Dimensions {
	return layout.Inset{Top: 10}.Layout(gtx, kit.Boxed(kit.CPane, kit.CLine, kit.RCard, layout.Inset{Top: 6, Bottom: 6, Left: 12, Right: 12}, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(220))
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		rows := u.titleTreeRows(c, time.Now())
		u.titleList.Axis = layout.Vertical
		return u.titleList.Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions { return rows[i](gtx) })
	}))
}
