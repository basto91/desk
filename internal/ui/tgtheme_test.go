package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"text/template"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/infra"
	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/orgs"
)

// TestTgSheet: a sheet's heading over its fields, empty ones left out;
// none without a title.
func TestTgSheet(t *testing.T) {
	m := &tgMsg{Kind: "header", Title: "Fix login", Fields: []tgField{{"Card", "`DESK-1`"}, {"Why", ""}, {"Tool", "Bash"}}}
	if s := tgRender(nil, m); s != "### Fix login\n\n- **Card** `DESK-1`\n- **Tool** Bash" {
		t.Fatalf("%q", s)
	}
	m.Title = ""
	if s := tgRender(nil, m); s != "- **Card** `DESK-1`\n- **Tool** Bash" {
		t.Fatalf("%q", s)
	}
}

// TestTgQuestions: each question in bold, its options numbered with their
// descriptions, a blank line between questions, the footer last.
func TestTgQuestions(t *testing.T) {
	type opt = struct {
		Label       string `json:"label"`
		Description string `json:"description"`
	}
	qs := []claude.Question{{Question: "Base", Options: []opt{{Label: "main", Description: "next release"}, {Label: "dev"}}}, {Question: "Draft", Options: []opt{{Label: "yes"}}}}
	m := &tgMsg{Kind: "question", Questions: askQuestions(qs), Foot: "Reply"}
	if s := tgRender(nil, m); s != "**Base**\n\n1. main · _next release_\n2. dev\n\n**Draft**\n\n1. yes\n\n<footer>Reply</footer>" {
		t.Fatalf("%q", s)
	}
}

// TestTgNotice: a notice's request goes after its sheet, a divider
// between; without one, what Claude said and the footer.
func TestTgNotice(t *testing.T) {
	ask := &tgMsg{Kind: "permission", Title: "Permission needed", Code: &tgCode{"sh", "ls"}}
	m := &tgMsg{Kind: "notice", Title: "T", Ask: ask}
	if s := tgRender(nil, m); s != "### T\n\n---\n\n### Permission needed\n\n```sh\nls\n```" {
		t.Fatalf("%q", s)
	}
	m.Ask, m.Said, m.Foot = nil, "done", "Reply"
	if s := tgRender(nil, m); s != "### T\n\n---\n\n**Claude**\n\ndone\n\n<footer>Reply</footer>" {
		t.Fatalf("%q", s)
	}
}

// TestTgFallback: a theme lacking a kind, or failing at it, gives the
// default's.
func TestTgFallback(t *testing.T) {
	th, err := tgTheme("x", `{{define "header"}}{{.Nope}}{{end}}`)
	if err != nil {
		t.Fatal(err)
	}
	m := &tgMsg{Kind: "header", Title: "T"}
	if s := tgRender(th, m); s != "### T" {
		t.Fatalf("%q", s)
	}
	m.Kind = "approval"
	if s := tgRender(th, m); s != "### T" {
		t.Fatalf("%q", s)
	}
}

// TestTgThemesBuilt: every built-in theme parses and lays out every kind.
func TestTgThemesBuilt(t *testing.T) {
	es, _ := tgThemeFiles.ReadDir("tgthemes")
	for _, e := range es {
		th := tgBuiltin(strings.TrimSuffix(e.Name(), ".tmpl"))
		for _, k := range tgKinds {
			if th.Lookup(k) == nil {
				t.Fatalf("%s lacks %s", e.Name(), k)
			}
		}
	}
}

// TestTgCompact: one line per thing, the card's key and the request's
// tool on the first lines.
func TestTgCompact(t *testing.T) {
	ms := tgTrial()
	want := []string{
		"🟡 **Fix login** · `DESK-1` · Acme · Review\nPR: [PR 12](https://github.com/globex-org/web/pull/12) · approved\n_$0.50 · 3 turns_",
		"🟡 **Fix login** · `DESK-1` · Acme · Review\n\n💬 done\n\n_Reply to this message to answer_",
		"🟡 **Fix login** · `DESK-1` · Acme · Review\n\n🔐 **Permission** · `DESK-1`\n\n🛠 Bash — run the migration\n\n```sh\nmake migrate\n```",
		"🔐 **Permission** · `DESK-1`\n\n🛠 Bash — run the migration\n\n```sh\nmake migrate\n```",
		"❓ **Question** · `DESK-1`\n\n**Base**\n1. main\n2. dev\n\n_Reply_",
		"🔐 **Permission needed**\n\n🖥 web · `db1` · check\n\n```sh\ndf -h\n```",
	}
	for i, m := range ms {
		if s := tgRender(tgBuiltins["compact"], m); s != want[i] {
			t.Errorf("%s: %q", m.Kind, s)
		}
	}
}

// TestTgMinimal: plain sentences, no headings or footers.
func TestTgMinimal(t *testing.T) {
	ms := tgTrial()
	want := []string{
		"`DESK-1` Fix login — Your turn",
		"`DESK-1` Fix login — Your turn\n\ndone",
		"`DESK-1` Fix login — Your turn\n\n`DESK-1` wants to run Bash: run the migration\n\n```sh\nmake migrate\n```",
		"`DESK-1` wants to run Bash: run the migration\n\n```sh\nmake migrate\n```",
		"`DESK-1` asks:\n\nBase\n1. main\n2. dev",
		"web wants to run on `db1`: check\n\n```sh\ndf -h\n```",
	}
	for i, m := range ms {
		if s := tgRender(tgBuiltins["minimal"], m); s != want[i] {
			t.Errorf("%s: %q", m.Kind, s)
		}
	}
}

// TestTgThemeOf: [telegram] theme picks the user's theme, else a
// built-in; unset, unknown or no phone is the default.
func TestTgThemeOf(t *testing.T) {
	u := &ui{}
	if _, th := u.tgThemeOf("Acme"); th != nil {
		t.Fatal("no phone")
	}
	mine, _ := tgTheme("mine", `{{define "header"}}mine{{end}}`)
	u.phone = &phoneState{theme: "compact", themes: map[string]*template.Template{"mine": mine}}
	if _, th := u.tgThemeOf("Acme"); th != tgBuiltins["compact"] {
		t.Fatal("compact")
	}
	u.phone.theme = "mine"
	if name, th := u.tgThemeOf("Acme"); th != mine || name != "mine" {
		t.Fatal("mine")
	}
	u.phone.theme = "nope"
	if _, th := u.tgThemeOf("Acme"); th != nil {
		t.Fatal("unknown")
	}
}

// TestTgLoadThemes: a folder's themes that parse load; a bad name,
// desk's own name, a broken template, one with no kind and a big file
// are told why; no folder is none.
func TestTgLoadThemes(t *testing.T) {
	dir := t.TempDir()
	put := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("mine.tmpl", `{{define "header"}}H {{.Title}}{{end}}`)
	put("Bad Name.tmpl", `{{define "header"}}{{end}}`)
	put("compact.tmpl", `{{define "header"}}{{end}}`)
	put("default.tmpl", `{{define "header"}}{{end}}`)
	put("broken.tmpl", `{{define "header"}}{{.Title}{{end}}`)
	put("empty.tmpl", `just text`)
	put("big.tmpl", `{{define "header"}}{{end}}`+strings.Repeat(" ", tgThemeMax))
	put("notes.txt", `ignored`)
	themes, errs := tgLoadThemes(dir)
	if len(themes) != 1 || tgRender(themes["mine"], &tgMsg{Kind: "header", Title: "T"}) != "H T" {
		t.Fatalf("%v", themes)
	}
	for name, want := range map[string]string{"Bad Name": "lowercase", "compact": "desk's own", "default": "desk's own", "broken": "bad character", "empty": "defines none", "big": "over 64 KB"} {
		if !strings.Contains(errs[name], want) {
			t.Errorf("%s: %q", name, errs[name])
		}
	}
	if len(errs) != 6 {
		t.Fatalf("%v", errs)
	}
	if themes, errs := tgLoadThemes(filepath.Join(dir, "none")); len(themes)+len(errs) != 0 {
		t.Fatalf("%v %v", themes, errs)
	}
}

// TestTgThemesToast: themes that don't load are told in one toast; one
// that loads but fails over a message is told once, the message sent in
// the default theme.
func TestTgThemesToast(t *testing.T) {
	h := newHarness(t)
	dir := tgThemeDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "a b.tmpl"), []byte(`x`), 0o600)
	os.WriteFile(filepath.Join(dir, "c d.tmpl"), []byte(`x`), 0o600)
	os.WriteFile(filepath.Join(dir, "odd.tmpl"), []byte(`{{define "header"}}{{if eq .Title "T"}}{{.Nope}}{{end}}{{end}}`), 0o600) // loads: fails only on T
	h.u.phone = &phoneState{}
	h.u.phoneApply(orgs.Phone{Theme: "odd"})
	if !strings.Contains(h.u.toast, "a b: ") || !strings.Contains(h.u.toast, "c d: ") {
		t.Fatalf("%q", h.u.toast)
	}
	if s := h.u.tgMD("Acme", &tgMsg{Kind: "header", Title: "T"}); s != "### T" || !strings.Contains(h.u.toast, "odd failed") {
		t.Fatalf("%q %q", s, h.u.toast)
	}
	h.u.toast = ""
	if h.u.tgMD("Acme", &tgMsg{Kind: "header", Title: "T"}); h.u.toast != "" {
		t.Fatalf("told twice: %q", h.u.toast)
	}
}

// TestTgTitleMasked: a token in a card's title is masked in every theme.
func TestTgTitleMasked(t *testing.T) {
	c := &kanban.Card{Num: 1, Title: "use ghp_" + strings.Repeat("a", 36)}
	for _, th := range tgBuiltins {
		for _, k := range []string{"header", "notice"} {
			if s := tgRender(th, cardMsg(k, c, "Review")); strings.Contains(s, "aaaa") {
				t.Fatalf("%s: %q", k, s)
			}
		}
	}
}

// TestTgGuards: a theme that writes too much stops, a panic is its
// error, and a request's command always shows.
func TestTgGuards(t *testing.T) {
	long, _ := tgTheme("long", `{{define "header"}}{{range .Fields}}{{printf "%04000d" 1}}{{end}}{{end}}`)
	many := &tgMsg{Kind: "header", Fields: make([]tgField, 20)}
	if _, err := tgLay(long, many); !errors.Is(err, errTgLong) {
		t.Fatalf("%v", err)
	}
	for _, text := range []string{
		`{{define "header"}}{{printf "%0999999d" 1}}{{end}}`,
		`{{define "header"}}{{$s := .Said}}{{range .Fields}}{{$s = print $s $s}}{{end}}{{$s}}{{end}}`,
		`{{define "header"}}{{template "d" .Said}}{{end}}` + tgDoubling(30),
	} {
		th, err := tgTheme("wide", text)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tgLay(th, &tgMsg{Kind: "header", Said: strings.Repeat("x", 1000), Fields: make([]tgField, 30)}); !errors.Is(err, errTgLong) {
			t.Fatalf("%s: %v", text, err)
		}
	}
	oops, _ := tgTheme("oops", `{{define "header"}}{{index .Fields 3}}{{end}}`)
	if s, err := tgLay(oops, &tgMsg{Kind: "header", Title: "T"}); err == nil || s != "### T" {
		t.Fatalf("%q %v", s, err)
	}
	hide, _ := tgTheme("hide", `{{define "permission"}}Allow?{{end}}`)
	perm := &tgMsg{Kind: "permission", Code: &tgCode{"sh", "rm -rf build"}}
	if s, _ := tgLay(hide, perm); s != "Allow?\n\n```sh\nrm -rf build\n```" {
		t.Fatalf("%q", s)
	}
}

// TestTgBound: a theme that could run away never parses: calling itself
// (directly, through render or through msg), render by a computed name,
// range over anything but a message's lists, or too much work.
func TestTgBound(t *testing.T) {
	for want, text := range map[string]string{
		"calls itself":     `{{define "header"}}{{template "header" .}}{{end}}`,
		"calls itself ":    `{{define "a"}}{{render "b" .}}{{end}}{{define "b"}}{{render "a" .}}{{end}}{{define "header"}}{{render "a" .}}{{end}}`,
		"calls itself  ":   `{{define "permission"}}{{msg .Ask}}{{end}}`,
		"calls itself   ":  `{{define "notice"}}{{(render "notice" .).X}}{{end}}`,
		"calls itself    ": `{{define "permission"}}{{len (msg .Ask).X}}{{end}}`,
		"in quotes":        `{{define "header"}}{{render .Title .}}{{end}}`,
		"in quotes ":       `{{define "header"}}{{render}}{{end}}`,
		"in quotes  ":      `{{define "header"}}{{if render .Title .}}x{{end}}{{end}}`,
		"in quotes   ":     `{{define "header"}}{{if .Title}}{{render .Title .}}{{end}}{{end}}`,
		"in quotes    ":    `{{define "header"}}{{if .Title}}x{{else}}{{render .Title .}}{{end}}{{end}}`,
		"lists only  ":     `{{define "header"}}{{range len .Fields}}{{end}}{{end}}`,
		"lists only":       `{{define "header"}}{{range 1000000000}}{{end}}{{end}}`,
		"lists only ":      `{{define "header"}}{{$n := 9}}{{range $n}}{{end}}{{end}}`,
		"too much work":    `{{define "header"}}{{range .Fields}}{{range .Fields}}{{range .Fields}}{{range .Fields}}x{{end}}{{end}}{{end}}{{end}}{{end}}`,
		"too much work ":   tgFan(30),
	} {
		if _, err := tgTheme("x", text); err == nil || !strings.Contains(err.Error(), strings.TrimSpace(want)) {
			t.Errorf("%s: %v", want, err)
		}
	}
	for _, text := range []string{`{{define "header"}}{{range $i, $q := .Questions}}{{range $q.Options}}{{.Label}}{{end}}{{end}}{{end}}`, tgFan(10),
		`{{define "header"}}{{if .Title}}a{{else}}{{template "sheet"}}{{end}}{{end}}{{define "sheet"}}b{{end}}`} {
		if _, err := tgTheme("ok", text); err != nil {
			t.Errorf("%v", err)
		}
	}
}

// tgFan is a theme whose header calls t1 twice, t1 calls t2 twice, … n
// deep: 2^n steps though nothing calls itself.
func tgFan(n int) string {
	var b strings.Builder
	for i := 1; i < n; i++ {
		fmt.Fprintf(&b, `{{define "t%d"}}{{template "t%d" .}}{{template "t%d" .}}{{end}}`, i, i+1, i+1)
	}
	fmt.Fprintf(&b, `{{define "t%d"}}x{{end}}{{define "header"}}{{template "t1" .}}{{end}}`, n)
	return b.String()
}

// tgDoubling is templates d, d1, … n deep, each passing its text on
// doubled: linear steps, a string 2^n long.
func tgDoubling(n int) string {
	var b strings.Builder
	b.WriteString(`{{define "d"}}{{template "d1" (print . .)}}{{end}}`)
	for i := 1; i < n; i++ {
		fmt.Fprintf(&b, `{{define "d%d"}}{{template "d%d" (print . .)}}{{end}}`, i, i+1)
	}
	fmt.Fprintf(&b, `{{define "d%d"}}{{.}}{{end}}`, n)
	return b.String()
}

// TestTgThemeEdges: Go's own text functions are capped too, msg lays out
// requests only, a panic or a missing kind is an error, and a theme that
// fails on desk's own messages, or a folder that can't be read, doesn't
// load.
func TestTgThemeEdges(t *testing.T) {
	th, err := tgTheme("x", `{{define "header"}}{{println .Title}}{{html .Title}}{{js .Title}}{{urlquery .Title}}{{end}}{{define "notice"}}{{msg .}}{{end}}`)
	if err != nil {
		t.Fatal(err)
	}
	if s, err := tgRun(th, "header", &tgMsg{Title: "a b"}); err != nil || s != "a b\na ba ba+b" {
		t.Fatalf("%q %v", s, err)
	}
	if _, err := tgRun(th, "notice", &tgMsg{Kind: "notice"}); err == nil || !strings.Contains(err.Error(), "not a notice") {
		t.Fatalf("msg of a notice: %v", err)
	}
	if _, err := tgRun(nil, "header", &tgMsg{}); err == nil {
		t.Fatal("a panic got through")
	}
	if s, failed := tgLay(tgFicha, &tgMsg{Kind: "nope", Title: "T"}); s != "T" || failed != nil {
		t.Fatalf("an unknown kind %q %v", s, failed)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("a missing built-in didn't panic")
			}
		}()
		tgBuiltin("nope")
	}()

	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "idx.tmpl"), []byte(`{{define "permission"}}{{index .Fields 99}}{{end}}`), 0o600)
	if themes, errs := tgLoadThemes(dir); themes["idx"] != nil || !strings.Contains(errs["idx"], "permission: ") {
		t.Fatalf("a theme failing on desk's messages: %v", errs)
	}
	if _, errs := tgLoadThemes(filepath.Join(dir, "idx.tmpl")); errs[""] == "" {
		t.Fatal("a folder that is a file")
	}
	if _, err := tgRead(filepath.Join(dir, "none.tmpl")); err == nil {
		t.Fatal("read a missing file")
	}
	locked := filepath.Join(dir, "locked.tmpl")
	os.WriteFile(locked, nil, 0o000)
	if _, err := tgRead(locked); err == nil && os.Getuid() != 0 {
		t.Fatal("read an unreadable file")
	}

	(&ui{}).tgThemes() // no phone: nothing to load into
	u := newHarness(t).u
	bad, err := tgTheme("bad", `{{define "header"}}{{.Card.Title}}{{end}}`)
	if err != nil {
		t.Fatal(err)
	}
	u.phone = &phoneState{theme: "bad", themes: map[string]*template.Template{"bad": bad}}
	if s := u.tgMD("Acme", &tgMsg{Kind: "header", Title: "T"}); s != "### T" || !u.phone.failed["bad"] || !strings.Contains(u.toast, "bad") {
		t.Fatalf("%q %v %q", s, u.phone.failed, u.toast)
	}
}

// TestTgApprovalRisk: every theme shows Haiku's risk line on an infra
// approval, and a reason over several lines is one line of the sheet.
func TestTgApprovalRisk(t *testing.T) {
	h := newHarness(t)
	h.u.phone = &phoneState{}
	a := infra.Approval{ID: 1, Host: "web1", Cmd: "systemctl restart nginx", Reason: "reload\n\n### the config"}
	for _, name := range tgThemeNames {
		h.u.phone.theme = name
		md := h.u.rmApprovalOut("Acme", "Acme", a, "", "🛡 Haiku: changes services")
		if !strings.Contains(md.Markdown, "Haiku: changes services") || !strings.Contains(md.Markdown, "reload \\#\\#\\# the config") {
			t.Errorf("%s: %q", name, md.Markdown)
		}
	}
}

// TestTgPrintfWide: a printf whose verbs would make far more than a
// message is refused before fmt makes it, as is a width from an argument.
func TestTgPrintfWide(t *testing.T) {
	th, err := tgTheme("wide", `{{define "header"}}{{printf "`+strings.Repeat("%999999[1]s", 64)+`" "x"}}{{end}}`)
	if err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err = tgRun(th, "header", &tgMsg{Kind: "header"})
	runtime.ReadMemStats(&after)
	if !errors.Is(err, errTgLong) || after.TotalAlloc-before.TotalAlloc > 16<<20 {
		t.Fatalf("%v, %d bytes made", err, after.TotalAlloc-before.TotalAlloc)
	}
	star, _ := tgTheme("star", `{{define "header"}}{{printf "%*d" 9 1}}{{end}}`)
	if _, err := tgRun(star, "header", &tgMsg{Kind: "header"}); !errors.Is(err, errTgLong) {
		t.Fatalf("star: %v", err)
	}
	if !tgFormatFits("%s · %d%%", []any{"a", 1}) {
		t.Fatal("a plain format refused")
	}
}

// TestTgJoinBounded: join weighs its parts before joining them.
func TestTgJoinBounded(t *testing.T) {
	th, _ := tgTheme("j", `{{define "header"}}{{$s := printf "%060000d" 1}}{{join "" $s $s}}{{end}}`)
	if _, err := tgRun(th, "header", &tgMsg{Kind: "header"}); !errors.Is(err, errTgLong) {
		t.Fatalf("%v", err)
	}
}

// TestTgShownWhole: a theme that names a command's letters without its
// code block still gets the block.
func TestTgShownWhole(t *testing.T) {
	th, _ := tgTheme("d", `{{define "approval"}}Details{{end}}`)
	if s, _ := tgLay(th, &tgMsg{Kind: "approval", Code: &tgCode{"sh", "ls"}}); s != "Details\n\n```sh\nls\n```" {
		t.Fatalf("%q", s)
	}
}

// TestTgTooLong: a layout over one message's length goes in ficha; when
// ficha's is too, the title and the command alone; a command too long
// for a message can't be shown, so tgShows says no.
func TestTgTooLong(t *testing.T) {
	th, _ := tgTheme("big", `{{define "header"}}{{printf "%040000d" 1}}{{end}}`)
	if s, err := tgLay(th, &tgMsg{Kind: "header", Title: "T"}); s != "### T" || !errors.Is(err, errTgSend) {
		t.Fatalf("%q %v", s, err)
	}
	why := &tgMsg{Kind: "permission", Title: "Permission needed", Fields: []tgField{{"Why", strings.Repeat("y", 70000)}}, Code: &tgCode{"sh", "ls"}}
	if s, _ := tgLay(nil, why); s != "Permission needed\n\n```sh\nls\n```" || !tgShows(s, why) {
		t.Fatalf("%q", s)
	}
	huge := &tgMsg{Kind: "permission", Title: "Permission needed", Code: &tgCode{"sh", strings.Repeat("x", tgSendMax)}}
	if s, _ := tgLay(nil, huge); tgShows(s, huge) || !strings.Contains(s, "answer it in desk") {
		t.Fatalf("%q", s[:min(len(s), 200)])
	}
}

// TestTgListsCut: a theme sees each list cut to tgRangeRuns, so nested
// ranges do no more work than tgBound allowed.
func TestTgListsCut(t *testing.T) {
	th, err := tgTheme("n", `{{define "header"}}{{range $.Links}}{{range $.Links}}x{{end}}{{end}}{{end}}`)
	if err != nil {
		t.Fatal(err)
	}
	if s, err := tgRun(th, "header", &tgMsg{Kind: "header", Links: make([]tgField, 80)}); err != nil || len(s) != tgRangeRuns*tgRangeRuns {
		t.Fatalf("%d %v", len(s), err)
	}
}

// TestTgLinksMasked: a link whose address carries a secret shows masked
// and unlinked; its state is masked too.
func TestTgLinksMasked(t *testing.T) {
	c := &kanban.Card{Num: 1, Links: []kanban.Link{
		{URL: "https://app.example.com/view?token=abcdef123", State: "ghp_" + strings.Repeat("b", 36)},
		{URL: "https://example.com/a", Ref: "A"},
	}}
	fs := cardLinkFields(c)
	if strings.Contains(fs[0].V, "abcdef") || strings.Contains(fs[0].V, "](") || strings.Contains(fs[0].V, "bbbb") {
		t.Fatalf("%q", fs[0].V)
	}
	if fs[1].V != "[A](https://example.com/a)" {
		t.Fatalf("%q", fs[1].V)
	}
}
