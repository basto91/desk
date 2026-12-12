package ui

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/lfdominguez/desk/internal/infra"
	"github.com/lfdominguez/desk/internal/orgs"
	"github.com/lfdominguez/desk/internal/tgbot"
	"github.com/lfdominguez/desk/internal/tgfmt"
)

// Desk Control's Infra topic: a mirrored organization with an infra
// session gets one topic (its key "infra:<org>" among the cards'), named
// "Infra" for good (a rename posts a service line, so the state lives in
// the pinned header, edited in place): the organization's own tab, what
// its terminals run, and the card tabs (each has its card's topic). Its
// own Claude's replies follow (not in Notify) with the turn's commands,
// files and notes folded under; each approval comes as remote_infra_ask.go
// shows it, and its result after. A lost link, and new Nagios alerts when
// asked for, post with a button. What's typed or said (a voice note) there
// goes to the organization's infra Claude; /screen shows a terminal when
// Settings allows it, /servers opens one, /quick sends a saved request. A
// card's infra session's news already reaches the card's topic, as peer
// messages, and its approvals go there too when the card has a topic.

// The infra workspace as Desk Control reaches it; tests replace them.
var (
	infraAnswer  = (*infra.Workspace).Answer
	infraSay     = (*infra.Workspace).Say
	infraEdit    = (*infra.Workspace).Edit
	infraConnect = (*infra.Workspace).Connect
	infraHosts   = func(w *infra.Workspace, org string) (hosts []string) {
		if w == nil {
			return nil
		}
		for _, o := range w.Tree() {
			for _, g := range o.Groups {
				for _, h := range g.Hosts {
					if o.Name == org {
						hosts = append(hosts, h.Name)
					}
				}
			}
		}
		return hosts
	}
)

// rmInfraKey is org's Infra topic's key in the topics.
func rmInfraKey(org string) string { return "infra:" + org }

// infraStatus takes the infra tabs' status (infra.Workspace.OnStatus) and
// catches the topics up.
func (u *ui) infraStatus(ss []infra.TabStatus) {
	u.infraStat = ss
	u.remoteKick()
}

// infraAsk is card key's own infra session and the first approval it
// waits on; nil when none.
func (u *ui) infraAsk(key string) (*infra.TabStatus, *infra.Approval) {
	for i := range u.infraStat {
		if s := &u.infraStat[i]; s.Card == key {
			if len(s.Pending) > 0 {
				return s, &s.Pending[0]
			}
			return s, nil
		}
	}
	return nil, nil
}

// rmCardTakes says whether card key's topic shows its infra session's
// approvals (the Infra topic does otherwise): it's mirrored and has a
// topic, or a conversation that makes one.
func (u *ui) rmCardTakes(key string) bool {
	c := u.cardOfKey(key)
	if c == nil {
		return false
	}
	mode, _ := u.rmMirror(c)
	return mode != orgs.MirrorOff && (u.rm.topics[c.ID] != nil || len(u.chat(c.ID)) > 0)
}

// rmInfras is each mirrored organization's Infra topic's job; seen gets
// their keys.
func (u *ui) rmInfras(seen map[string]bool) (jobs []*rmJob) {
	for org, o := range u.rm.orgs {
		seen[rmInfraKey(org)] = true
		if j := u.rmInfra(org, o); j != nil {
			jobs = append(jobs, j)
		}
	}
	return jobs
}

// rmTabMark is a tab's state as an emoji.
func rmTabMark(state string) string {
	return cmp.Or(map[string]string{"approval": "🔐", "working": "🟢", "your turn": "🟡"}[state], "⏸")
}

// rmInfra is org's Infra topic's job (nil: nothing to do).
func (u *ui) rmInfra(org string, o orgs.TelegramOrg) *rmJob {
	var tabs []infra.TabStatus
	for _, s := range u.infraStat {
		if s.Org == org {
			tabs = append(tabs, s)
		}
	}
	key := rmInfraKey(org)
	t := u.rm.topics[key]
	if o.Chat == 0 || o.Mirror == orgs.MirrorOff || t == nil && len(tabs) == 0 {
		return nil
	}
	j := &rmJob{id: key}
	if t == nil {
		j.create, j.t = true, rmTopic{Chat: o.Chat}
	} else {
		j.t = *t
	}
	var own, from *infra.TabStatus
	var first *infra.Approval
	var cards []string
	var panes []infra.PaneStatus // every tab's, for the commands followed
	for i := range tabs {
		s := &tabs[i]
		panes = append(panes, s.Panes...)
		if first == nil && len(s.Pending) > 0 && (s.Card == "" || !u.rmCardTakes(s.Card)) {
			first, from = &s.Pending[0], s
		}
		if s.Card != "" {
			cards = append(cards, s.Card)
		} else {
			own = s
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "🖥 **Infra · %s**\n", tgfmt.Escape(org))
	if own != nil {
		fmt.Fprintf(&b, "\n%s **%s** · %s\n", rmTabMark(own.State), tgfmt.Escape(own.Name), tgfmt.Escape(own.State))
		for _, p := range own.Panes {
			lost := ""
			if p.Lost {
				lost = " · 🔌 link lost"
			}
			fmt.Fprintf(&b, "- %s %s%s\n", rmCode(p.Name), tgfmt.Escape(p.Status), lost)
		}
	} else {
		b.WriteString("\n_No infra session open._\n")
	}
	if len(cards) > 0 {
		b.WriteString("\nCard tabs: " + tgfmt.Escape(strings.Join(cards, ", ")) + "\n")
	}
	b.WriteString("\n/servers · /quick · /screen · /help")
	if head := strings.TrimSpace(b.String()); head != j.t.Head {
		j.head = head
	}
	if j.create || j.t.Name != "Infra" { // an older desk's "🟢 Infra" renamed once
		j.name = "Infra"
	}
	j.sent, j.said = j.t.Sent, j.t.Said
	if own != nil && o.Mirror != orgs.MirrorNotify && own.State != "working" {
		var parts []string
		if own.Last != "" && own.Last != j.t.Said {
			j.said = own.Last
			parts = append(parts, tgfmt.Redact(own.Last))
		}
		if sum := rmTurn(*own); sum != "" && sum != j.t.Sum && own.State != "approval" { // the turn ended
			j.t.Sum, j.dirty = sum, true
			parts = append(parts, sum)
		}
		if len(parts) > 0 {
			j.posts = tgfmt.Split(strings.Join(parts, "\n\n"), tgfmt.RichMax)
		}
	}
	if first != nil || strings.HasPrefix(j.t.Ask, "infra:") {
		if from == nil {
			from = &infra.TabStatus{}
		}
		u.rmInfraAsk(j, org, from, first)
	}
	u.rmFollow(j, panes)
	if own != nil {
		u.rmLost(j, own.Panes)
	}
	u.rmAlerts(j, org, o)
	if !j.create && j.name == "" && j.head == "" && len(j.posts) == 0 && j.said == j.t.Said && !j.busy() {
		return nil
	}
	return j
}

// clipKeep is s cut to n runes with … where it was cut, its lines kept
// (tgfmt.Clip makes one line).
func clipKeep(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// rmInfraIncoming is what the user sent in org's Infra topic: a command,
// a reply that edits the approval it answers, else a message (typed, or a
// voice note's words) for the organization's infra Claude.
func (u *ui) rmInfraIncoming(org string, m *tgbot.Message) {
	text := strings.TrimSpace(m.Text)
	bot, chat, thread, msg := u.phone.bot, m.Chat.ID, m.Thread, m.ID
	post := func(o tgbot.Out) {
		o.Chat, o.Thread = chat, thread
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			bot.Post(ctx, o)
		}()
	}
	react := func(emoji string) {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			bot.React(ctx, chat, msg, emoji)
		}()
	}
	say := func(text string) {
		if !infraSay(u.infra, org, text) {
			post(tgbot.Out{Text: "desk has no infra for " + org + " now."})
			return
		}
		react("👀")
	}
	switch {
	case m.Voice != nil:
		u.tgVoice(m, func(s string) { post(tgbot.Out{Text: s}) }, func(text, _, _ string) { say(text) })
	case m.Reply != nil && u.rmEditAsk(rmInfraKey(org), m.Reply.ID, text):
		react("✍")
	case text == "":
		post(tgbot.Out{Text: "Text and voice notes reach the infra Claude from here."})
	case strings.HasPrefix(text, "/screen"):
		o, pic := u.rmScreen(org, strings.TrimSpace(strings.TrimPrefix(text, "/screen")))
		if pic == nil {
			post(o)
			break
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			if _, err := bot.SendFile(ctx, chat, thread, "photo", "screen.png", pic, o.Text, nil); err != nil {
				u.later(func() { u.showToast("Telegram: "+firstLine(err.Error()), true) })
			}
		}()
	case strings.HasPrefix(text, "/servers"):
		post(u.rmServers(org))
	case strings.HasPrefix(text, "/quick"):
		post(u.rmQuick(org))
	case strings.HasPrefix(text, "/help"), strings.HasPrefix(text, "/start"):
		post(tgbot.Out{Text: "Write or say (a voice note) here and it goes to " + org + "'s infra Claude. Buttons answer what it waits on; reply to an approval with a command to run that instead. " +
			"/servers opens a terminal on a server, /quick sends a saved request, /screen shows a terminal (/screen web1) when Settings → Telegram allows it."})
	default:
		say(text)
	}
}

// rmServersMax is the most servers /servers lists.
const rmServersMax = 60

// rmServers is org's servers as buttons that open a terminal on one, in
// the organization's own infra tab.
func (u *ui) rmServers(org string) tgbot.Out {
	hosts := infraHosts(u.infra, org)
	if len(hosts) == 0 {
		return tgbot.Out{Text: "desk has no servers for " + org + "."}
	}
	o := tgbot.Out{Text: "Open a terminal on:"}
	w := u.infra
	for i, h := range hosts[:min(len(hosts), rmServersMax)] {
		if i%2 == 0 {
			o.Rows = append(o.Rows, nil)
		}
		o.Rows[len(o.Rows)-1] = append(o.Rows[len(o.Rows)-1], u.gnKeepButton(h, "", func() string {
			if !infraConnect(w, org, h) {
				return "desk has no infra for " + org + " now"
			}
			return "Opening " + h
		}))
	}
	if len(hosts) > rmServersMax {
		o.Text += fmt.Sprintf(" (the first %d of %d)", rmServersMax, len(hosts))
	}
	return o
}

// rmQuick is org's saved requests ([telegram.orgs.<org>] quick) as
// buttons, each sent to its infra Claude on a tap.
func (u *ui) rmQuick(org string) tgbot.Out {
	qs := u.rm.orgs[org].Quick
	if len(qs) == 0 {
		return tgbot.Out{Text: "No quick requests for " + org + " yet: list them as quick = [\"Disk usage on all servers\"] under [telegram.orgs." + org + "] in desk's settings.toml."}
	}
	o, w := tgbot.Out{Text: "Send to the infra Claude:"}, u.infra
	for _, q := range qs {
		o.Rows = append(o.Rows, []tgbot.Button{u.gnKeepButton(tgfmt.Clip(q, 60), "", func() string {
			if !infraSay(w, org, q) {
				return "desk has no infra for " + org + " now"
			}
			return "Sent"
		})})
	}
	return o
}

// rmScreen is a terminal of org's infra: the pane named host, else the
// first one running something, else the first. A picture with o.Text its
// caption, or o alone (a refusal, or a pane without a picture or with
// something tgfmt.Redact masks on it: its text, masked).
func (u *ui) rmScreen(org, host string) (o tgbot.Out, pic []byte) {
	if !orgs.PhoneSettings().Screen {
		return tgbot.Out{Text: "/screen is off: turn on \"Let /screen show a terminal\" in desk's Settings → Telegram."}, nil
	}
	var pick *infra.PaneStatus
	for _, s := range u.infraStat {
		for i := range s.Panes {
			p := &s.Panes[i]
			switch {
			case s.Org != org:
			case host != "" && strings.EqualFold(p.Name, host):
				pick = p
			case host == "" && pick == nil, host == "" && strings.HasPrefix(p.Status, "running") && !strings.HasPrefix(pick.Status, "running"):
				pick = p
			}
		}
	}
	if pick == nil {
		return tgbot.Out{Text: "No terminal open in " + org + "'s infra" + map[bool]string{true: "", false: " called " + host}[host == ""] + "."}, nil
	}
	scr := strings.TrimRight(pick.Screen(), "\n ")
	masked := tgfmt.Redact(scr)
	if pick.Picture != nil && masked == scr { // a picture can't be masked: only a screen with nothing to mask goes as one
		return tgbot.Out{Text: "🖥 " + pick.Name + " · " + pick.Status}, pick.Picture()
	}
	why := ""
	if pick.Picture != nil {
		why = "\n" + tgfmt.Escape("As text: something on it is masked.")
	}
	return tgbot.Out{Markdown: "🖥 `" + strings.ReplaceAll(pick.Name, "`", "'") + "` · " + tgfmt.Escape(pick.Status) + why + "\n\n" + tgfmt.Fence("", clipKeep(masked, 3500))}, nil
}
