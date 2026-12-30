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
			n := 0
			for _, p := range parts {
				if p != "" {
					keep = append(keep, p)
					n += len(p) + len(sep)
				}
			}
			if n > tgOutMax+len(sep) { // weighed before strings.Join makes it
				return "", errTgLong
			}
			return strings.Join(keep, sep), nil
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
		// Their input is weighed first (tgArgsFit, tgFormatFits), so what
		// they make is bounded before it is made; the escapers never write
		// less than they read.
		"print":    tgMaker(fmt.Sprint),
		"println":  tgMaker(fmt.Sprintln),
		"html":     tgMaker(template.HTMLEscaper),
		"js":       tgMaker(template.JSEscaper),
		"urlquery": tgMaker(template.URLQueryEscaper),
		"printf": func(f string, a ...any) (string, error) {
			if !tgFormatFits(f, a) {
				return "", errTgLong
			}
			return tgCapped(fmt.Sprintf(f, a...))
		},
	})
	if _, err := t.Parse(text); err != nil {
		return nil, err
	}
	return t, tgBound(t)
}

// tgMaker is mk held to tgOutMax: its arguments weighed before it runs,
// what it made after.
func tgMaker(mk func(...any) string) func(...any) (string, error) {
	return func(a ...any) (string, error) {
		if !tgArgsFit(a) {
			return "", errTgLong
		}
		return tgCapped(mk(a...))
	}
}

// tgArgsFit is whether a's values, as text, add up to at most tgOutMax.
// A string is weighed by its length; anything else is already held in
// memory, so printing it costs about what it holds.
func tgArgsFit(a []any) bool {
	n := 0
	for _, x := range a {
		if s, ok := x.(string); ok {
			n += len(s)
		} else {
			n += len(fmt.Sprint(x))
		}
		if n > tgOutMax {
			return false
		}
	}
	return true
}

// tgFmtMax is the most a printf may be expected to make before its
// result is checked against tgOutMax.
const tgFmtMax = 4 << 20

// tgFormatFits is whether Sprintf(f, a...) can't make more than tgFmtMax:
// fmt makes the whole text before anything checks it, so 4000 wide verbs
// ("%999999[1]s") would take gigabytes. Each verb is counted at its width
// and precision plus four times the longest argument (%q, %x) and a
// number's digits; a width or precision taken from an argument ("*") is
// refused.
func tgFormatFits(f string, a []any) bool {
	longest := 0
	for _, x := range a {
		if s, ok := x.(string); ok {
			longest = max(longest, len(s))
		} else {
			longest = max(longest, len(fmt.Sprint(x)))
		}
	}
	n := len(f)
	for i := 0; i < len(f); i++ {
		if f[i] != '%' {
			continue
		}
		for i++; i < len(f) && f[i] != '%' && !tgVerb(f[i]); i++ {
			switch c := f[i]; {
			case c == '*':
				return false
			case c >= '0' && c <= '9':
				w := 0
				for ; i < len(f) && f[i] >= '0' && f[i] <= '9'; i++ {
					w = min(w*10+int(f[i]-'0'), tgFmtMax+1)
				}
				i--
				n += w
			}
		}
		n += 4*longest + 400
		if n > tgFmtMax {
			return false
		}
	}
	return true
}

// tgVerb is whether c ends a printf directive: a letter.
func tgVerb(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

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
	err = t.ExecuteTemplate(&b, kind, tgClipLists(m))
	return strings.TrimSpace(b.String()), err
}

// tgClipLists is m with each of its lists (an Ask's too) cut to
// tgRangeRuns items: tgBound counts every range at that many runs, so
// longer lists under nested ranges would do far more work than it
// allowed (four ranges over 80 links, 80⁴ runs).
func tgClipLists(m *tgMsg) *tgMsg {
	if m == nil {
		return nil
	}
	c := *m
	c.Fields = m.Fields[:min(len(m.Fields), tgRangeRuns)]
	c.Links = m.Links[:min(len(m.Links), tgRangeRuns)]
	c.Questions = nil
	for _, q := range m.Questions[:min(len(m.Questions), tgRangeRuns)] {
		q.Options = q.Options[:min(len(q.Options), tgRangeRuns)]
		c.Questions = append(c.Questions, q)
	}
	c.Ask = tgClipLists(m.Ask)
	return &c
}

// tgShown is s with every command or diff of m it doesn't show whole
// added as a code block: a button never approves what the message
// doesn't show.
func tgShown(s string, m *tgMsg) string {
	for _, c := range tgCodes(m) {
		if f := tgfmt.Fence(c.Lang, c.Text); !strings.Contains(s, f) {
			s += "\n\n" + f
		}
	}
	return s
}

// tgShows is whether s shows every command or diff of m whole, as the
// fence makes it; a message that can't is sent without its buttons.
func tgShows(s string, m *tgMsg) bool {
	for _, c := range tgCodes(m) {
		if !strings.Contains(s, tgfmt.Fence(c.Lang, c.Text)) {
			return false
		}
	}
	return true
}

// tgCodes are the commands and diffs m and its request carry.
func tgCodes(m *tgMsg) []*tgCode {
	var cs []*tgCode
	for _, x := range []*tgMsg{m, m.Ask} {
		if x != nil && x.Code != nil && strings.TrimSpace(x.Code.Text) != "" {
			cs = append(cs, x.Code)
		}
	}
	return cs
}

// tgSendMax is what Telegram takes in one message, in UTF-16 units.
const tgSendMax = 32768

// tgFits is whether s goes in one message.
func tgFits(s string) bool { return tgfmt.Len(s) <= tgSendMax }

// tgRender is m laid out by theme t (nil: the default); a kind t lacks
// or fails at is the default's.
func tgRender(t *template.Template, m *tgMsg) string {
	s, _ := tgLay(t, m)
	return s
}

// tgLay is tgRender with t's failure, if it failed. A layout too long for
// one message is a failure too; when even the default's is, the title
// and m's commands stand alone, and past that the title says to answer
// in desk (tgShows is then false: no buttons go with it).
func tgLay(t *template.Template, m *tgMsg) (string, error) {
	var failed error
	if t != nil && t != tgFicha && t.Lookup(m.Kind) != nil {
		var s string
		if s, failed = tgRun(t, m.Kind, m); failed == nil {
			if s = tgShown(s, m); tgFits(s) {
				return s, nil
			}
			failed = errTgSend
		}
	}
	var b tgCap
	if err := tgFicha.ExecuteTemplate(&b, m.Kind, m); err != nil {
		if !errors.Is(err, errTgLong) {
			telemetry.Report("telegram theme", err)
		}
	} else if s := tgShown(strings.TrimSpace(b.String()), m); tgFits(s) {
		return s, failed
	}
	if s := tgShown(m.Title, m); tgFits(s) {
		return s, failed
	}
	return strings.TrimSpace(m.Title + "\n\n_Too long to show here: answer it in desk._"), failed
}

// errTgSend is a layout too long for one Telegram message.
var errTgSend = fmt.Errorf("wrote over %d characters, more than one message takes", tgSendMax)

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
