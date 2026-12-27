package ui

import (
	"cmp"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"text/template"

	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/links"
	"github.com/lfdominguez/desk/internal/orgs"

	"github.com/lfdominguez/desk/internal/telemetry"
	"github.com/lfdominguez/desk/internal/tgfmt"
)

// Desk Control's messages are tgMsgs laid out by a theme: a text/template
// file with one template per kind (tgKinds). Values reach a template
// already masked and escaped, so a theme can't leak what Redact hides.

// tgKinds are the message kinds a theme lays out.
var tgKinds = []string{"notice", "header", "permission", "question", "approval"}

// tgThemeFiles are desk's own themes.
//
//go:embed tgthemes/*.tmpl
var tgThemeFiles embed.FS

// tgDefault is the theme every other falls back to, kind by kind.
const tgDefault = "ficha"

// tgMsg is one message for a theme: Kind names its template; the rest is
// Markdown, escaped by whoever made it ("" when it has none).
type tgMsg struct {
	Kind      string
	Title     string
	Fields    []tgField
	Links     []tgField // a card's links, also among its Fields
	Card      *tgCard
	Code      *tgCode
	Questions []tgQuestion
	Said      string
	Foot      string
	Ask       *tgMsg // a notice's request, laid out by its own kind
}

// tgCard is a message's card, each value escaped.
type tgCard struct{ Key, Org, Title, Status, Emoji, Column, Session string }

// tgCode is a command or diff, masked, not escaped: a fence keeps it.
type tgCode struct{ Lang, Text string }

// tgQuestion is one question of an interview, with its options.
type tgQuestion struct {
	Text    string
	Options []tgOption
}

// tgOption is a question's option and its description.
type tgOption struct{ Label, Desc string }

// F is field label's value, "" when m has none: a theme picks fields by
// name.
func (m *tgMsg) F(label string) string {
	for _, f := range m.Fields {
		if f.K == label {
			return f.V
		}
	}
	return ""
}

// tgTheme parses a theme's text and checks it can't run away (tgBound);
// its templates can call render (a template of the theme by name,
// trimmed), msg (a notice's request by its Kind), join (the non-empty
// parts with sep between), fence, inc and trimEmpty.
func tgTheme(name, text string) (*template.Template, error) {
	var t *template.Template
	render := func(name string, data any) (string, error) {
		var b tgCap
		err := t.ExecuteTemplate(&b, name, data)
		return strings.TrimSpace(b.String()), err // tgCap holds it to tgOutMax
	}
	t = template.New(name).Option("missingkey=error").Funcs(template.FuncMap{
		"render": render,
		"msg": func(m *tgMsg) (string, error) {
			if m == nil {
				return "", nil
			}
			if !slices.Contains(tgAsks, m.Kind) { // what tgBound counts msg as
				return "", fmt.Errorf("msg lays out a request, not a %s", m.Kind)
			}
			return render(m.Kind, m)
		},
		"join": func(sep string, parts ...string) (string, error) {
			var keep []string
			for _, p := range parts {
				if p != "" {
					keep = append(keep, p)
				}
			}
			return tgCapped(strings.Join(keep, sep))
		},
		"fence": func(c *tgCode) string {
			if c == nil {
				return ""
			}
			return tgfmt.Fence(c.Lang, c.Text)
		},
		"inc": func(i int) int { return i + 1 },
		// trimEmpty drops a wrapper left around nothing ("__" of an empty italic).
		"trimEmpty": func(s string) string {
			if strings.Trim(s, "_*`") == "" {
				return ""
			}
			return s
		},
		// Go's own text makers, each held to tgOutMax: a string passed down
		// doubled at every call, or a wide verb ("%0999999d"), would add up.
		"print":    func(a ...any) (string, error) { return tgCapped(fmt.Sprint(a...)) },
		"println":  func(a ...any) (string, error) { return tgCapped(fmt.Sprintln(a...)) },
		"printf":   func(f string, a ...any) (string, error) { return tgCapped(fmt.Sprintf(f, a...)) },
		"html":     func(a ...any) (string, error) { return tgCapped(template.HTMLEscaper(a...)) },
		"js":       func(a ...any) (string, error) { return tgCapped(template.JSEscaper(a...)) },
		"urlquery": func(a ...any) (string, error) { return tgCapped(template.URLQueryEscaper(a...)) },
	})
	if _, err := t.Parse(text); err != nil {
		return nil, err
	}
	return t, tgBound(t)
}

// tgCapped is s, or an error past tgOutMax.
func tgCapped(s string) (string, error) {
	if len(s) > tgOutMax {
		return "", errTgLong
	}
	return s, nil
}

// tgAsks are the kinds a notice's request (msg) can be.
var tgAsks = []string{"permission", "question"}

// tgBuiltin is desk's own theme name, parsed; it panics on a broken one,
// which tests catch.
func tgBuiltin(name string) *template.Template {
	b, err := tgThemeFiles.ReadFile("tgthemes/" + name + ".tmpl")
	if err != nil {
		panic(err)
	}
	t, err := tgTheme(name, string(b))
	if err != nil {
		panic(err)
	}
	return t
}

// tgFicha is the default theme, parsed once.
var tgFicha = tgBuiltin(tgDefault)

// tgBuiltins are desk's own themes by name.
var tgBuiltins = map[string]*template.Template{tgDefault: tgFicha, "compact": tgBuiltin("compact"), "minimal": tgBuiltin("minimal")}

// tgOrgDefault is an organization's choice of the theme for all, in
// Settings; no theme may take its name.
const tgOrgDefault = "default"

// tgThemeNames are the themes to choose from, desk's own first.
var tgThemeNames = []string{tgDefault, "compact", "minimal"}

// tgThemeMax is the largest theme file desk reads.
const tgThemeMax = 64 << 10

// tgThemeName is what a theme's file may be called (without .tmpl).
var tgThemeName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// tgThemeDir is where the user's own themes live: telegram-themes beside
// settings.toml.
func tgThemeDir() string {
	return filepath.Join(filepath.Dir(orgs.SettingsFile()), "telegram-themes")
}

// tgLoadThemes reads dir's .tmpl files: the themes that parse, and why
// each other one doesn't. No folder is no themes.
//
// ponytail: read at start and after Settings' Save (phoneApply), not on
// every change to the files; watching the folder would pick edits up live.
func tgLoadThemes(dir string) (map[string]*template.Template, map[string]string) {
	themes, errs := map[string]*template.Template{}, map[string]string{}
	es, err := os.ReadDir(dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			errs[""] = err.Error()
		}
		return themes, errs
	}
	for _, e := range es {
		name, ok := strings.CutSuffix(e.Name(), ".tmpl")
		if !ok || e.IsDir() {
			continue
		}
		if err := tgLoadTheme(themes, dir, name); err != nil {
			errs[name] = err.Error()
		}
	}
	return themes, errs
}

// tgLoadTheme parses dir's name.tmpl into themes.
func tgLoadTheme(themes map[string]*template.Template, dir, name string) error {
	switch {
	case !tgThemeName.MatchString(name):
		return errors.New("name it with lowercase letters, digits, - and _")
	case tgBuiltins[name] != nil || name == tgOrgDefault:
		return errors.New("desk's own theme has that name")
	}
	b, err := tgRead(filepath.Join(dir, name+".tmpl"))
	if err != nil {
		return err
	}
	t, err := tgTheme(name, string(b))
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(tgKinds, func(k string) bool { return t.Lookup(k) != nil }) {
		return fmt.Errorf("defines none of %s", strings.Join(tgKinds, ", "))
	}
	for _, m := range tgTrial() { // a theme that fails on desk's own messages never goes live
		if t.Lookup(m.Kind) != nil {
			if _, err := tgRun(t, m.Kind, m); err != nil {
				return fmt.Errorf("%s: %w", m.Kind, err)
			}
		}
	}
	themes[name] = t
	return nil
}

// tgRead is file f's text: a regular file (a FIFO would block the read,
// /dev/zero never end it), at most tgThemeMax.
func tgRead(f string) ([]byte, error) {
	if st, err := os.Stat(f); err != nil {
		return nil, err
	} else if !st.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	r, err := os.Open(f)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, tgThemeMax+1))
	if err == nil && len(b) > tgThemeMax {
		err = fmt.Errorf("over %d KB", tgThemeMax>>10)
	}
	return b, err
}

// tgThemes loads the user's themes into the phone, telling once about
// each that doesn't load.
func (u *ui) tgThemes() {
	if u.phone == nil {
		return
	}
	themes, errs := tgLoadThemes(tgThemeDir())
	u.phone.themes, u.phone.failed = themes, map[string]bool{}
	var bad []string
	for _, name := range slices.Sorted(maps.Keys(errs)) {
		bad = append(bad, cmp.Or(name, "the folder")+": "+firstLine(errs[name]))
	}
	if len(bad) > 0 { // one toast, as a second would hide the first
		u.showToast("Telegram themes not loaded · "+strings.Join(bad, " · "), true)
	}
}

// tgThemeOf is the theme org's messages take and its name: the
// organization's own when it loads, else settings.toml's [telegram]
// theme, the user's or desk's; nil (the default) when unset or unknown.
func (u *ui) tgThemeOf(org string) (string, *template.Template) {
	if u.phone == nil {
		return "", nil
	}
	if name := u.phone.orgTheme[org]; name != "" {
		if t := u.tgNamed(name); t != nil {
			return name, t
		}
	}
	return u.phone.theme, u.tgNamed(u.phone.theme)
}

// tgNamed is theme name, the user's or desk's; nil when there's none.
func (u *ui) tgNamed(name string) *template.Template {
	if t := u.phone.themes[name]; t != nil {
		return t
	}
	return tgBuiltins[name]
}

// tgMD is m laid out in org's theme; a theme that fails is told once, and
// its messages go in the default's.
func (u *ui) tgMD(org string, m *tgMsg) string {
	name, t := u.tgThemeOf(org)
	s, err := tgLay(t, m)
	if err != nil && u.phone != nil && !u.phone.failed[name] {
		if u.phone.failed == nil {
			u.phone.failed = map[string]bool{}
		}
		u.phone.failed[name] = true
		u.showToast("Telegram theme "+name+" failed, sent as "+tgDefault+": "+firstLine(err.Error()), true)
	}
	return s
}

// tgOutMax is the most one message's layout may write.
const tgOutMax = 64 << 10

// errTgLong is a theme that wrote too much.
var errTgLong = fmt.Errorf("wrote over %d KB", tgOutMax>>10)

// tgCap is a builder that refuses to grow past tgOutMax.
type tgCap struct{ strings.Builder }

func (c *tgCap) Write(p []byte) (int, error) {
	if c.Len()+len(p) > tgOutMax {
		return 0, errTgLong
	}
	return c.Builder.Write(p)
}

// tgRun executes t's kind on m; a panic (an index out of range, say) is
// its error, not desk's crash.
func tgRun(t *template.Template, kind string, m *tgMsg) (s string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	var b tgCap
	err = t.ExecuteTemplate(&b, kind, m)
	return strings.TrimSpace(b.String()), err
}

// tgShown is s with every command or diff of m it leaves out added as a
// code block: a button never approves what the message doesn't show.
func tgShown(s string, m *tgMsg) string {
	for _, x := range []*tgMsg{m, m.Ask} {
		if x != nil && x.Code != nil && strings.TrimSpace(x.Code.Text) != "" && !strings.Contains(s, x.Code.Text) {
			s += "\n\n" + tgfmt.Fence(x.Code.Lang, x.Code.Text)
		}
	}
	return s
}

// tgRender is m laid out by theme t (nil: the default); a kind t lacks
// or fails at is the default's.
func tgRender(t *template.Template, m *tgMsg) string {
	s, _ := tgLay(t, m)
	return s
}

// tgLay is tgRender with t's failure, if it failed.
func tgLay(t *template.Template, m *tgMsg) (string, error) {
	var failed error
	if t != nil && t != tgFicha && t.Lookup(m.Kind) != nil {
		var s string
		if s, failed = tgRun(t, m.Kind, m); failed == nil {
			return tgShown(s, m), nil
		}
	}
	var b strings.Builder
	if err := tgFicha.ExecuteTemplate(&b, m.Kind, m); err != nil {
		telemetry.Report("telegram theme", err)
		return m.Title, failed
	}
	return strings.TrimSpace(b.String()), failed
}

// tgTrial is one message of each kind, as desk makes them for card
// DESK-1: what a theme is tried on as it loads.
func tgTrial() []*tgMsg {
	c := &kanban.Card{Num: 1, Title: "Fix login", Org: "Acme", Status: kanban.StatusWaiting, Links: []kanban.Link{{URL: "https://github.com/globex-org/web/pull/12", Kind: links.KindGitHubPR, Ref: "PR 12", State: "approved"}}}
	perm := cardMsg("permission", c, "")
	perm.Fields = []tgField{{"Card", "`DESK-1` · Fix login"}, {"Tool", "Bash"}, {"Why", "run the migration"}}
	perm.Title, perm.Code = "Permission needed", &tgCode{"sh", "make migrate"}
	q := cardMsg("question", c, "")
	q.Title, q.Foot, q.Questions = "Question", "Reply", []tgQuestion{{"Base", []tgOption{{"main", "next"}, {"dev", ""}}}}
	head := cardMsg("header", c, "Review")
	head.Fields = append(head.Fields, tgField{"Session", "$0.50 · 3 turns"})
	head.Card.Session = "$0.50 · 3 turns"
	notice := cardMsg("notice", c, "Review")
	notice.Said, notice.Foot = "done", "Reply to this message to answer"
	ask := cardMsg("notice", c, "Review")
	ask.Ask = perm
	appr := &tgMsg{Kind: "approval", Title: "Permission needed", Fields: []tgField{{"Tab", "web"}, {"Host", "`db1`"}, {"Why", "check"}}, Code: &tgCode{"sh", "df -h"}}
	return []*tgMsg{head, notice, ask, perm, q, appr}
}
