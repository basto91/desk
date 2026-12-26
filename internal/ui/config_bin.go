package ui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"gioui.org/layout"

	"github.com/lfdominguez/desk/internal/bin"
	"github.com/lfdominguez/desk/internal/orgs"
	"github.com/lfdominguez/desk/internal/ui/kit"
)

// The settings' Bin (a desk part: what desk removed, how long it is kept)
// and an organization's Remove page, which moves its .desk there.

// binLoad reads the bin into the settings: when they open and after each
// change, never per frame.
func (u *ui) binLoad() {
	s := u.cfg.set
	s.bin, s.binErr = desksBin().List()
	s.binArm, s.binDays = "", orgs.BinDays()
}

// binDays is the Bin part's days as typed: a whole number, 0 or more.
func binDays(d *cfgDialog) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(d.langs.ed("bin_days").Text()))
	if err != nil || n < 0 {
		return 0, fmt.Errorf("the bin keeps things a whole number of days, 0 for until you delete them")
	}
	return n, nil
}

// cfgReopen opens the settings again on page o's part sub, the organizations
// having changed, when nothing is unsaved; else it reads the bin again and
// says so. It says whether it opened them.
func (u *ui) cfgReopen(o, sub, done string) bool {
	if u.cfg != nil && u.cfg.total() > 0 {
		u.binLoad()
		u.showToast(done+": save or discard your changes to see it in the nav", false)
		return false
	}
	u.openConfig(o)
	if sub != "" {
		u.cfg.set.sub[u.cfg.org] = sub
	}
	u.binLoad()
	return true
}

// binWhat is what an item of kind was, as the Bin lists it.
func binWhat(kind string) string {
	if kind == bin.KindOrg {
		return "Organization"
	}
	return kind
}

// cfgBin is the Bin part: how many days it keeps things, then what it holds,
// newest first, each with Restore and Delete (armed, then for good).
func (u *ui) cfgBin(gtx layout.Context) layout.Dimensions {
	k, d, s := u.k, u.cfg, u.cfg.set
	days := s.binDays
	note := func(t string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions { return k.Label(gtx, t, 12, kit.CText3, kit.Sans, 0) })
	}
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(k.Lbl("Keep removed things for", 13, kit.CText, kit.Sans)), layout.Rigid(kit.HGap(10)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = gtx.Dp(70)
					return k.Field(d.langs.ed("bin_days"), "30", 0)(gtx)
				}),
				layout.Rigid(kit.HGap(10)), layout.Rigid(k.Lbl("days", 13, kit.CText, kit.Sans)))
		}),
		layout.Rigid(kit.VGap(6)),
		note("After that desk deletes them for good, checking at start and every hour. 0 keeps them until you delete them here. Saved with Save."),
		layout.Rigid(kit.VGap(20)),
	}
	if s.binErr != nil {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return k.Label(gtx, "The bin doesn't read: "+firstLine(s.binErr.Error()), 13, kit.CRed, kit.Sans, 0)
		}))
	} else if len(s.bin) == 0 {
		rows = append(rows, layout.Rigid(k.Lbl("The bin is empty.", 13, kit.CText3, kit.Sans)))
	}
	for _, it := range s.bin {
		rows = append(rows, layout.Rigid(u.binRow(it, days)), layout.Rigid(kit.VGap(8)))
	}
	return d.list.Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

// binRow is one item of the bin: what and where it was, when it goes, its
// buttons.
func (u *ui) binRow(it bin.Item, days int) layout.Widget {
	k, d, s := u.k, u.cfg, u.cfg.set
	when := "removed " + it.At.Local().Format("2 Jan 2006 15:04")
	if days > 0 {
		when += " · deleted for good " + bin.Expires(it, days).Local().Format("2 Jan 2006")
	}
	return kit.Boxed(kit.CPane, kit.CLine, kit.RCard, layout.Inset{Top: 10, Bottom: 10, Left: 12, Right: 12}, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(kit.Icon(16, kit.CText3, kit.IcoTrash)), layout.Rigid(kit.HGap(10)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(k.Lbl(binWhat(it.Kind)+" "+it.Name, 13, kit.CText, kit.Semi(kit.Sans))),
					layout.Rigid(k.Lbl(u.tilde(it.From)+" · "+when, 12, kit.CText3, kit.Sans)))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				dim, ok := k.KBtn(gtx, "binRestore"+it.ID, kit.Secondary, "Restore", "")
				if ok {
					d.act = func() { u.binRestore(it.ID) }
				}
				return dim
			}),
			layout.Rigid(kit.HGap(6)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				kind, label := kit.Ghost, "Delete"
				if s.binArm == it.ID {
					kind, label = kit.Danger, "Delete for good"
				}
				dim, ok := k.KBtn(gtx, "binDelete"+it.ID, kind, label, "")
				if ok {
					d.act = func() { u.binDelete(it.ID) }
				}
				return dim
			}))
	})
}

// binRestore is an item's Restore.
func (u *ui) binRestore(id string) {
	it, err := u.restoreBin(id)
	if err != nil {
		u.showToast(firstLine(err.Error()), true)
		return
	}
	if u.cfgReopen(cfgFolders, "bin", it.Name+" restored") {
		u.showToast(it.Name+" restored", false)
	}
}

// binDelete is an item's Delete: the first press arms it, the second
// deletes it for good.
func (u *ui) binDelete(id string) {
	s := u.cfg.set
	if s.binArm != id {
		s.binArm = id
		return
	}
	if err := desksBin().Delete(id); err != nil {
		u.showToast(firstLine(err.Error()), true)
	}
	u.binLoad()
}

// cfgRemove is an organization's Remove page: what removing it does, and
// the button (armed, then removing), off while it has cards or the
// settings have unsaved changes.
func (u *ui) cfgRemove(gtx layout.Context) layout.Dimensions {
	k, d, s := u.k, u.cfg, u.cfg.set
	org := d.org
	keep := "until you delete it there"
	if n := s.binDays; n > 0 {
		keep = fmt.Sprintf("for %d days, then it is deleted for good", n)
	}
	why := ""
	switch n := u.orgCardsKept(org); {
	case n > 0:
		why = fmt.Sprintf("%s has %d cards on the board or in the archive: delete them first. Its cards need its folder.", org, n)
	case d.total() > 0:
		why = "Save or discard your changes first."
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return k.Label(gtx, fmt.Sprintf("Removing %s moves its .desk folder (its desk.toml with the accounts, its drawings, servers file and logs) to desk's bin, so desk no longer lists it. Its folder %s and everything else in it stay as they are. Settings → Bin keeps it %s; Restore makes it an organization again.",
				org, u.tilde(orgs.Dir(u.root, org, "")), keep), 13, kit.CText2, kit.Sans, 0)
		}),
		layout.Rigid(kit.VGap(16)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0 // the button as wide as its words, not the page
			if why != "" {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return k.Label(gtx, why, 13, kit.COrange, kit.Sans, 0) }),
					layout.Rigid(kit.VGap(10)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						dim, _ := k.KBtn(gtx, "cfgRemoveOrg", kit.Off, "Remove "+org, "")
						return dim
					}))
			}
			kind, label := kit.Danger, "Remove "+org
			if s.binArm == "org:"+org {
				label = "Click again to remove " + org
			}
			dim, ok := k.KBtn(gtx, "cfgRemoveOrg", kind, label, "")
			if ok {
				d.act = func() { u.cfgRemoveOrg(org) }
			}
			return dim
		}))
}

// orgCardsKept is orgCards for the Remove page, counted once per board
// change: layout asks every frame.
func (u *ui) orgCardsKept(org string) int {
	s := u.cfg.set
	if s.cardsOrg != org || s.cardsGen != u.gen || !s.cardsRead {
		s.cardsOrg, s.cardsGen, s.cardsN, s.cardsRead = org, u.gen, u.orgCards(org), true
	}
	return s.cardsN
}

// cfgRemoveBtn is an organization page's Remove organization, in its
// header in the danger color so it is found from any part: it shows the
// Remove page, where removing is confirmed. None on desk's pages, nor on
// the Remove page itself.
func (u *ui) cfgRemoveBtn(gtx layout.Context) layout.Dimensions {
	d := u.cfg
	if d.org == cfgFolders || d.org == cfgKeys || d.page() == "remove" {
		return layout.Dimensions{}
	}
	return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		dim, ok := u.k.KBtn(gtx, "cfgRemoveHead", kit.Danger, "Remove organization", "")
		if ok {
			u.cfgGo(d.org, "remove")
		}
		return dim
	})
}

// cfgRemoveOrg is Remove's button: the first press arms it, the second
// removes org, opens the Bin and offers to undo.
func (u *ui) cfgRemoveOrg(org string) {
	s := u.cfg.set
	if s.binArm != "org:"+org {
		s.binArm = "org:" + org
		return
	}
	it, err := u.removeOrg(org)
	if err != nil && !errors.Is(err, bin.ErrLeft) {
		u.binLoad()
		u.showToast(firstLine(err.Error()), true)
		return
	}
	if err != nil { // in the bin all the same: Restore puts it back
		u.cfgReopen(cfgFolders, "bin", org+" removed")
		u.showToast(firstLine(err.Error()), true)
		return
	}
	u.cfgReopen(cfgFolders, "bin", org+" removed")
	u.showUndo(org+" moved to the bin", func() {
		if _, err := u.restoreBin(it.ID); err != nil {
			u.showToast(firstLine(err.Error()), true)
			return
		}
		if u.cfg != nil {
			u.cfgReopen(org, "", org+" restored")
		}
	})
}
