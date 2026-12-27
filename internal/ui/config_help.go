package ui

import (
	"image/color"
	"strings"

	"gioui.org/layout"

	"github.com/lfdominguez/desk/internal/ui/kit"
)

// docsSite is the documentation site the settings' "?" buttons open.
const docsSite = "https://desk.domivega.com/"

// cfgHelp is where the docs explain each settings part (its key in
// deskParts/orgParts, "keys" Keyboard shortcuts), a section of one
// ("part.section") or an account kind: a page path#anchor, as the site
// links it. TestCfgHelp checks every one against the compiled docs.
var cfgHelp = map[string]string{
	"general":          "orgs/settings#general",
	"ide":              "orgs/settings#ide",
	"ide.acp":          "sessions/editors#other-acp-clients",
	"folders":          "orgs/settings#search-folders",
	"telegram":         "orgs/settings#telegram",
	"telegram.bot":     "orgs/settings#bot",
	"telegram.account": "orgs/settings#your-account-for-setup",
	"telegram.theme":   "orgs/settings#theme",
	"telegram.orgs":    "orgs/settings#organizations",
	"diag":             "orgs/settings#diagnostics",
	"bin":              "orgs/settings#bin",
	"remove":           "orgs/settings#removing-an-organization",
	"keys":             "reference/keys",
	"accounts":         "orgs/settings#accounts",
	"workflow":         "orgs/workflow",
	"git":              "orgs/settings#git--review",
	"triggers":         "orgs/triggers",
	"models":           "orgs/models",
	"company":          "orgs/company",
	"servers":          "orgs/settings#servers",
	"me":               "orgs/settings#about-me",
	"kind.vault":       "orgs/vaults#adding-a-vault",
	"kind.github":      "orgs/accounts#the-kinds",
	"kind.jira":        "orgs/accounts#the-kinds",
	"kind.linear":      "orgs/accounts#the-kinds",
	"kind.bitbucket":   "orgs/accounts#the-kinds",
	"kind.gitlab":      "orgs/accounts#the-kinds",
	"kind.nagios":      "orgs/alerts",
	"kind.provider":    "orgs/models#adding-a-provider",
	"kind.trigger":     "orgs/triggers#what-each-watches",
	"accounts.token":   "orgs/accounts#tokens",
	"accounts.sign-in": "orgs/accounts#signing-in-with-github-or-gitlab",
}

// docsURL is ref (path#anchor) on the docs site.
func docsURL(ref string) string {
	p, a, _ := strings.Cut(ref, "#")
	u := docsSite + p + "/"
	if a != "" {
		u += "#" + a
	}
	return u
}

// cfgHelpBtn is the "?" that opens key's docs in the browser.
func (u *ui) cfgHelpBtn(key string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		ref := cfgHelp[key] // TestCfgHelp: every key a part, kind or section asks for is there
		k, id := u.k, "cfgHelp:"+key
		d, clicked := k.Button(gtx, id, color.NRGBA{}, kit.CHover, kit.RCtl, layout.UniformInset(3), kit.Icon(13, kit.CText3, kit.IcoHelp))
		k.Tip(gtx, id, d, "Open the docs", false)
		if clicked {
			openURL(docsURL(ref))
		}
		return d
	}
}

// helped is w with key's "?" after it.
func (u *ui) helped(key string, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(w), layout.Rigid(kit.HGap(4)), layout.Rigid(u.cfgHelpBtn(key)))
	}
}
