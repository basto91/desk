package ui

import (
	"os"
	"strings"

	"gioui.org/layout"

	"github.com/lfdominguez/desk/internal/infra"
	"github.com/lfdominguez/desk/internal/orgs"
	"github.com/lfdominguez/desk/internal/ui/kit"
)

// servers_empty.go: the servers view while no session of its organization
// is open (infra's OnEmpty), which said "No session · pick a server in the
// sidebar" when the sidebar lists only servers with one: the server list in
// place, searched as typed, and what to do with no servers file yet.

// serversEmpty draws org's server list in the terminals' place. Shown anew
// (u.pickShown false last frame), its search starts empty with the
// keyboard, and whether the org has a servers file is read once.
func (u *ui) serversEmpty(gtx layout.Context, org string) layout.Dimensions {
	size := gtx.Constraints.Max
	if org != u.pickInline {
		u.pickInline = org
		u.pickQ.SetText("")
		u.pickSel, u.pickLast, u.pickFocus = 0, "", true
		u.pickNoFile = u.serversNoFile(org)
	}
	u.pickShown = true
	if u.pick != "" { // the picker over it shows the same rows, and takes their keys
		return layout.Dimensions{Size: size}
	}
	if u.cfg != nil { // Settings over it: drawn, but its keys and typing are Settings'
		gtx = gtx.Disabled()
	}
	k := u.k
	layout.N.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 48, Left: 16, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(560))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			gtx.Constraints.Max.Y -= gtx.Dp(48)
			list := func(gtx layout.Context) layout.Dimensions { return u.serverList(gtx, org, true) }
			if u.pickNoFile == "" {
				return list(gtx)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(kit.Boxed(kit.CPanelCard, kit.CRim, kit.RCtl, layout.Inset{Top: 10, Bottom: 10, Left: 12, Right: 12}, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return k.Label(gtx, "No servers file yet: New server makes "+u.pickNoFile+", or import your Ásbrú connections.", 12, kit.CText2, kit.Sans, 3)
						}),
						layout.Rigid(kit.HGap(10)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							d, ok := k.KBtn(gtx, "pickAsbru", kit.Secondary, "Import from Ásbrú", "")
							if ok {
								u.post = func() { u.openConfig(org); u.cfgGo(org, "servers") }
							}
							return d
						}))
				})),
				layout.Rigid(kit.VGap(14)),
				layout.Flexed(1, list))
		})
	})
	return layout.Dimensions{Size: size}
}

// exists is whether path names a file desk can stat.
func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// serversNoFile is where org's servers file goes while it has none, "" once
// it has one.
func (u *ui) serversNoFile(org string) string {
	if f := infra.ServersFile(orgs.Dir(u.root, org, "")); !exists(f) {
		return strings.Replace(f, u.home, "~", 1)
	}
	return ""
}

// serversReloaded is infra's word that org's servers file changed on disk
// by hand and was read again (OnServers): a toast, what's wrong in it when
// anything, and the list's no-file note anew.
func (u *ui) serversReloaded(org string, err error) {
	if u.pickInline == org {
		u.pickNoFile = u.serversNoFile(org)
	}
	if err != nil {
		u.showToast(org+"'s servers file: "+err.Error(), true)
		return
	}
	u.showToast("Reloaded "+org+"'s servers file", false)
}
