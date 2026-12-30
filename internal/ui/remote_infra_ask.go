package ui

import (
	"cmp"
	"context"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/infra"
	"github.com/lfdominguez/desk/internal/orgs"
	"github.com/lfdominguez/desk/internal/tgbot"
	"github.com/lfdominguez/desk/internal/tgfmt"
	"github.com/lfdominguez/desk/internal/tgpic"
)

// An infra approval in Desk Control (the Infra topic's, or a card's infra
// session's in the card's topic): the pane it runs in as a photo with the
// command as its caption when Settings allows /screen and nothing on it is
// masked, Claude's reason, Haiku's one-line verdict (asked at once, edited
// in when it comes), and Allow, Deny, Always, Explain and Copy. A reply to
// it edits the command (asked again). A file's diff goes as its picture
// (remote_pics.go), the text folded in the caption or after it as a .diff
// document; one Redact would mask goes as text (a long one as the document).
// Once answered the message says how. An approved command's result answers
// it: exit code, time, the last lines; one that runs long gets a message
// edited as it runs, with Stop. Also here: a lost link (Reconnect), a new
// Nagios alert (Investigate) and the turn summary.

// infraReview is Haiku's read of a command at once; tests replace it.
var infraReview = claude.RunReview

// rmTickEvery is how often a running command's message moves on.
var rmTickEvery = 15 * time.Second

// rmWatchFor is how long an approved command's result is waited for.
const rmWatchFor = time.Hour

// rmDiffInline is the longest diff shown in the message; a longer one goes
// as a document.
const rmDiffInline = 3000

// rmWatch is an approved command whose result is still to come.
type rmWatch struct {
	Pane  string    `json:"pane"`
	Cmd   string    `json:"cmd"`
	After int       `json:"after"`          // the pane's last command when it was asked
	Ask   int64     `json:"ask"`            // the approval's message: the result answers it
	Prog  int64     `json:"prog,omitempty"` // the "running" message, edited as it runs and into the result
	Text  string    `json:"text,omitempty"` // what Prog says
	Since time.Time `json:"since"`
}

// rmOp is one message about the infra besides the plan's posts: posted (a
// reply when out.Reply is set) or, with edit, an edit of that message; run
// (1 + an index into Runs) takes the posted message as that watch's Prog;
// react puts emoji under message react; with file, it goes as that
// document named name, out its caption.
type rmOp struct {
	out   tgbot.Out
	edit  int64
	run   int
	react int64
	emoji string
	file  []byte
	name  string
}

// busy says j has a request, an op or a change of its own to send or keep.
func (j *rmJob) busy() bool {
	return j.ask != nil || j.askEnd != "" || j.askEdit != nil || len(j.ops) > 0 || j.dirty
}

// rmDo sends op in topic t; false when it failed (fail said why).
func rmDo(ctx context.Context, bot *tgbot.Bot, t *rmTopic, op rmOp, fail func(string, error) bool) bool {
	o := op.out
	o.Chat, o.Thread = t.Chat, t.Thread
	if op.edit != 0 {
		if err := bot.Change(ctx, op.edit, o); !tgbot.NotModified(err) && fail("change a message", err) {
			return false
		}
	} else {
		var msg int64
		var err error
		if op.file != nil {
			msg, err = bot.Media(ctx, o, "document", op.name, op.file)
		} else {
			msg, err = bot.Post(ctx, o)
		}
		if fail("send a message", err) {
			return false
		}
		if op.run > 0 && op.run <= len(t.Runs) {
			t.Runs[op.run-1].Prog = msg
		}
	}
	if op.react != 0 {
		bot.React(ctx, t.Chat, op.react, op.emoji) // a reaction that doesn't go is no failure
	}
	return true
}

// infraVerdict is how infra approval id ("7") was decided, "" not known.
func (u *ui) infraVerdict(id string) string {
	n, _ := strconv.Atoi(id)
	for _, s := range u.infraStat {
		if v := s.Answered[n]; v != "" {
			return v
		}
	}
	return ""
}

// rmEndAsk closes j's topic's request: its message says how it was
// answered (edited: asked again below), and an approved command is watched
// for its result.
func (u *ui) rmEndAsk(j *rmJob, edited bool) {
	t := &j.t
	v := "answered"
	if id, ok := strings.CutPrefix(t.Ask, "infra:"); ok {
		v = cmp.Or(u.infraVerdict(id), v)
	}
	if (strings.HasPrefix(v, "approved") || v == "always") && t.AskPane != "" && !edited {
		t.Runs, j.dirty = append(t.Runs, rmWatch{Pane: t.AskPane, Cmd: t.AskCmd, After: t.AskAfter, Ask: t.AskMsg, Since: time.Now()}), true
	}
	if edited {
		v = "edited: asked again below"
	}
	if t.AskMedia != "" {
		j.askEnd = t.AskText + "\n\n<b>→ " + html.EscapeString(v) + "</b>"
	} else {
		j.askEnd = t.AskText + "\n\n**→ " + tgfmt.Escape(v) + "**"
	}
}

// rmInfraAsk is j's part for infra approval a of tab s (nil: none waits):
// the request that was up ends, a new one (or one whose command was edited)
// is asked, and one still up is edited when Haiku's verdict comes.
func (u *ui) rmInfraAsk(j *rmJob, org string, s *infra.TabStatus, a *infra.Approval) {
	t := &j.t
	key := ""
	if a != nil {
		key = fmt.Sprint("infra:", a.ID)
	}
	fresh := a != nil && (key != t.Ask || a.Cmd != t.AskCmd)
	if t.Ask != "" && (a == nil || fresh) {
		u.rmEndAsk(j, a != nil && key == t.Ask)
	}
	if a == nil {
		return
	}
	risk := u.rmRisk(org, *a)
	if !fresh {
		if o := u.rmApprovalOut(org, s.Name, *a, t.AskMedia, risk); cmp.Or(o.Markdown, o.HTML) != t.AskText {
			u.rmApprovalAsk(org, &o, *a)
			j.askEdit = &o
		}
		return
	}
	pane := paneNamed(s.Panes, a.Host)
	var kind, name string
	var file func() []byte
	switch {
	case a.Title != "" && tgfmt.Redact(a.Cmd) == a.Cmd: // a picture can't be masked
		title, d := cmp.Or(a.File, a.Title), a.Cmd
		kind, name, file = "photo", "change.png", func() []byte { return tgpic.Diff(title, d) }
	case a.Title != "" && tgfmt.Len(a.Cmd) > rmDiffInline:
		d := []byte(tgfmt.Redact(a.Cmd))
		kind, name, file = "document", "change.diff", func() []byte { return d }
	case a.Title == "" && pane != nil && pane.Picture != nil && pane.Screen != nil && orgs.PhoneSettings().Screen:
		if scr := pane.Screen(); tgfmt.Redact(scr) == scr { // a picture can't be masked
			if pic := pane.Picture(); pic != nil { // the screen as it is now, not when sent
				kind, name, file = "photo", "screen.png", func() []byte { return pic }
			}
		}
	}
	o := u.rmApprovalOut(org, s.Name, *a, kind, risk)
	if kind != "" && tgfmt.Len(o.HTML) > 1024 { // too long for a caption: as text
		kind, file = "", nil
		o = u.rmApprovalOut(org, s.Name, *a, "", risk)
	}
	if kind == "photo" && a.Title != "" && !strings.Contains(o.HTML, "</pre>") { // the caption couldn't fold it
		j.ops = append(j.ops, rmDiffDoc(a.Cmd, "change.diff"))
	}
	u.rmApprovalAsk(org, &o, *a)
	j.ask, j.askID, j.askKind, j.askName, j.askFile, j.askCmd = &o, key, kind, name, file, a.Cmd
	if a.Title == "" && !a.Keys && pane != nil {
		j.askPane = a.Host
		if n := len(pane.Ran); n > 0 {
			j.askAfter = pane.Ran[n-1].N
		}
	}
}

// paneNamed is the pane called name among ps, nil none.
func paneNamed(ps []infra.PaneStatus, name string) *infra.PaneStatus {
	for i := range ps {
		if ps[i].Name == name {
			return &ps[i]
		}
	}
	return nil
}

// rmApprovalMsg is approval a's title and its command or diff, masked.
func rmApprovalMsg(a infra.Approval) *tgMsg {
	m := &tgMsg{Kind: "approval", Title: "Permission needed", Code: &tgCode{"sh", tgfmt.Redact(a.Cmd)}}
	if a.Title != "" {
		m.Title, m.Code.Lang = tgLine(a.Title), "diff"
	}
	return m
}

// rmApprovalAsk gives o approval a's buttons, unless o's Markdown couldn't
// show its command (too long for one message: it is answered in desk).
func (u *ui) rmApprovalAsk(org string, o *tgbot.Out, a infra.Approval) {
	if o.Markdown == "" || tgShows(o.Markdown, rmApprovalMsg(a)) {
		o.Rows = u.rmApprovalRows(org, a)
	}
}

// rmApprovalOut is approval a of tab as a message's text: rich Markdown
// in org's theme, or for a photo or document its caption, as HTML.
func (u *ui) rmApprovalOut(org, tab string, a infra.Approval, media, risk string) tgbot.Out {
	cmd := tgfmt.Redact(a.Cmd)
	if media != "" {
		what := html.EscapeString(tab) + " wants to run"
		if a.Host != "" {
			what += " on <code>" + html.EscapeString(a.Host) + "</code>"
		}
		if a.Title != "" {
			what = html.EscapeString(a.Title)
		}
		h := "🔐 <b>" + what + "</b>"
		if a.Reason != "" {
			h += "\n<blockquote expandable>" + html.EscapeString(a.Reason) + "</blockquote>"
		}
		switch {
		case a.Title == "":
			h += "\n<pre>" + html.EscapeString(clipKeep(cmd, 600)) + "</pre>"
		case media == "photo": // the diff's picture
			h, _ = rmDiffCaption(h, cmd)
		default:
			h += fmt.Sprintf("\nThe diff, %d lines, is the file above.", strings.Count(cmd, "\n")+1)
		}
		if risk != "" {
			h += "\n" + html.EscapeString(risk)
		}
		return tgbot.Out{HTML: h}
	}
	m := rmApprovalMsg(a)
	host := ""
	if a.Host != "" {
		host = rmCode(a.Host)
	}
	m.Fields = []tgField{{"Tab", tgLine(tab)}, {"Host", host}, {"Why", tgLine(a.Reason)}, {"Risk", tgLine(risk)}}
	return tgbot.Out{Markdown: u.tgMD(org, m)}
}

// rmCode is s as inline code.
func rmCode(s string) string {
	if strings.Contains(s, "`") {
		return "`` " + s + " ``"
	}
	return "`" + s + "`"
}

// rmApprovalRows are approval a's buttons: Allow and Deny; for a command
// also Always (unless Fixed), Explain (Haiku's breakdown, as a reply) and
// Copy (to the phone's clipboard).
func (u *ui) rmApprovalRows(org string, a infra.Approval) [][]tgbot.Button {
	id, w := a.ID, u.infra
	answer := func(v, said string) func() string {
		return func() string { infraAnswer(w, id, v); return said }
	}
	rows := [][]tgbot.Button{{u.gnButton("Allow", "success", answer("y", "Allowed")), u.gnButton("Deny", "danger", answer("n", "Denied"))}}
	var more []tgbot.Button
	if !a.Fixed {
		more = append(more, u.gnButton("Always", "", answer("a", "Always allowed in this organization")))
	}
	if a.Title == "" && !a.Keys {
		cmd := a.Cmd
		more = append(more, u.gnKeepButton("Explain", "", func() string { u.rmExplain(org, id, cmd); return "Asking Haiku…" }))
		if r := []rune(cmd); tgfmt.Redact(cmd) == cmd && len(r) <= 256 {
			more = append(more, tgbot.Button{Text: "Copy", Copy: &tgbot.CopyText{Text: cmd}})
		}
	}
	if len(more) > 0 {
		rows = append(rows, more)
	}
	return rows
}

// rmRisk is Haiku's one line on approval a's command, asked once per
// command (a file's diff or keys: none).
func (u *ui) rmRisk(org string, a infra.Approval) string {
	if a.Title != "" || a.Keys {
		return ""
	}
	if r, ok := u.rm.risk[a.Cmd]; ok {
		return r
	}
	const reading = "🛡 Haiku is reading it…"
	u.rm.risk[a.Cmd] = reading // ponytail: never pruned; one short line per command asked about
	home, acct, dir, cmd, why := u.home, orgs.Account(u.root, org), orgs.Dir(u.root, org, ""), a.Cmd, a.Context
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		env, err := u.goEnv(org, "explain")
		var r claude.Review
		if err == nil {
			r, err = infraReview(ctx, home, acct, dir, cmd, why, env...)
		}
		u.later(func() {
			u.rm.risk[cmd] = rmRiskLine(r, err)
			u.remoteKick()
		})
	}()
	return reading
}

// rmRiskLine is Haiku's review r (or why there is none) in one line.
func rmRiskLine(r claude.Review, err error) string {
	if err != nil {
		return "🛡 Haiku couldn't read it: " + firstLine(err.Error())
	}
	var what []string
	if !r.Understood {
		what = append(what, "not sure what it does")
	}
	if r.Files {
		what = append(what, "changes files")
	}
	if r.Services {
		what = append(what, "changes services")
	}
	if len(what) == 0 {
		what = []string{"harmless"}
	}
	return tgfmt.Clip("🛡 Haiku: "+strings.Join(what, ", ")+". "+r.Reason, 240)
}

// rmExplain posts Haiku's breakdown of approval id's cmd as a reply to it,
// in whichever topic shows it.
func (u *ui) rmExplain(org string, id int, cmd string) {
	home, acct, dir, bot := u.home, orgs.Account(u.root, org), orgs.Dir(u.root, org, ""), u.phone.bot
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		env, err := u.goEnv(org, "explain")
		s := ""
		if err == nil {
			s, err = explainCmd(ctx, home, acct, dir, cmd, env...)
		}
		u.later(func() {
			md := "**What it does · Haiku**\n\n" + tgfmt.Redact(s)
			if err != nil {
				md = "Couldn't explain it: " + tgfmt.Escape(firstLine(err.Error()))
			}
			for _, t := range u.rm.topics {
				if t.Ask == fmt.Sprint("infra:", id) {
					o := tgbot.Out{Chat: t.Chat, Thread: t.Thread, Markdown: md, Reply: t.AskMsg, Silent: true}
					go func() {
						ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
						defer cancel()
						bot.Post(ctx, o)
					}()
				}
			}
		})
	}()
}

// rmEditAsk takes text, a reply to message msg of topic key, as the new
// command of the infra approval it shows; false when it isn't one.
func (u *ui) rmEditAsk(key string, msg int64, text string) bool {
	t := u.rm.topics[key]
	if t == nil || msg == 0 || t.AskMsg != msg || t.AskPane == "" || text == "" || strings.HasPrefix(text, "/") {
		return false
	}
	id, ok := strings.CutPrefix(t.Ask, "infra:")
	n, err := strconv.Atoi(id)
	if !ok || err != nil {
		return false
	}
	infraEdit(u.infra, n, text)
	return true
}

// rmFollow is j's part for the approved commands it waits on, in panes:
// a finished one's result answers its approval (or its running message
// becomes it), one running past rmTickEvery gets a message with Stop,
// moved on as it runs.
func (u *ui) rmFollow(j *rmJob, panes []infra.PaneStatus) {
	if len(j.t.Runs) == 0 {
		return
	}
	now, running := time.Now(), false
	var keep []rmWatch
	for _, w := range j.t.Runs {
		p := paneNamed(panes, w.Pane)
		if p == nil || now.Sub(w.Since) > rmWatchFor {
			j.dirty = true
			continue
		}
		if r := ranAfter(p, w); r != nil {
			op := rmOp{out: tgbot.Out{Markdown: rmResult(*r, w.Pane), Silent: true, Reply: w.Ask}, edit: w.Prog, react: w.Ask, emoji: "👌"}
			if r.Exit != 0 {
				op.emoji = "👎" // Telegram's reactions have no ✅ or ❌
			}
			j.ops, j.dirty = append(j.ops, op), true
			continue
		}
		if !p.Started.IsZero() && strings.Contains(p.Status, w.Cmd) {
			running = true
			if el := now.Sub(p.Started); el >= rmTickEvery {
				text := "⏳ **Running** · " + el.Truncate(rmTickEvery).String() + " · " + rmCode(w.Pane) + "\n\n" + tgfmt.Fence("sh", tgfmt.Redact(w.Cmd))
				if text != w.Text {
					w.Text, j.dirty = text, true
					stop := p.Stop
					op := rmOp{out: tgbot.Out{Markdown: text, Silent: true, Reply: w.Ask,
						Rows: [][]tgbot.Button{{u.gnButton("Stop", "danger", func() string { stop(); return "Ctrl+C sent" })}}}, edit: w.Prog}
					if w.Prog == 0 {
						op.run = len(keep) + 1
					}
					j.ops = append(j.ops, op)
				}
			}
		}
		keep = append(keep, w)
	}
	j.t.Runs = keep
	if running {
		u.rmTick()
	}
}

// rmTick plans again in rmTickEvery, once at a time: a running command's
// message moves on.
func (u *ui) rmTick() {
	if u.rm.ticking {
		return
	}
	u.rm.ticking = true
	time.AfterFunc(rmTickEvery, func() { u.later(func() { u.rm.ticking = false; u.remoteKick() }) })
}

// ranAfter is w's command among p's finished ones, nil not yet.
func ranAfter(p *infra.PaneStatus, w rmWatch) *infra.Ran {
	for i := range p.Ran {
		if r := &p.Ran[i]; r.N > w.After && strings.Join(strings.Fields(r.Cmd), " ") == strings.Join(strings.Fields(w.Cmd), " ") {
			return r
		}
	}
	return nil
}

// rmResult is a finished command as a message: how it ended, how long it
// took, its last lines folded.
func rmResult(r infra.Ran, pane string) string {
	mark := "✅"
	if r.Exit != 0 {
		mark = "❌"
	}
	s := fmt.Sprintf("%s **exit %d** · %s · %s", mark, r.Exit, r.Dur.Round(100*time.Millisecond), rmCode(pane))
	if tail := strings.TrimSpace(tgfmt.Redact(r.Tail)); tail != "" {
		s += "\n\n" + tgfmt.Details("Output · last lines", tgfmt.Fence("", tail))
	}
	return s
}

// rmLost tells each of panes whose link dropped, once, with Reconnect.
func (u *ui) rmLost(j *rmJob, panes []infra.PaneStatus) {
	var lost []string
	for _, p := range panes {
		if !p.Lost {
			continue
		}
		lost = append(lost, p.Name)
		if !slices.Contains(j.t.Lost, p.Name) && p.Redial != nil {
			redial := p.Redial
			j.ops = append(j.ops, rmOp{out: tgbot.Out{Markdown: "🔌 **Lost the connection to " + rmCode(p.Name) + "**\n\ndesk tries again by itself for a few minutes; Reconnect starts over now.",
				Rows: [][]tgbot.Button{{u.gnButton("Reconnect", "primary", func() string { redial(); return "Reconnecting" })}}}})
		}
	}
	if !slices.Equal(lost, j.t.Lost) {
		j.t.Lost, j.dirty = lost, true
	}
}

// rmAlerts posts org's Nagios alerts that came since the last plan, with
// Investigate, when its Telegram settings ask for them (alerts = true); the
// first plan only notes the ones up.
func (u *ui) rmAlerts(j *rmJob, org string, o orgs.TelegramOrg) {
	if !o.Alerts {
		if j.t.Alerts != nil {
			j.t.Alerts, j.dirty = nil, true
		}
		return
	}
	up := []string{}
	for _, a := range u.alerts[org] {
		k := alertKey(org, a)
		if u.alertQuiet(org, a) {
			continue
		}
		up = append(up, k)
		if j.t.Alerts == nil || slices.Contains(j.t.Alerts, k) {
			continue
		}
		mark, what := "⚠️", a.Host
		if a.Critical() {
			mark = "🚨"
		}
		if a.Service != "" {
			what += " / " + a.Service
		}
		a := a
		j.ops = append(j.ops, rmOp{out: tgbot.Out{Markdown: mark + " **" + tgfmt.Escape(strings.ToUpper(a.State)) + "** · " + rmCode(what) + "\n\n" + tgfmt.Escape(tgfmt.Redact(a.Output)),
			Rows: [][]tgbot.Button{{u.gnButton("Investigate", "primary", func() string {
				if c := u.b.Card(u.investigation(org, a.Host, a.Service, a.State, a.Output, a.URL, a.Since, "")); c != nil {
					return "On it: " + c.Key()
				}
				return "On it"
			})}}}})
	}
	if j.t.Alerts == nil || !slices.Equal(up, j.t.Alerts) {
		j.t.Alerts, j.dirty = up, true
	}
}

// rmPaneRe is the "pane N · " a tool line starts with.
var rmPaneRe = regexp.MustCompile(`^pane \d+ · `)

// rmTurn is the infra Claude's turn s as a folded list: the commands it
// ran with their exit codes and times, the files it changed, the notes it
// saved ("" when it did none of these).
func rmTurn(s infra.TabStatus) string {
	var lines []string
	cmds, files, notes := 0, 0, 0
	used := map[*infra.Ran]bool{}
	for _, l := range s.Tools {
		rest := rmPaneRe.ReplaceAllString(l, "")
		switch {
		case strings.HasPrefix(rest, "editing "), strings.HasPrefix(rest, "writing "):
			files++
			lines = append(lines, "- ✏️ "+tgfmt.Escape(tgfmt.Redact(rest)))
		case strings.HasPrefix(rest, "noting: "):
			notes++
			lines = append(lines, "- 📝 "+tgfmt.Escape(tgfmt.Redact(rest)))
		default:
			if p, r := rmRanFor(s.Panes, l, used); r != nil {
				cmds++
				used[r] = true
				end := "✓"
				if r.Exit != 0 {
					end = fmt.Sprint("✗ exit ", r.Exit)
				}
				lines = append(lines, fmt.Sprintf("- %s · %s · %s %s", rmCode(tgfmt.Redact(r.Cmd)), tgfmt.Escape(p), end, r.Dur.Round(100*time.Millisecond)))
			}
		}
	}
	if len(lines) == 0 {
		return ""
	}
	var what []string
	for _, n := range []struct {
		n    int
		what string
	}{{cmds, "command"}, {files, "file"}, {notes, "note"}} {
		if n.n == 1 {
			what = append(what, "1 "+n.what)
		} else if n.n > 1 {
			what = append(what, fmt.Sprint(n.n, " ", n.what, "s"))
		}
	}
	return tgfmt.Details("This turn: "+strings.Join(what, " · "), strings.Join(lines, "\n"))
}

// rmRanFor is the latest of Claude's commands in panes that tool line l
// ran (it ends with " · " and the command), not used yet.
func rmRanFor(panes []infra.PaneStatus, l string, used map[*infra.Ran]bool) (string, *infra.Ran) {
	for i := range panes {
		for k := len(panes[i].Ran) - 1; k >= 0; k-- {
			r := &panes[i].Ran[k]
			if r.ByClaude && r.Cmd != "" && !used[r] && strings.HasSuffix(l, " · "+r.Cmd) {
				return panes[i].Name, r
			}
		}
	}
	return "", nil
}
