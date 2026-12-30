package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/template"

	"github.com/lfdominguez/desk/internal/orgs"
)

// TestTelegramThemePart: Settings' Theme offers desk's themes and the
// user's own, names the files that didn't load, previews the one picked,
// and saves it and each organization's into [telegram]; the phone then
// lays an organization's messages out in its own.
func TestTelegramThemePart(t *testing.T) {
	h := newHarness(t)
	settingsFile(t, "[telegram]\ntoken = \"T0K\"\nchat_id = 42\n[telegram.orgs.Acme]\nchat_id = -100\nchannel = 5\naccess_hash = 6\n[telegram.orgs.Globex]\ntheme = \"gone\"\n")
	dir := tgThemeDir()
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "mine.tmpl"), []byte(`{{define "header"}}MINE {{.Title}}{{end}}`), 0o600)
	os.WriteFile(filepath.Join(dir, "Bad.tmpl"), []byte(`x`), 0o600)
	h.u.openConfig(cfgFolders)
	h.u.cfg.set.sub[cfgFolders] = "telegram"
	sz, all, w := cfgHarness(h)
	h.draw(sz, w)
	d := h.u.cfg
	if got := strings.Join(d.tgPick.names, " "); got != "ficha compact minimal mine" {
		t.Fatalf("names %q", got)
	}
	if !h.has("Theme") || !h.has("telegram-themes/Bad.tmpl: name it") || !h.has("gone (missing)") || d.tgPick.prevKey != "ficha" {
		t.Fatalf("part: preview %q", d.tgPick.prevKey)
	}
	d.tgPick.bad[""] = "permission denied" // the folder itself unreadable
	h.draw(sz, w)
	if !h.has("telegram-themes: permission denied") {
		t.Fatal("the folder's error")
	}
	pick := d.tgPick
	d.tgPick = nil // not read yet: no part
	h.draw(sz, w)
	if h.has("telegram-themes: permission denied") {
		t.Fatal("drawn without themes")
	}
	d.tgPick = pick
	delete(pick.bad, "")
	h.draw(sz, w)
	h.clickIn(sz, all, w, "tgTheme1") // compact
	h.clickIn(sz, all, w, tgOrgChoice("Acme")+"4")
	h.clickIn(sz, all, w, tgOrgChoice("Globex")+"0") // default: none of its own
	h.draw(sz, w)
	if d.tgPick.prevKey != "compact" || !strings.Contains(d.tgPick.prev, "🔐 **Permission**") {
		t.Fatalf("preview %q: %q", d.tgPick.prevKey, d.tgPick.prev)
	}
	h.u.saveConfig()
	tg := orgs.TelegramSettings()
	if a := tg.Orgs["Acme"]; d.err != "" || tg.Theme != "compact" || a.Theme != "mine" || tg.Orgs["Globex"].Theme != "" ||
		a.Chat != -100 || a.Channel != 5 || a.Access != 6 {
		t.Fatalf("%q %+v", d.err, tg)
	}
	h.u.openConfig(cfgFolders) // reads back as saved
	if n := h.u.cfg.changes(); n != 0 || h.u.cfg.phone.text("theme") != "compact" || h.u.cfg.tgacct.text("theme.Acme") != "mine" {
		t.Fatalf("reopened: %d changes", n)
	}
	h.u.phone = &phoneState{}
	h.u.phoneApply(orgs.PhoneSettings())
	if s := h.u.tgMD("Acme", &tgMsg{Kind: "header", Title: "T"}); s != "MINE T" {
		t.Fatalf("Acme %q", s)
	}
	for _, org := range []string{"Globex", "Umbrella"} { // none of its own: the theme for all
		if name, th := h.u.tgThemeOf(org); name != "compact" || th != tgBuiltins["compact"] {
			t.Fatalf("%s %q", org, name)
		}
	}
}

// TestTgChoices: a saved theme lights its chip, none lights the none
// one, and one no theme has any more is a chip of its own.
func TestTgChoices(t *testing.T) {
	known := []string{"default", "ficha", "mine"}
	for _, c := range []struct {
		cur, none, names string
		i                int
	}{{"mine", "default", "default ficha mine", 2}, {"", "default", "default ficha mine", 0}, {"", "ficha", "default ficha mine", 1}, {"gone", "default", "default ficha mine gone (missing)", 3}} {
		names, i := tgChoices(known, c.cur, c.none)
		if strings.Join(names, " ") != c.names || i != c.i {
			t.Errorf("%+v: %q %d", c, names, i)
		}
	}
	if tint := tgMissingTint(known); tint(2).A != 0 || tint(3).A == 0 {
		t.Fatal("tint")
	}
}

// TestTgPreview: the preview is a header and a permission request in the
// theme, a footer as italics, made once per theme.
func TestTgPreview(t *testing.T) {
	p := &tgPick{names: tgThemeNames}
	s := p.preview("ficha")
	if !strings.HasPrefix(s, "### Fix login") || !strings.Contains(s, "\n\n---\n\n### Permission needed") || strings.Contains(s, "<footer>") {
		t.Fatalf("%q", s)
	}
	mine, err := tgTheme("mine", `{{define "header"}}MINE{{end}}`)
	if err != nil {
		t.Fatal(err)
	}
	if p := (&tgPick{mine: map[string]*template.Template{"mine": mine}}); !strings.HasPrefix(p.preview("mine"), "MINE\n\n---\n\n### Permission needed") {
		t.Fatalf("mine %q", p.prev)
	}
	p.prev = "kept"
	if p.preview("ficha") != "kept" || p.preview("minimal") == "kept" {
		t.Fatal("not cached per theme")
	}
}

// TestTgOrgChoice: two organizations' theme chips never share a button,
// Acme's tenth and Acme1's first included.
func TestTgOrgChoice(t *testing.T) {
	if a, b := tgOrgChoice("Acme")+"10", tgOrgChoice("Acme1")+"0"; a == b {
		t.Fatalf("both %q", a)
	}
}
