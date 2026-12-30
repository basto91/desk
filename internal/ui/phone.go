package ui

import (
	"cmp"
	"context"
	"fmt"
	"html"
	"slices"
	"strconv"
	"strings"
	"text/template"
	"time"

	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/orgs"
	"github.com/lfdominguez/desk/internal/telemetry"
	"github.com/lfdominguez/desk/internal/tgbot"
	"github.com/lfdominguez/desk/internal/tgfmt"
)

// The phone: settings.toml's [phone] Telegram bot brings what wants the
// user (a card's permission request or question, its turn, a block) to
// their phone while desk isn't in front of them. Buttons answer a request;
// a reply to a card's message is sent to it as the user's.

// pairFor is how long after desk starts a /start may pair a chat.
const pairFor = 10 * time.Minute

// phoneText caps a message's text (Telegram takes 4096).
const phoneText = 3500

type phoneState struct {
	bot       *tgbot.Bot
	chat      int64
	always    bool
	theme     string                        // [telegram] theme: tgThemeOf's default
	orgTheme  map[string]string             // an organization's own theme, by organization
	themes    map[string]*template.Template // the user's own (tgThemeDir), by name
	failed    map[string]bool               // themes that failed and were told so
	pairUntil time.Time
	next      int
	asks      map[string]phoneAsk      // a button's data → what it answers
	runs      map[string]func() string // a General chat button's data → what it does (remote_general.go)
	keep      map[string]bool          // those of runs whose message keeps its buttons when pressed
	cards     map[int64]string         // a message sent → its card's id, for replies
	sheets    map[int64]string         // a sheet with buttons sent → its Markdown, edited when one is pressed; dropped once edited, the oldest past phoneKeep
	sheetIDs  []int64                  // sheets' keys, oldest first
	gnAsked   bool                     // the Desk agent's turn was asked from here: its answer comes back (deskagent.go)
	gnSaid    []string                 // what it said this turn
	gnThread  int64                    // the topic its question came from
	thread    int64                    // the topic of the message being handled (0: the chat itself)
	topics    bool                     // the bot has topics in private chats (BotFather's switch)
	rework    *tgRework                // a suggestion whose Rework was tapped: the next message is its comment
	widget    *tgWidget                // the board widget that follows the board (remote_widget.go)
	last      map[int64]chan struct{}  // the last inOrder of each chat, closed once it ends
}

// inOrder runs send off the UI goroutine once the chat's earlier ones have
// ended: a goroutine each let a question overtake what was said before it.
// Call it on the UI goroutine.
func (p *phoneState) inOrder(chat int64, send func()) {
	if p.last == nil {
		p.last = map[int64]chan struct{}{}
	}
	prev, done := p.last[chat], make(chan struct{})
	p.last[chat] = done
	go func() {
		defer close(done)
		if prev != nil {
			<-prev
		}
		send()
	}()
}

// phoneAsk is one button: card's request req, allowed or not, or answered
// with option (-1 none); always allows every later use of its tool.
type phoneAsk struct {
	card, req string
	allow     bool
	option    int
	always    bool
}

// phoneBot makes the bot for settings p; tests replace it.
var phoneBot = func(token string) *tgbot.Bot { return &tgbot.Bot{Token: token} }

// startPhone starts the phone's bot when settings.toml has one; what it
// returns stops its polling.
func (u *ui) startPhone() (stop func()) {
	ctx, stop := context.WithCancel(context.Background())
	p := orgs.PhoneSettings()
	tok, err := p.Get()
	if err != nil || tok == "" {
		return stop
	}
	u.phone = &phoneState{bot: phoneBot(tok), chat: p.Chat, always: p.Always, pairUntil: time.Now().Add(pairFor),
		asks: map[string]phoneAsk{}, cards: map[int64]string{}}
	if p.Chat != 0 {
		u.gnMenu()
		u.phoneTopics()
	}
	u.phoneApply(p)
	u.startRemote()
	go u.phonePoll(ctx, u.phone.bot)
	return stop
}

// phoneApply takes p's quiet hours and redaction pattern into the bot
// (checked by Settings before they're saved: one that doesn't read
// changes nothing).
func (u *ui) phoneApply(p orgs.Phone) {
	tgfmt.Also(p.Redact)
	u.phone.theme, u.phone.orgTheme = p.Theme, map[string]string{}
	for org, o := range orgs.TelegramSettings().Orgs {
		if o.Theme != "" {
			u.phone.orgTheme[org] = o.Theme
		}
	}
	u.tgThemes()
	if u.phone.bot != nil {
		from, to, _ := quietSpan(p.Quiet)
		u.phone.bot.Quiet(from, to)
	}
}

// quietSpan reads quiet hours "22:00-07:00" as times of day; "" is none.
func quietSpan(s string) (from, to time.Duration, err error) {
	if strings.TrimSpace(s) == "" {
		return 0, 0, nil
	}
	a, b, ok := strings.Cut(strings.ReplaceAll(s, " ", ""), "-")
	t1, err1 := time.Parse("15:04", a)
	t2, err2 := time.Parse("15:04", b)
	if !ok || err1 != nil || err2 != nil {
		return 0, 0, fmt.Errorf("quiet hours are two times like 22:00-07:00")
	}
	day := func(t time.Time) time.Duration {
		return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute
	}
	return day(t1), day(t2), nil
}

// phoneSettled takes settings.toml's pairing and always into the running
// bot, after Settings saved them; unpaired, a /start pairs again for
// pairFor. A new token needs desk started again.
func (u *ui) phoneSettled() {
	ph := u.phone
	if ph == nil {
		return
	}
	p := orgs.PhoneSettings()
	if p.Chat == 0 && ph.chat != 0 {
		ph.pairUntil = time.Now().Add(pairFor)
	}
	ph.chat, ph.always = p.Chat, p.Always
	u.phoneApply(p)
}

// phonePoll hands each update to the UI goroutine until ctx ends; a failed
// poll waits a little, then tries again.
func (u *ui) phonePoll(ctx context.Context, bot *tgbot.Bot) {
	var offset int64
	for {
		us, err := bot.Updates(ctx, offset)
		if err != nil {
			if ctx.Err() == nil {
				telemetry.Report("telegram poll", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(phoneRetry):
			}
			continue
		}
		for _, up := range us {
			offset = up.ID + 1
			u.later(func() { u.phoneUpdate(up) })
		}
	}
}

// phoneRetry is how long a failed poll waits.
var phoneRetry = 5 * time.Second

// phoneUpdate acts on one update, on the UI goroutine: the pairing
// /start, a button pressed, a reply to a card's message.
func (u *ui) phoneUpdate(up tgbot.Update) {
	ph := u.phone
	if q := up.Widget; q != nil {
		if ph != nil && ph.chat != 0 && q.From.ID == ph.chat {
			u.tgWidgetQuery(q)
		}
		return
	}
	m := up.Message
	if up.Callback != nil {
		m = up.Callback.Message
	}
	if ph == nil || m == nil {
		return
	}
	if t := m.Chat.Type; t == "group" || t == "supergroup" {
		u.phoneGroup(up, m)
		return
	}
	if ph.chat == 0 {
		if strings.HasPrefix(m.Text, "/start") && time.Now().Before(ph.pairUntil) {
			ph.chat = m.Chat.ID
			if err := orgs.SetPhoneChat(ph.chat); err != nil {
				u.showToast("Phone: "+err.Error(), true)
			}
			u.showToast("Phone paired: Telegram chat "+strconv.FormatInt(ph.chat, 10), false)
			u.phoneSend("desk is paired with this chat: cards that need you come here. Write anything to ask desk, or /help.", nil, "")
			u.gnMenu()
			u.phoneTopics()
		}
		return
	}
	if m.Chat.ID != ph.chat { // anyone else who found the bot
		return
	}
	ph.thread = m.Thread // the General chat's answers go to the topic asked in
	if up.Callback == nil && u.tgReworkTake(m) {
		return
	}
	if cb := up.Callback; cb != nil && ph.runs[cb.Data] != nil {
		u.gnPress(cb, m, ph.runs[cb.Data])
		return
	}
	if cb := up.Callback; cb != nil {
		said := u.phonePress(ph.asks[cb.Data])
		bot, chat, msg, o := ph.bot, ph.chat, m.ID, u.phoneAnswered(m.ID, m.Text, said)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			bot.Answer(ctx, cb.ID, said)
			switch {
			case len(m.Photo) > 0: // a diff's picture (phonePic): its caption says it
				bot.Caption(ctx, msg, tgbot.Out{Chat: chat, Text: m.Caption + "\n\n→ " + said})
			case o.Text == "" && o.Markdown == "": // its body unknown: kept, the buttons taken off
				bot.Buttons(ctx, chat, msg, nil)
			default:
				if bot.Change(ctx, msg, o) == nil && o.Markdown != "" {
					u.later(func() { delete(u.phone.sheets, msg) })
				}
			}
		}()
		return
	}
	id := ""
	if m.Reply != nil {
		id = ph.cards[m.Reply.ID]
	}
	c := u.b.Card(id)
	if c != nil && u.tgTake(m, func(s string) { u.phoneSend(s, nil, "") }, func(text, pic, _ string) {
		if c := u.b.Card(id); c != nil {
			key := c.Key()
			if pic != "" {
				u.deliver(id, text, false, pic)
			} else {
				u.deliver(id, text, false)
			}
			u.phoneSend("Sent to "+key+".", nil, "")
		}
	}) {
		return
	}
	if c == nil || strings.TrimSpace(m.Text) == "" {
		u.gnText(m)
		return
	}
	key := c.Key() // before send: moving the card to In progress moves its slot
	u.send(id, m.Text)
	u.phoneSend("Sent to "+key+".", nil, "")
}

// phonePress answers the request a button stands for, if it still waits;
// what happened, for the phone.
func (u *ui) phonePress(pa phoneAsk) string {
	a := u.asks[pa.card]
	if pa.card == "" || a == nil || a.r.ID != pa.req {
		return "Already answered"
	}
	if pa.always {
		tool := a.r.Tool
		u.allowAll(pa.card)
		return "Allowed every " + cmp.Or(tool, "use")
	}
	if pa.option >= 0 {
		a.picks[0][pa.option] = true
		u.answerAsk(pa.card, true)
		return "Answered: " + a.r.Questions[0].Options[pa.option].Label
	}
	u.answerAsk(pa.card, pa.allow)
	return map[bool]string{true: "Allowed", false: "Denied"}[pa.allow]
}

// phoneTell sends card c's news, what, to the phone (from notifyChange) as
// a sheet: its request with buttons (an edit's diff as its picture), else
// what Claude said last; skipped while a desk window has the focus, unless
// [phone] always.
func (u *ui) phoneTell(c *kanban.Card, what string) {
	ph := u.phone
	if ph == nil || ph.chat == 0 || !ph.always && u.anyFocused() {
		return
	}
	if mode, _ := u.rmMirror(c); mode != orgs.MirrorOff { // its topic tells it
		return
	}
	if a := u.asks[c.ID]; a != nil && len(a.r.Questions) == 0 {
		if p := editPic(a, "<b>"+html.EscapeString(c.Key())+"</b> · "+html.EscapeString(what)+"\n"+html.EscapeString(tgfmt.Redact(c.Title))+"\n\n"); p != nil {
			u.phonePic(u.gtThread("inbox"), p, u.askRows(c, a), c.ID)
			return
		}
	}
	m := cardMsg("notice", c, u.columnOf(c.ID))
	var o tgbot.Out
	if a := u.asks[c.ID]; a != nil {
		m.Ask, o.Rows = u.rmAskMsg(c, a)
	} else if s := tgfmt.Redact(strings.TrimSpace(cmp.Or(c.Last, c.Note))); s != "" { // a block or failure may have only its note
		said := tgfmt.Split(s, phoneText) // a cut code block closed
		if len(said) > 1 {
			said[0] += "\n\n…"
		}
		m.Said, m.Foot = said[0], "Reply to this message to answer"
	}
	o.Markdown = u.tgMD(c.Org, m)
	if !tgShows(o.Markdown, m) { // too long to show its command: answered in desk
		o.Rows = nil
	}
	u.phonePost(u.gtThread("inbox"), o, c.ID)
}

// phoneKeep is how many buttons desk remembers; an older one's press is
// "Already answered".
var phoneKeep = 2000

// phoneData is a new button's data, prefix and its number; the button
// phoneKeep numbers back is forgotten.
func (u *ui) phoneData(prefix string) string {
	ph := u.phone
	ph.next++
	old := fmt.Sprint(ph.next - phoneKeep)
	delete(ph.asks, "p"+old)
	delete(ph.runs, "g"+old)
	delete(ph.keep, "g"+old)
	return fmt.Sprint(prefix, ph.next)
}

// phoneButton is a button standing for pa.
func (u *ui) phoneButton(label string, pa phoneAsk) tgbot.Button {
	data := u.phoneData("p")
	u.phone.asks[data] = pa
	return tgbot.Button{Text: label, Data: data}
}

// phoneSend sends text off the UI goroutine; a card's message is kept for
// the replies to it.
func (u *ui) phoneSend(text string, rows [][]tgbot.Button, card string) {
	u.phoneSendIn(u.phone.thread, text, rows, card)
}

// phoneSendIn is phoneSend into the private chat's topic thread.
func (u *ui) phoneSendIn(thread int64, text string, rows [][]tgbot.Button, card string) {
	u.phonePost(thread, tgbot.Out{Text: text, Rows: rows}, card)
}

// phonePost sends o into the private chat's topic thread off the UI
// goroutine, in the order sent; a card's message is kept for the replies
// to it, a rich one's Markdown for the edit a button press makes
// (phoneAnswered).
func (u *ui) phonePost(thread int64, o tgbot.Out, card string) {
	bot := u.phone.bot
	o.Chat, o.Thread = u.phone.chat, thread
	u.phone.inOrder(o.Chat, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		id, err := bot.Post(ctx, o)
		u.later(func() {
			if err != nil {
				u.showToast("Phone: "+err.Error(), true)
				return
			}
			if card != "" {
				u.phone.cards[id] = card
			}
			if o.Markdown != "" && len(o.Rows) > 0 {
				u.phone.keepSheet(id, o.Markdown)
			}
		})
	})
}

// keepSheet keeps sheet md of message id for phoneAnswered; past
// phoneKeep the oldest goes, as its buttons are forgotten by then too.
func (p *phoneState) keepSheet(id int64, md string) {
	if p.sheets == nil { // made on the first, as tests' own phones lack it
		p.sheets = map[int64]string{}
	}
	p.sheets[id] = md
	p.sheetIDs = append(p.sheetIDs, id)
	for len(p.sheetIDs) > phoneKeep {
		delete(p.sheets, p.sheetIDs[0])
		p.sheetIDs = p.sheetIDs[1:]
	}
}

// phoneAnswered is message msg once a button answered it: what was said
// under it, the buttons gone; a sheet stays one (its Markdown kept by
// phonePost), else text is the message's own. A sheet desk no longer
// holds (sent before a restart) has no text a bot can read back: the
// zero Out, which takes only its buttons off.
func (u *ui) phoneAnswered(msg int64, text, said string) tgbot.Out {
	if md, ok := u.phone.sheets[msg]; ok {
		return tgbot.Out{Chat: u.phone.chat, Markdown: md + "\n\n" + tgFoot("→ "+tgfmt.Escape(said))}
	}
	if text == "" {
		return tgbot.Out{}
	}
	return tgbot.Out{Chat: u.phone.chat, Text: text + "\n\n→ " + said}
}

// anyFocused says whether one of desk's windows has the focus.
func (u *ui) anyFocused() bool {
	if u.mainPane.focused {
		return true
	}
	for _, d := range u.detached {
		if d.p.focused {
			return true
		}
	}
	return false
}

// phoneGroup is an update from a group, heeded only from the paired chat's
// own user (a private chat's id is its user's): /link, a button under a
// topic's request (its message changes once the request is gone), what's
// typed in a card's topic.
func (u *ui) phoneGroup(up tgbot.Update, m *tgbot.Message) {
	ph := u.phone
	if cb := up.Callback; cb != nil {
		if ph.chat == 0 || cb.From.ID != ph.chat {
			return
		}
		if f := ph.runs[cb.Data]; f != nil { // a button that runs: its buttons come off
			u.gnPress(cb, m, f)
			return
		}
		said := u.phonePress(ph.asks[cb.Data])
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			ph.bot.Answer(ctx, cb.ID, said)
		}()
		return
	}
	if ph.chat == 0 || m.From.ID != ph.chat {
		return
	}
	if u.tgReworkTake(m) {
		return
	}
	if strings.HasPrefix(m.Text, "/link") {
		u.phoneLink(m)
		return
	}
	id := u.rmCardOf(m.Chat.ID, m.Thread)
	if org, ok := strings.CutPrefix(id, "infra:"); ok {
		u.rmInfraIncoming(org, m)
	} else if id != "" && u.b.Card(id) != nil {
		u.rmIncoming(id, m)
	}
}

// phoneLink is /link Acme in a group the user made: that forum group is
// the organization's in Desk Control, mirrored fully unless Settings says
// how already. A group desk didn't make can't go in the folder.
func (u *ui) phoneLink(m *tgbot.Message) {
	name := strings.TrimSpace(strings.TrimPrefix(m.Text, "/link"))
	if strings.HasPrefix(name, "@") { // /link@desk_bot Acme
		_, name, _ = strings.Cut(name, " ")
		name = strings.TrimSpace(name)
	}
	i := slices.IndexFunc(u.orgList, func(o string) bool { return strings.EqualFold(o, name) })
	var reply string
	switch {
	case name == "":
		reply = "Say which organization: /link Acme"
	case i < 0:
		reply = "desk has no organization called " + name + ". It has: " + strings.Join(u.orgList, ", ") + "."
	case !m.Chat.IsForum:
		reply = "Turn on Topics in this group's settings first, then /link again: each card gets a topic."
	default:
		org := u.orgList[i]
		o := orgs.TelegramSettings().Orgs[org]
		if o.Chat != m.Chat.ID {
			o.Channel, o.Access = 0, 0
		}
		o.Chat = m.Chat.ID
		if o.Mirror == orgs.MirrorOff {
			o.Mirror = orgs.MirrorFull
		}
		if err := orgs.SetTelegramOrg(org, o); err != nil {
			reply = "Not linked: " + firstLine(err.Error())
			break
		}
		reply = "Linked: this group is " + org + "'s in desk. Its cards get a topic each."
		u.showToast("Telegram: a group linked to "+org, false)
		defer u.rmConfig()
	}
	bot, chat, thread := u.phone.bot, m.Chat.ID, m.Thread
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		bot.Post(ctx, tgbot.Out{Chat: chat, Thread: thread, Text: reply})
	}()
}
