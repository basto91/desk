package ui

import (
	"cmp"
	"image"
	"image/color"
	"maps"
	"slices"
	"strings"
	"text/template"

	"gioui.org/layout"

	"github.com/lfdominguez/desk/internal/ui/kit"
)

// Settings' Telegram theme: the theme every message takes, a preview of
// it, and each organization's own. The themes are read once, as the page
// opens (tgPick).

// tgPick is the themes Settings offers: desk's own, then the user's that
// load, and why the others don't.
type tgPick struct {
	names   []string
	mine    map[string]*template.Template
	bad     map[string]string
	prevKey string // the theme previewed, prev its text
	prev    string
}

// loadTgPick reads the user's themes for the page.
func loadTgPick() *tgPick {
	mine, bad := tgLoadThemes(tgThemeDir())
	return &tgPick{names: append(slices.Clone(tgThemeNames), slices.Sorted(maps.Keys(mine))...), mine: mine, bad: bad}
}

// theme is name's template, nil for the default or one gone.
func (p *tgPick) theme(name string) *template.Template {
	if t := p.mine[name]; t != nil {
		return t
	}
	return tgBuiltins[name]
}

// preview is what a topic's header and a permission request look like in
// theme name, as desk's window shows Markdown (a footer in italics).
func (p *tgPick) preview(name string) string {
	if p.prevKey == name && p.prev != "" {
		return p.prev
	}
	t, ms := p.theme(name), tgTrial()
	var parts []string
	for _, m := range []*tgMsg{ms[0], ms[3]} {
		s := tgRender(t, m)
		s = strings.NewReplacer("<footer>", "_", "</footer>", "_").Replace(s)
		parts = append(parts, s)
	}
	p.prevKey, p.prev = name, strings.Join(parts, "\n\n---\n\n")
	return p.prev
}

// cfgTgTheme is the Theme section: a choice of theme, the ones that
// didn't load, the preview, then a choice per organization.
func (u *ui) cfgTgTheme(gtx layout.Context) layout.Dimensions {
	k, d := u.k, u.cfg
	p := d.tgPick
	if p == nil {
		return layout.Dimensions{}
	}
	ed := d.phone.ed("theme")
	names, cur := tgChoices(p.names, ed.Text(), "")
	kids := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.choice(gtx, "tgTheme", names, cur, tgMissingTint(p.names), func(i int) {
				if i < len(p.names) {
					ed.SetText(p.names[i])
				}
			})
		}),
	}
	for _, name := range slices.Sorted(maps.Keys(p.bad)) {
		line := "telegram-themes/" + name + ".tmpl: " + firstLine(p.bad[name])
		if name == "" {
			line = "telegram-themes: " + firstLine(p.bad[name])
		}
		kids = append(kids, layout.Rigid(kit.VGap(6)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return k.Label(gtx, line, 12, kit.CRedText, kit.Sans, 0)
		}))
	}
	kids = append(kids, layout.Rigid(kit.VGap(12)), layout.Rigid(kit.Boxed(kit.CPanelCard, kit.CLine, kit.RCard, layout.UniformInset(12), func(gtx layout.Context) layout.Dimensions {
		return u.markdown(gtx, "tgPreview", p.preview(cmp.Or(ed.Text(), tgDefault))) // a missing theme's messages go in the default
	})))
	if len(u.orgList) > 0 {
		kids = append(kids, layout.Rigid(kit.VGap(12)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.tgOrgThemes(gtx, p)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

// tgOrgThemes is a theme per organization, "default" the one above.
func (u *ui) tgOrgThemes(gtx layout.Context, p *tgPick) layout.Dimensions {
	k, d := u.k, u.cfg
	known := append([]string{tgOrgDefault}, p.names...)
	var rows []layout.FlexChild
	for _, org := range u.orgList {
		ed := d.tgacct.ed("theme." + org)
		names, cur := tgChoices(known, ed.Text(), tgOrgDefault)
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(140), gtx.Dp(140)
						return k.Label(gtx, org, 13, kit.CText, kit.Sans, 1)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min = image.Point{}
						return u.choice(gtx, tgOrgChoice(org), names, cur, tgMissingTint(known), func(i int) {
							switch {
							case i == 0:
								ed.SetText("")
							case i < len(known):
								ed.SetText(known[i])
							}
						})
					}))
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

// tgOrgChoice is org's chip row id: choice appends the index, so the name
// is closed off, or Acme's tenth chip and Acme1's first would be one button.
func tgOrgChoice(org string) string { return "tgThemeOrg:" + org + ":" }

// tgChoices are the chips for a saved theme cur among known ("" lights
// the one named none, else the first): a name no theme has any more is a
// chip of its own, lit and marked missing, rather than lighting another.
func tgChoices(known []string, cur, none string) ([]string, int) {
	switch i := slices.Index(known, cur); {
	case cur == "":
		return known, max(slices.Index(known, none), 0)
	case i >= 0:
		return known, i
	}
	return append(slices.Clone(known), cur+" (missing)"), len(known)
}

// tgMissingTint colors the missing chip, the one past known.
func tgMissingTint(known []string) func(int) color.NRGBA {
	return func(i int) color.NRGBA {
		if i >= len(known) {
			return kit.CRedText
		}
		return color.NRGBA{}
	}
}
