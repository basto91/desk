package ui

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/orgs"
	"github.com/lfdominguez/desk/internal/telemetry"
	"github.com/lfdominguez/desk/internal/tgbot"
	"github.com/lfdominguez/desk/internal/tgfmt"
	"github.com/lfdominguez/desk/internal/tgsetup"
)

// Desk Control's card topics: in each mirrored organization's forum group
// (settings.toml's [telegram.orgs]), every card with a session gets a
// topic. Its name carries the card's state, a pinned header its column,
// links and cost; the conversation follows as the mirror allows (Notify:
// the turns that end on the user; Summary: the user's and Claude's words;
// Full: also its tools), and a request comes with buttons. Done,
// archived or deleted takes the topic away (the conversation stays in desk);
// back on the board, the card gets a new one. What's typed in a topic goes to the card's Claude.
//
// Each board change (save) plans what Telegram lacks on the UI goroutine,
// then one goroutine sends it, one plan at a time; what went is kept in
// telegram.json beside the board.

// rmTopic is a card's topic as desk last left it.
type rmTopic struct {
	Chat    int64    `json:"chat"`
	Thread  int64    `json:"thread"`
	Header  int64    `json:"header"` // the pinned header's message
	Name    string   `json:"name"`
	Head    string   `json:"head"` // the header as last sent
	Sent    int      `json:"sent"` // the card's chat messages mirrored
	Closed  bool     `json:"closed,omitempty"`
	Said    string   `json:"said,omitempty"` // Notify: the turn's end last told
	Ask     string   `json:"ask,omitempty"`  // the request whose buttons are up
	AskMsg  int64    `json:"ask_msg,omitempty"`
	AskText string   `json:"ask_text,omitempty"`
	Tools   *rmTools `json:"tools,omitempty"` // the run of tools whose message is the topic's last, edited as tools come

	// an infra approval's (remote_infra_ask.go)
	AskMedia string    `json:"ask_media,omitempty"` // "photo" or "document": its text is the caption, as HTML
	AskCmd   string    `json:"ask_cmd,omitempty"`   // the command asked about, as last asked
	AskPane  string    `json:"ask_pane,omitempty"`  // the pane it runs in ("" a file or keys: no result to follow)
	AskAfter int       `json:"ask_after,omitempty"` // the pane's last command then
	Runs     []rmWatch `json:"runs,omitempty"`      // approved commands whose result is still to come
	Sum      string    `json:"sum,omitempty"`       // the turn summary last posted
	Lost     []string  `json:"lost,omitempty"`      // panes whose dropped link was told
	Alerts   []string  `json:"alerts,omitempty"`    // the alerts seen (nil: none noted yet)
}

// remote is the topics and the plan under way.
type remote struct {
	topics  map[string]*rmTopic // by card id
	orgs    map[string]orgs.TelegramOrg
	busy    bool              // a plan is being sent
	again   bool              // the board changed meanwhile: plan again after
	from    map[string]string // a card's message that came from its topic: not sent back
	menus   map[int64]bool    // the groups whose command menu is set this run
	screen  bool              // [telegram] screen, for the Settings topic
	pinned  map[string]bool   // "chat:topic" pinned (or tried) this run
	risk    map[string]string // Haiku's line on an infra command, by command (remote_infra_ask.go)
	ticking bool              // a plan is due in rmTickEvery
}

// rmCommands is an organization group's command menu.
var rmCommands = []tgbot.Command{
	{Name: "stop", What: "In a card's topic: stop its Claude's turn"},
	{Name: "drawings", What: "In a card's topic: its drawings and its organization's, as pictures"},
	{Name: "review", What: "In a card's topic: its branch, the diff, merge, push or PR"},
	{Name: "canvas", What: "In a card's topic: its canvas as a picture"},
	{Name: "screen", What: "In the Infra topic: a picture of a terminal, /screen web1"},
	{Name: "servers", What: "In the Infra topic: open a terminal on a server"},
	{Name: "quick", What: "In the Infra topic: send a saved request to the infra Claude"},
	{Name: "help", What: "What this topic does"},
}

// rmFile is where the topics are kept.
func (u *ui) rmFile() string { return filepath.Join(filepath.Dir(u.path), "telegram.json") }

// startRemote reads the topics desk made; after startPhone.
func (u *ui) startRemote() {
	u.rm = &remote{topics: map[string]*rmTopic{}, from: map[string]string{}, menus: map[int64]bool{}, pinned: map[string]bool{}, risk: map[string]string{}}
	if b, err := os.ReadFile(u.rmFile()); err == nil {
		json.Unmarshal(b, &u.rm.topics)
	}
	if u.phone != nil {
		u.tgWidgetLoad()
	}
	u.rmConfig()
}

// rmConfig takes the organizations' mirrors and groups again (after
// Settings, Set up, /link) and catches up.
func (u *ui) rmConfig() {
	if u.rm == nil {
		return
	}
	u.rm.orgs, u.rm.screen = orgs.TelegramSettings().Orgs, orgs.PhoneSettings().Screen
	if u.phone != nil {
		bot := u.phone.bot
		for _, o := range u.rm.orgs {
			if o.Chat != 0 && !u.rm.menus[o.Chat] {
				u.rm.menus[o.Chat] = true
				go func(chat int64) {
					ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
					defer cancel()
					bot.Commands(ctx, chat, rmCommands)
				}(o.Chat)
			}
		}
	}
	u.remoteKick()
	u.rmPin()
}

// tgPinTopics pins topics in a forum's list as the user's account; tests
// replace it.
var tgPinTopics = tgsetup.Account.PinTopics

// rmPin keeps each mirrored group's General topic and its Infra topic at
// the top of the topic list, where a phone sees them first. Only the
// user's logged-in account can pin (a bot can't); each is tried once a run.
func (u *ui) rmPin() {
	t := orgs.TelegramSettings()
	a, err := tgAccount(t)
	if err != nil || !a.LoggedIn() {
		return
	}
	for org, o := range u.rm.orgs {
		if o.Chat == 0 || o.Channel == 0 {
			continue
		}
		var topics []int
		for _, id := range []int64{1, u.rmThread(rmInfraKey(org))} { // 1: General
			if k := fmt.Sprint(o.Chat, ":", id); id != 0 && !u.rm.pinned[k] {
				u.rm.pinned[k] = true
				topics = append(topics, int(id))
			}
		}
		if len(topics) == 0 {
			continue
		}
		c := tgsetup.Chat{ID: o.Chat, Channel: o.Channel, Access: o.Access}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			if err := tgPinTopics(a, ctx, c, topics...); err != nil {
				u.later(func() { u.showToast("Telegram: "+firstLine(err.Error()), true) })
			}
		}()
	}
}

// rmThread is key's topic thread, 0 none yet.
func (u *ui) rmThread(key string) int64 {
	if t := u.rm.topics[key]; t != nil {
		return t.Thread
	}
	return 0
}

// rmMirror is how card c's organization is mirrored ("" none) and its group.
func (u *ui) rmMirror(c *kanban.Card) (string, int64) {
	if u.rm == nil || c.Parent != "" { // an autopilot's cards report to it
		return orgs.MirrorOff, 0
	}
	o := u.rm.orgs[c.Org]
	if o.Chat == 0 {
		return orgs.MirrorOff, 0
	}
	return o.Mirror, o.Chat
}

// rmCardOf is the card whose topic thread is in chat.
func (u *ui) rmCardOf(chat, thread int64) string {
	if u.rm == nil || thread == 0 {
		return ""
	}
	for id, t := range u.rm.topics {
		if t.Chat == chat && t.Thread == thread {
			return id
		}
	}
	return ""
}

// rmJob is what one card's topic lacks.
type rmJob struct {
	id      string
	t       rmTopic // as it is, with Chat set
	create  bool
	name    string // a new name ("": as it is)
	head    string // a new header
	posts   []string
	edit    *rmTools   // the open run of tools, grown: its message edited
	trail   *rmTools   // a run of tools after the posts: a message of its own, left open
	ask     *tgbot.Out // a request's message, buttons and all
	askID   string
	askEnd  string // the old request's message once it's answered
	act     string // "reopen" or "delete"
	sent    int
	said    string
	failure string

	// askFile makes the photo or document (askKind) the request goes as,
	// its Out.HTML the caption; rmRun calls it, off the UI goroutine (a
	// diff's picture is drawn there).
	askFile func() []byte

	askKind  string     // "photo", "document" or ""
	askName  string     // the document's file name
	askCmd   string     // the infra approval's command, pane and the pane's last command
	askPane  string     //
	askAfter int        //
	askEdit  *tgbot.Out // the request's message as it now reads (Haiku's verdict came): edited in place
	ops      []rmOp     // results, progress, lost links, alerts: after the rest
	dirty    bool       // j.t changed in the plan itself (Runs, Lost, Alerts, Sum)
}

// remoteKick plans and sends what the topics lack, unless a plan is under
// way (then once more after it).
func (u *ui) remoteKick() {
	if u.rm == nil || u.phone == nil {
		return
	}
	if u.rm.busy {
		u.rm.again = true
		return
	}
	jobs := u.remotePlan()
	if len(jobs) == 0 {
		return
	}
	u.rm.busy = true
	bot := u.phone.bot
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		for _, j := range jobs {
			rmRun(ctx, bot, j)
		}
		u.later(func() { u.remoteDone(jobs) })
	}()
}

// remoteDone keeps what went and plans again if the board moved meanwhile.
func (u *ui) remoteDone(jobs []*rmJob) {
	var failed []string
	for _, j := range jobs {
		switch {
		case j.act == "delete" && j.failure == "":
			delete(u.rm.topics, j.id)
		case j.t.Thread != 0:
			t := j.t
			u.rm.topics[j.id] = &t
		}
		if j.failure != "" {
			failed = append(failed, j.failure)
		}
	}
	if b, err := json.Marshal(u.rm.topics); err == nil {
		writeAtomic(u.rmFile(), string(b), 0o600)
	}
	if len(failed) > 0 {
		u.showToast("Telegram: "+failed[0], true)
	}
	u.rm.busy = false
	// An Infra topic may have just been made.
	u.rmPin()
	if u.rm.again && len(failed) == 0 { // a failure waits for the next change: no loop on a dead network
		u.rm.again = false
		u.remoteKick()
	}
}

// remotePlan is each card's job, on the UI goroutine.
func (u *ui) remotePlan() (jobs []*rmJob) {
	seen := map[string]bool{}
	for ci, col := range u.b.Columns {
		for i := range col.Cards {
			c := &u.b.Columns[ci].Cards[i]
			seen[c.ID] = true
			if j := u.rmCard(c, col.Title, false); j != nil {
				jobs = append(jobs, j)
			}
		}
	}
	for i := range u.b.Archive {
		c := &u.b.Archive[i]
		seen[c.ID] = true
		if j := u.rmCard(c, "", true); j != nil {
			jobs = append(jobs, j)
		}
	}
	jobs = append(jobs, u.rmInfras(seen)...)
	jobs = append(jobs, u.rmGeneral(seen)...)
	for id, t := range u.rm.topics { // cards deleted: their topics go
		if !seen[id] {
			jobs = append(jobs, &rmJob{id: id, t: *t, act: "delete"})
		}
	}
	return jobs
}

// rmCard is card c's job (nil: nothing to do); col is its column's title,
// archived whether it's in the archive.
func (u *ui) rmCard(c *kanban.Card, col string, archived bool) *rmJob {
	mode, chat := u.rmMirror(c)
	t := u.rm.topics[c.ID]
	msgs := u.chat(c.ID)
	if t == nil && (mode == orgs.MirrorOff || archived || col == "Done" || len(msgs) == 0) {
		return nil
	}
	j := &rmJob{id: c.ID}
	if t == nil {
		j.create = true
		j.t = rmTopic{Chat: chat, Sent: max(0, len(msgs)-1)} // a card from before: its last message for context
	} else {
		j.t = *t
	}
	if archived || col == "Done" { // done work leaves the topic list: the General chat and the desk Claude still reach it
		return &rmJob{id: c.ID, t: j.t, act: "delete"}
	}
	if j.t.Closed { // closed by an older desk
		j.act = "reopen"
	}
	if name := rmName(c); name != j.t.Name {
		j.name = name
	}
	if head := u.rmHead(c, col); head != j.t.Head {
		j.head = head
	}
	j.sent, j.said = len(msgs), j.t.Said
	if mode != orgs.MirrorOff && j.t.Sent < len(msgs) {
		j.posts, j.edit, j.trail = u.rmPosts(c.ID, mode, msgs[j.t.Sent:], j.t.Tools)
	}
	if mode == orgs.MirrorNotify && c.Status != kanban.StatusWorking && c.Status != kanban.StatusIdle && j.t.Said != c.Status+c.Note {
		j.said = c.Status + c.Note
		if c.Status != kanban.StatusDone {
			j.posts = append(j.posts, rmEmoji(c.Status)+" **"+tgfmt.Escape(statusWords(c))+"**\n\n"+tgfmt.Redact(cmp.Or(c.Last, c.Note)))
		}
	}
	a := u.asks[c.ID] // its own request first, then its infra session's approval
	s, ia := u.infraAsk(c.Key())
	if mode == orgs.MirrorOff {
		a, ia = nil, nil
	}
	switch {
	case a != nil && a.r.ID != j.t.Ask:
		if j.t.Ask != "" {
			u.rmEndAsk(j, false)
		}
		j.ask, j.askID = u.rmAsk(c, a), a.r.ID
		u.rmEditPic(j, a)
	case a != nil:
	case ia != nil || strings.HasPrefix(j.t.Ask, "infra:"):
		u.rmInfraAsk(j, c.Org, s, ia)
	case j.t.Ask != "":
		u.rmEndAsk(j, false)
	}
	if s != nil {
		u.rmFollow(j, s.Panes)
	}
	if !j.create && j.act == "" && j.name == "" && j.head == "" && len(j.posts) == 0 && j.edit == nil && j.trail == nil && j.sent == j.t.Sent && j.said == j.t.Said && !j.busy() {
		return nil
	}
	return j
}

// statusWords is the card's state as a short sentence.
func statusWords(c *kanban.Card) string {
	s := map[string]string{kanban.StatusWaiting: "Your turn", kanban.StatusBlocked: "Blocked", kanban.StatusFailed: "Failed",
		kanban.StatusReview: "Ready for review", kanban.StatusWorking: "Working", kanban.StatusDone: "Done"}[c.Status]
	if s == "" {
		s = "Idle"
	}
	if c.Note != "" {
		s += ": " + c.Note
	}
	return s
}

// rmEmoji is a status as the topic's name starts.
func rmEmoji(status string) string {
	switch status {
	case kanban.StatusWorking:
		return "🟢"
	case kanban.StatusWaiting:
		return "🟡"
	case kanban.StatusBlocked:
		return "🔴"
	case kanban.StatusFailed:
		return "❌"
	case kanban.StatusReview:
		return "👀"
	case kanban.StatusDone:
		return "✅"
	}
	return "⏸"
}

// rmName is card c's topic name: its key and ticket, short enough to read
// in a phone's topic list (the title and state are in the pinned header,
// edited in place: a topic's rename posts a service line each time).
func rmName(c *kanban.Card) string {
	name := c.Key()
	if t := ticketOf(c); t != nil && t.Ref != "" {
		name += " :: " + t.Ref
	}
	return tgfmt.Clip(name, 128)
}

// rmHead is card c's pinned header: its title over its sheet, the
// session's numbers last.
func (u *ui) rmHead(c *kanban.Card, col string) string {
	m := cardMsg("header", c, cmp.Or(col, "Archived"))
	m.Fields = append(m.Fields, tgField{"Session", sessionWords(c)})
	return u.tgMD(c.Org, m)
}

// rmPosts are new chat messages as the mode shows them, packed into as few
// rich posts as fit (every post a message of its own, paced): a divider
// between messages, who said it in bold. A run of tools is one message,
// edited as tools come: open is the run whose message is still the
// topic's last (nil: none), edit what it becomes when msgs go on with it,
// trail a run left open at the end, to post on its own.
func (u *ui) rmPosts(id, mode string, msgs []kanban.ChatMsg, open *rmTools) (posts []string, edit, trail *rmTools) {
	var parts []string
	run, grew := open, false
	flushTools := func() {
		switch {
		case run == nil:
		case run == open:
			if grew {
				edit = run
			}
		default:
			parts = append(parts, run.post())
		}
		run, open = nil, nil
	}
	for _, m := range msgs {
		text := tgfmt.Redact(strings.TrimSpace(m.Text))
		switch {
		case m.Who == "you" && u.rm.from[id] != "" && m.Text == u.rm.from[id]:
			delete(u.rm.from, id) // it came from the topic
			continue
		case text == "", m.Who == "agent": // a subagent's answer is for its Claude, whose reply follows
			continue
		case m.Who == "tool":
			if mode == orgs.MirrorFull {
				if run == nil {
					run = &rmTools{}
				} else if run == open { // a copy: the topic's own changes only once it's sent
					c := *open
					c.Lines = slices.Clone(open.Lines)
					run, open, grew = &c, &c, true
				}
				run.add(u.toolLine(m, text))
			}
			continue
		case mode == orgs.MirrorNotify:
			continue
		}
		flushTools()
		switch m.Who {
		case "you":
			parts = append(parts, "**You** · _in desk_\n\n"+text)
		case "claude":
			parts = append(parts, "**Claude**\n\n"+text)
		case "error":
			parts = append(parts, "**Error**\n\n"+text)
		default: // a peer, the workspace, a lead, a shell
			parts = append(parts, "**"+tgfmt.Escape(cmp.Or(m.Name, m.Who))+"**\n\n"+text)
		}
	}
	if run != nil && run != open {
		trail = run
	} else if run != nil && grew {
		edit = run
	}
	return rmPack(parts), edit, trail
}

// rmTools is a run of tools in one message: how many, the last few as
// list items, the latest one's summary.
type rmTools struct {
	Msg   int64    `json:"msg,omitempty"`
	N     int      `json:"n"`
	Lines []string `json:"lines"`
	Last  string   `json:"last"`
}

// rmToolsKeep is how many of a run's tools its message lists.
const rmToolsKeep = 30

func (r *rmTools) add(line, last string) {
	r.N++
	r.Lines = append(r.Lines, line)
	if len(r.Lines) > rmToolsKeep {
		r.Lines = r.Lines[len(r.Lines)-rmToolsKeep:]
	}
	r.Last = last
}

// post is the run folded under its count and latest step. A summary isn't
// Markdown: plain text, HTML-escaped.
func (r *rmTools) post() string {
	what := "Work · " + r.Last
	if r.N > 1 {
		what = fmt.Sprintf("Work · %d tools · %s", r.N, r.Last)
	}
	body := strings.Join(r.Lines, "\n")
	if r.N > len(r.Lines) {
		body = fmt.Sprintf("_%d earlier_\n", r.N-len(r.Lines)) + body
	}
	return tgfmt.Details(html.EscapeString(tgfmt.Clip(what, 80)), body)
}

// toolLine is tool message m (text redacted) as a list item and as a short
// summary: the command's description when Claude gave one, else its
// argument as code (so Telegram doesn't take /home for a bot command); the
// summary names a file by its base, never a raw command.
func (u *ui) toolLine(m kanban.ChatMsg, text string) (line, last string) {
	name, arg, _ := strings.Cut(text, "  ")
	if u.home != "" {
		arg = strings.ReplaceAll(arg, u.home, "~")
	}
	line, last = "- **"+tgfmt.Escape(name)+"**", name
	switch detail := tgfmt.Redact(strings.TrimSpace(m.Detail)); {
	case detail != "":
		line += " " + tgfmt.Escape(detail)
		last += ": " + detail
	case arg != "":
		if strings.Contains(arg, "`") {
			line += " `` " + arg + " ``"
		} else {
			line += " `" + arg + "`"
		}
		if m.Path != "" || name == "Read" || name == "Edit" || name == "Write" {
			last += ": " + filepath.Base(arg)
		}
	}
	return line, last
}

// rmPack joins parts with a divider into posts of at most tgfmt.RichMax,
// cutting only a part too long for one.
func rmPack(parts []string) (posts []string) {
	const sep = "\n\n---\n\n"
	cur := ""
	for _, p := range parts {
		for _, piece := range tgfmt.Split(p, tgfmt.RichMax) {
			if cur != "" && tgfmt.Len(cur)+tgfmt.Len(sep)+tgfmt.Len(piece) > tgfmt.RichMax {
				posts, cur = append(posts, cur), ""
			}
			if cur == "" {
				cur = piece
			} else {
				cur += sep + piece
			}
		}
	}
	if cur != "" {
		posts = append(posts, cur)
	}
	return posts
}

// rmAsk is card c's request as a sheet with its buttons.
func (u *ui) rmAsk(c *kanban.Card, a *askState) *tgbot.Out {
	m, rows := u.rmAskMsg(c, a)
	md := u.tgMD(c.Org, m)
	if !tgShows(md, m) { // too long to show its command: answered in desk
		rows = nil
	}
	return &tgbot.Out{Markdown: md, Rows: rows}
}

// rmAskMsg is card c's request as a message and its buttons: Allow once,
// Deny, Allow every <tool>; a lone question's options, numbered.
func (u *ui) rmAskMsg(c *kanban.Card, a *askState) (*tgMsg, [][]tgbot.Button) {
	m := cardMsg("permission", c, "")
	m.Fields = []tgField{{"Card", "`" + c.Key() + "` · " + tgEsc(c.Title)}}
	if len(a.r.Questions) == 0 {
		lang := ""
		if a.r.Tool == "Bash" {
			lang = "sh"
		}
		var in struct{ Description string }
		json.Unmarshal(a.r.Input, &in) // Claude's own words for a command, when it gave them
		m.Title = "Permission needed"
		m.Fields = append(m.Fields, tgField{"Tool", tgfmt.Escape(a.r.Tool)}, tgField{"Why", tgLine(in.Description)})
		m.Code = &tgCode{lang, tgfmt.Redact(a.r.Line)}
		return m, u.askRows(c, a)
	}
	m.Kind, m.Title, m.Questions = "question", "Question", askQuestions(a.r.Questions)
	m.Foot = "Reply with your own answer if none fits"
	var rows [][]tgbot.Button
	if q := a.r.Questions[0]; len(a.r.Questions) == 1 && !q.Multi {
		for j, opt := range q.Options {
			rows = append(rows, []tgbot.Button{u.phoneButton(fmt.Sprintf("%d · %s", j+1, opt.Label), phoneAsk{c.ID, a.r.ID, true, j, false})})
		}
	}
	return m, rows
}

// askQuestions is an interview for a theme, each text masked before it's
// escaped (escaping could hide a token from Redact).
func askQuestions(qs []claude.Question) []tgQuestion {
	out := make([]tgQuestion, len(qs))
	for i, q := range qs {
		out[i].Text = tgEsc(q.Question)
		for _, o := range q.Options {
			out[i].Options = append(out[i].Options, tgOption{tgEsc(o.Label), tgEsc(o.Description)})
		}
	}
	return out
}

// askRows are card c's permission request a's buttons: Allow once, Deny,
// Allow every <tool>.
func (u *ui) askRows(c *kanban.Card, a *askState) [][]tgbot.Button {
	allow, deny := u.phoneButton("Allow once", phoneAsk{c.ID, a.r.ID, true, -1, false}), u.phoneButton("Deny", phoneAsk{c.ID, a.r.ID, false, -1, false})
	allow.Style, deny.Style = "success", "danger"
	every := u.phoneButton("Allow every "+cmp.Or(a.r.Tool, "use"), phoneAsk{c.ID, a.r.ID, true, -1, true})
	return [][]tgbot.Button{{allow, deny}, {every}}
}

// rmRun sends job j, keeping in j.t what went; it stops at a failure.
func rmRun(ctx context.Context, bot *tgbot.Bot, j *rmJob) {
	t := &j.t
	fail := func(what string, err error) bool {
		if err == nil || tgbot.NotModified(err) {
			return false
		}
		j.failure = what + ": " + firstLine(err.Error())
		telemetry.Report("telegram "+what, err)
		return true
	}
	if j.act == "delete" {
		fail("delete a topic", bot.Topic(ctx, t.Chat, t.Thread, "delete"))
		return
	}
	if j.create {
		th, err := bot.NewTopic(ctx, t.Chat, j.name, 0)
		if fail("make a topic", err) {
			return
		}
		t.Thread, t.Name, j.name = th, j.name, ""
		hd, err := bot.Post(ctx, tgbot.Out{Chat: t.Chat, Thread: th, Markdown: j.head, Silent: true})
		if fail("send the header", err) {
			return
		}
		t.Header, t.Head, j.head = hd, j.head, ""
		if fail("pin the header", bot.Pin(ctx, t.Chat, hd)) {
			return
		}
	}
	if j.act == "reopen" {
		if fail("reopen a topic", bot.Topic(ctx, t.Chat, t.Thread, "reopen")) {
			return
		}
		t.Closed = false
	}
	if j.name != "" {
		if fail("rename a topic", bot.Rename(ctx, t.Chat, t.Thread, j.name)) {
			return
		}
		t.Name = j.name
	}
	if j.head != "" {
		if fail("change the header", bot.Change(ctx, t.Header, tgbot.Out{Chat: t.Chat, Markdown: j.head})) {
			return
		}
		t.Head = j.head
	}
	if j.edit != nil {
		if err := bot.Change(ctx, j.edit.Msg, tgbot.Out{Chat: t.Chat, Markdown: j.edit.post()}); err != nil && !tgbot.NotModified(err) {
			// gone (deleted in Telegram): the run goes on in a new message
			msg, err := bot.Post(ctx, tgbot.Out{Chat: t.Chat, Thread: t.Thread, Markdown: j.edit.post()})
			if fail("send the tools", err) {
				return
			}
			j.edit.Msg = msg
		}
		t.Tools = j.edit
	}
	for _, p := range j.posts {
		if _, err := bot.Post(ctx, tgbot.Out{Chat: t.Chat, Thread: t.Thread, Markdown: p}); fail("send a message", err) {
			return
		}
		t.Tools = nil // no longer the topic's last
	}
	if j.trail != nil {
		msg, err := bot.Post(ctx, tgbot.Out{Chat: t.Chat, Thread: t.Thread, Markdown: j.trail.post()})
		if fail("send the tools", err) {
			return
		}
		j.trail.Msg, t.Tools = msg, j.trail
	}
	t.Sent, t.Said = j.sent, j.said
	if j.askEnd != "" {
		end := bot.Change(ctx, t.AskMsg, tgbot.Out{Chat: t.Chat, Markdown: j.askEnd})
		if t.AskMedia != "" {
			end = bot.Caption(ctx, t.AskMsg, tgbot.Out{Chat: t.Chat, HTML: j.askEnd})
		}
		if fail("close a request", end) {
			return
		}
		t.Ask, t.AskMsg, t.AskText, t.AskMedia, t.AskCmd, t.AskPane, t.AskAfter = "", 0, "", "", "", "", 0
	}
	if j.ask != nil {
		o := *j.ask
		o.Chat, o.Thread = t.Chat, t.Thread
		var msg int64
		var err error
		if j.askFile != nil {
			msg, err = bot.Media(ctx, o, j.askKind, j.askName, j.askFile())
		} else {
			msg, err = bot.Post(ctx, o)
		}
		if fail("send a request", err) {
			return
		}
		t.Ask, t.AskMsg, t.AskText = j.askID, msg, cmp.Or(o.Markdown, o.HTML)
		t.AskMedia, t.AskCmd, t.AskPane, t.AskAfter = j.askKind, j.askCmd, j.askPane, j.askAfter
	}
	if j.askEdit != nil {
		o := *j.askEdit
		o.Chat = t.Chat
		edit := bot.Change(ctx, t.AskMsg, o)
		if t.AskMedia != "" {
			edit = bot.Caption(ctx, t.AskMsg, o)
		}
		if fail("change a request", edit) {
			return
		}
		t.AskText = cmp.Or(o.Markdown, o.HTML)
	}
	for _, op := range j.ops {
		if !rmDo(ctx, bot, t, op, fail) {
			return
		}
	}
}

// rmIncoming is what the user typed in card id's topic: /stop interrupts
// its Claude, anything else goes to it as the user's message.
func (u *ui) rmIncoming(id string, m *tgbot.Message) {
	text := strings.TrimSpace(m.Text)
	bot, chat, thread, msg := u.phone.bot, m.Chat.ID, m.Thread, m.ID
	reply := func(s string) {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			bot.Post(ctx, tgbot.Out{Chat: chat, Thread: thread, Text: s})
		}()
	}
	took := u.tgTake(m, reply, func(text, pic, _ string) {
		u.rm.from[id] = text
		if pic != "" {
			u.deliver(id, text, false, pic)
		} else {
			u.deliver(id, text, false)
		}
		go bot.React(context.Background(), chat, msg, "👀")
	})
	switch {
	case took:
	case m.Reply != nil && u.rmEditAsk(id, m.Reply.ID, text):
		go bot.React(context.Background(), chat, msg, "✍")
	case text == "":
		reply("Text, pictures, files and voice notes reach the card's Claude from here.")
	case strings.HasPrefix(text, "/stop"):
		u.stop(id)
		reply("Stopping its turn.")
	case strings.HasPrefix(text, "/drawings"):
		u.tgDrawings(chat, thread, u.b.Card(id).Org, id)
	case strings.HasPrefix(text, "/review"):
		u.tgReview(chat, thread, id)
	case strings.HasPrefix(text, "/canvas"):
		u.tgCanvas(chat, thread, id)
	case strings.HasPrefix(text, "/help"), strings.HasPrefix(text, "/start"):
		reply("Write here and it goes to this card's Claude as your message. /stop stops its turn, /review shows its branch, /canvas its canvas, /drawings its drawings. Buttons answer its requests.")
	default:
		u.rm.from[id] = text
		u.send(id, text)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			bot.React(ctx, chat, msg, "👀")
		}()
	}
}
