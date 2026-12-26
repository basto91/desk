package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/infra"
	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/links"
	"github.com/lfdominguez/desk/internal/orgs"
	"github.com/lfdominguez/desk/internal/tgbot"
	"github.com/lfdominguez/desk/internal/tgbot/tgfake"
	"github.com/lfdominguez/desk/internal/tgsetup"
)

// said is the text of the last plain message sent.
func said(f *tgfake.Server) string { return fmt.Sprint(f.Last("sendMessage")["text"]) }

// infraCalls is what the fake infra workspace was asked.
type infraCalls struct{ answers, says, edits, connects []string }

// infraFake replaces the infra workspace's calls with fakes that record.
func infraFake(t *testing.T) *infraCalls {
	c := &infraCalls{}
	replace(t, &infraAnswer, func(_ *infra.Workspace, id int, v string) { c.answers = append(c.answers, fmt.Sprint(id, v)) })
	replace(t, &infraSay, func(_ *infra.Workspace, org, text string) bool { c.says = append(c.says, org+": "+text); return true })
	replace(t, &infraEdit, func(_ *infra.Workspace, id int, cmd string) { c.edits = append(c.edits, fmt.Sprint(id, " ", cmd)) })
	replace(t, &infraConnect, func(_ *infra.Workspace, org, host string) bool {
		c.connects = append(c.connects, org+"/"+host)
		return true
	})
	replace(t, &infraHosts, func(*infra.Workspace, string) []string { return []string{"web1", "db1", "cache1"} })
	return c
}

// button is text's button's callback data in the reply_markup of sent
// message params p (a JSON body's object, or a form's JSON text).
func button(t *testing.T, p map[string]any, text string) string {
	t.Helper()
	b, _ := json.Marshal(p["reply_markup"])
	if s, ok := p["reply_markup"].(string); ok {
		b = []byte(s)
	}
	var kb struct {
		Rows [][]tgbot.Button `json:"inline_keyboard"`
	}
	json.Unmarshal(b, &kb)
	for _, r := range kb.Rows {
		for _, btn := range r {
			if btn.Text == text {
				return btn.Data
			}
		}
	}
	t.Fatalf("no %q in %s", text, b)
	return ""
}

// TestRemoteInfraCards: a card's infra session's approval comes to the
// card's topic (after the card's own request), not the Infra topic, unless
// the card has no topic; /screen sends a pane's picture, as masked text
// when something on it is masked.
func TestRemoteInfraCards(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	calls := infraFake(t)
	c := h.u.b.Add(h.u.b.Column("In progress"), kanban.Card{Title: "Fix DNS", Org: "Acme", Status: kanban.StatusWorking})
	h.u.say(c.ID, "you", "fix the DNS")
	h.u.save()
	key := h.u.b.Card(c.ID).Key()
	h.u.asks[c.ID] = &askState{r: &claude.Request{ID: "r1", Tool: "Bash", Line: "dig example.com"}}
	h.u.infraStatus([]infra.TabStatus{
		{Org: "Acme", Card: key, Name: "Acme · " + key, State: "approval", Pending: []infra.Approval{{ID: 20, Host: "ns1", Cmd: "systemctl reload bind9"}}},
		{Org: "Acme", Card: "DESK-99", Name: "Acme · DESK-99", State: "approval", Pending: []infra.Approval{{ID: 21, Cmd: "uptime"}}},
	})
	if top := h.topicOf(c.ID); top.Ask != "r1" {
		t.Fatalf("the card's own request first: %q", top.Ask)
	}
	if top := h.topicOf(rmInfraKey("Acme")); top.Ask != "infra:21" {
		t.Fatalf("a card without a topic: Infra's %q", top.Ask)
	}
	delete(h.u.asks, c.ID)
	h.u.save()
	if top := h.topicOf(c.ID); top.Ask != "infra:20" || !strings.Contains(top.AskText, "wants to run on `ns1`") {
		t.Fatalf("card's topic %+v", top)
	}
	h.u.phoneUpdate(groupPress(42, buttonData(t, f, "Allow")))
	if strings.Join(calls.answers, ",") != "20y" {
		t.Fatalf("answers %v", calls.answers)
	}
	shown := "$ "
	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Card: key, Name: "Acme · " + key, State: "working",
		Panes: []infra.PaneStatus{{Name: "ns1", Status: "idle prompt", Screen: func() string { return shown }, Picture: func() []byte { return []byte("\x89PNG pic") }}}}})
	if top := h.topicOf(c.ID); top.Ask != "" {
		t.Fatalf("still asking %q", top.Ask)
	}
	settingsFile(t, "[telegram]\ntoken = \"T0K\"\nchat_id = 42\nscreen = true\n[telegram.orgs.Acme]\nmirror = \"full\"\nchat_id = -100555\n")
	h.u.phoneUpdate(groupMsg(42, h.topicOf(rmInfraKey("Acme")).Thread, "/screen"))
	h.pumpUntil("photo", func() bool { return f.Last("sendPhoto") != nil })
	if p := f.Last("sendPhoto"); fmt.Sprint(p["caption"]) != "🖥 ns1 · idle prompt" {
		t.Fatalf("photo %v", p)
	}
	shown = "$ export TOKEN=ghp_abcdefghijklmnopqrstuvwxyz0123456789"
	n := len(posted(f))
	h.u.phoneUpdate(groupMsg(42, h.topicOf(rmInfraKey("Acme")).Thread, "/screen"))
	h.pumpUntil("masked text", func() bool { return len(posted(f)) > n })
	if got := posted(f)[n]; !strings.Contains(got, "something on it is masked") || strings.Contains(got, "ghp_abc") || len(f.Calls("sendPhoto")) != 1 {
		t.Fatalf("a secret on screen: %s", got)
	}
	shown = "$ "
	f.Fail("sendPhoto", "Bad Request: no")
	h.u.phoneUpdate(groupMsg(42, h.topicOf(rmInfraKey("Acme")).Thread, "/screen"))
	h.pumpUntil("toast", func() bool { return strings.Contains(h.u.toast, "Telegram: ") })
}

// TestRemoteInfra: a mirrored organization's infra gets an Infra topic,
// named so for good, a header of its own tab and terminals with the card
// tabs on one line, its Claude's replies, and each approval with Allow,
// Deny, Always, Explain and Copy (a long diff as a document, without
// Always), answered from the topic; what's typed there goes to its Claude;
// /screen shows a terminal only when Settings allows.
func TestRemoteInfra(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	calls := infraFake(t)

	h.u.infraStatus(nil) // no session: no topic
	if h.topicOf(rmInfraKey("Acme")) != nil {
		t.Fatal("a topic without infra")
	}
	web := infra.PaneStatus{Name: "web1", Status: "running make deploy", Screen: func() string { return "$ make deploy\nok\n" }}
	db := infra.PaneStatus{Name: "db1", Status: "idle prompt", Screen: func() string { return "$ " }}
	h.u.infraStatus([]infra.TabStatus{
		{Org: "Acme", Name: "Acme", State: "approval", Last: "Disk is fine.", Panes: []infra.PaneStatus{db, web},
			Pending: []infra.Approval{{ID: 7, Host: "web1", Cmd: "systemctl restart nginx", Reason: "reload the config"}}},
		{Org: "Acme", Card: "DESK-3", Name: "Acme · DESK-3", State: "working", Last: "not posted", Panes: []infra.PaneStatus{{Name: "app9", Status: "idle prompt"}}},
		{Org: "Globex", Name: "Globex", State: "idle"}, // not mirrored
	})
	top := h.topicOf(rmInfraKey("Acme"))
	if top == nil || top.Name != "Infra" || h.topicOf(rmInfraKey("Globex")) != nil {
		t.Fatalf("topic %+v", top)
	}
	ps := strings.Join(posted(f), "\n=====\n")
	for _, want := range []string{"Infra · Acme", "🔐 **Acme** · approval", "- `web1` running make deploy", "Card tabs: DESK\\-3", "Disk is fine.",
		"Acme wants to run on `web1`", "reload the config", "systemctl restart nginx"} {
		if !strings.Contains(ps, want) {
			t.Fatalf("no %q in %s", want, ps)
		}
	}
	if strings.Contains(ps, "not posted") || strings.Contains(ps, "app9") {
		t.Fatal("a card session's reply or pane in the Infra topic")
	}
	if !strings.Contains(js(f.Last("sendRichMessage")["reply_markup"]), `"copy_text":{"text":"systemctl restart nginx"}`) {
		t.Fatalf("no Copy: %v", f.Last("sendRichMessage")["reply_markup"])
	}
	buttonData(t, f, "Explain")
	h.u.phoneUpdate(groupPress(42, buttonData(t, f, "Always")))
	h.u.phoneUpdate(groupPress(7, buttonData(t, f, "Allow"))) // a stranger
	h.u.phoneUpdate(groupPress(42, buttonData(t, f, "Allow")))
	if strings.Join(calls.answers, ",") != "7a,7y" {
		t.Fatalf("answers %v", calls.answers)
	}
	h.pumpUntil("answered", func() bool { return f.Last("answerCallbackQuery") != nil })

	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "approval", Last: "Disk is fine.", Panes: []infra.PaneStatus{web},
		Pending:  []infra.Approval{{ID: 8, Cmd: "--- a\n+++ b\n" + strings.Repeat("x", 4000), Title: "Edit /etc/hosts", Fixed: true}},
		Answered: map[int]string{7: "always"}}})
	top = h.topicOf(rmInfraKey("Acme"))
	if top.Ask != "infra:8" || top.AskMedia != "photo" || !strings.Contains(fmt.Sprint(f.Last("editMessageText")), "→ always") {
		t.Fatalf("ask %+v, edit %v", top, f.Last("editMessageText"))
	}
	pic, doc := f.Last("sendPhoto"), f.Last("sendDocument")
	if !strings.HasPrefix(fmt.Sprint(pic["file"]), "\x89PNG") || pic["parse_mode"] != "HTML" || !strings.Contains(fmt.Sprint(pic["caption"]), "<b>Edit /etc/hosts</b>") ||
		!strings.Contains(fmt.Sprint(pic["caption"]), "follows as a file") || strings.Contains(fmt.Sprint(pic["reply_markup"]), "Always") ||
		!strings.Contains(fmt.Sprint(pic["reply_markup"]), "Allow") {
		t.Fatalf("diff approval %v", pic)
	}
	if !strings.HasPrefix(fmt.Sprint(doc["file"]), "--- a\n+++ b\nxxx") || doc["file_name"] != "change.diff" {
		t.Fatalf("the diff's document %v", doc)
	}
	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "working", Last: "Disk is fine."}})
	if top = h.topicOf(rmInfraKey("Acme")); top.Name != "Infra" || !strings.Contains(top.Head, "🟢 **Acme** · working") || len(f.Calls("editForumTopic")) != 0 {
		t.Fatalf("working: %+v, renames %v", top, f.Calls("editForumTopic"))
	}
	if c := f.Last("editMessageCaption"); c == nil || !strings.Contains(fmt.Sprint(c["caption"]), "<b>→ answered</b>") {
		t.Fatalf("the document's caption not closed: %v", c)
	}
	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "your turn", Last: "Restarted."}})
	if top = h.topicOf(rmInfraKey("Acme")); top.Ask != "" || top.Said != "Restarted." {
		t.Fatalf("after %+v", top)
	}
	n := len(posted(f))
	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "your turn", Last: "Restarted."}})
	h.u.infraStatus(nil) // closed: the header says so
	if h.topicOf(rmInfraKey("Acme")); len(posted(f)) != n || !strings.Contains(h.u.rm.topics[rmInfraKey("Acme")].Head, "No infra session open") {
		t.Fatalf("posted again, or head %q", h.u.rm.topics[rmInfraKey("Acme")].Head)
	}

	msg := func(text string) string {
		k := len(f.Calls("sendMessage"))
		h.u.phoneUpdate(groupMsg(42, top.Thread, text))
		h.pumpUntil(text, func() bool { return len(f.Calls("sendMessage")) > k })
		return said(f)
	}
	h.u.phoneUpdate(groupMsg(42, top.Thread, "restart nginx"))
	h.pumpUntil("seen", func() bool { return f.Last("setMessageReaction") != nil })
	if strings.Join(calls.says, ",") != "Acme: restart nginx" {
		t.Fatalf("says %v", calls.says)
	}
	replace(t, &infraSay, func(*infra.Workspace, string, string) bool { return false })
	if got := msg("again"); !strings.Contains(got, "no infra for Acme") {
		t.Fatalf("no infra: %s", got)
	}
	if got := msg(""); !strings.Contains(got, "Text and voice notes") {
		t.Fatalf("empty: %s", got)
	}
	if got := msg("/help"); !strings.Contains(got, "infra Claude") {
		t.Fatalf("help: %s", got)
	}
	if got := msg("/screen"); !strings.Contains(got, "/screen is off") {
		t.Fatalf("screen off: %s", got)
	}
	settingsFile(t, "[telegram]\ntoken = \"T0K\"\nchat_id = 42\nscreen = true\n[telegram.orgs.Acme]\nmirror = \"full\"\nchat_id = -100555\n")
	if got := msg("/screen"); !strings.Contains(got, "No terminal open in Acme's infra.") {
		t.Fatalf("no terminal: %s", got)
	}
	h.u.infraStat = []infra.TabStatus{{Org: "Globex", Panes: []infra.PaneStatus{web}}, {Org: "Acme", Panes: []infra.PaneStatus{db, web}}}
	screen := func(text string) string {
		k := len(posted(f))
		h.u.phoneUpdate(groupMsg(42, top.Thread, text))
		h.pumpUntil(text, func() bool { return len(posted(f)) > k })
		return posted(f)[k]
	}
	if got := screen("/screen"); !strings.Contains(got, "`web1` · running make deploy") || !strings.Contains(got, "$ make deploy\nok\n```") {
		t.Fatalf("screen: %s", got)
	}
	if got := screen("/screen DB1"); !strings.Contains(got, "`db1`") {
		t.Fatalf("screen db1: %s", got)
	}
	if got := msg("/screen web9"); !strings.Contains(got, "called web9") {
		t.Fatalf("screen none: %s", got)
	}
}

// TestRemoteInfraRename: an Infra topic an older desk named by its state
// is renamed once to "Infra".
func TestRemoteInfraRename(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	infraFake(t)
	h.u.rm.topics[rmInfraKey("Acme")] = &rmTopic{Chat: -100555, Thread: 5, Header: 6, Name: "🟢 Infra"}
	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "working"}})
	h.topicOf(rmInfraKey("Acme"))
	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "your turn"}})
	h.topicOf(rmInfraKey("Acme"))
	if r := f.Calls("editForumTopic"); len(r) != 1 || r[0].Params["name"] != "Infra" {
		t.Fatalf("renames %v", r)
	}
}

// TestRemoteInfraPhoto: with /screen allowed, an approval comes as the
// picture of its pane, the command its caption, with the buttons; a screen
// with something to mask on it keeps it text.
func TestRemoteInfraPhoto(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	infraFake(t)
	settingsFile(t, "[telegram]\ntoken = \"T0K\"\nchat_id = 42\nscreen = true\n[telegram.orgs.Acme]\nmirror = \"full\"\nchat_id = -100555\n")
	h.u.rmConfig()
	shown := "$ ls\n"
	pane := infra.PaneStatus{Name: "web1", Status: "idle prompt", Screen: func() string { return shown }, Picture: func() []byte { return []byte("\x89PNG pic") }}
	ask := func(id int) {
		h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "approval", Panes: []infra.PaneStatus{pane},
			Pending: []infra.Approval{{ID: id, Host: "web1", Cmd: "df -h <x>", Reason: "check the disk"}}}})
		h.topicOf(rmInfraKey("Acme"))
	}
	ask(1)
	p := f.Last("sendPhoto")
	if p == nil || p["parse_mode"] != "HTML" || !strings.Contains(fmt.Sprint(p["caption"]), "<pre>df -h &lt;x&gt;</pre>") ||
		!strings.Contains(fmt.Sprint(p["caption"]), "<blockquote expandable>check the disk</blockquote>") || h.topicOf(rmInfraKey("Acme")).AskMedia != "photo" {
		t.Fatalf("photo %v", p)
	}
	button(t, p, "Allow")
	shown = "$ export TOKEN=ghp_abcdefghijklmnopqrstuvwxyz0123456789"
	ask(2)
	if len(f.Calls("sendPhoto")) != 1 || !strings.Contains(posted(f)[len(posted(f))-1], "df -h <x>") {
		t.Fatalf("a masked screen went as a picture: %d", len(f.Calls("sendPhoto")))
	}
}

// TestRemoteInfraRisk: Haiku's verdict on the command is asked at once and
// edited into the approval when it comes; Explain posts Haiku's breakdown
// as a reply to it, its buttons kept.
func TestRemoteInfraRisk(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	infraFake(t)
	replace(t, &infraReview, func(_ context.Context, _, _, _, cmd, why string, _ ...string) (claude.Review, error) {
		return claude.Review{Understood: true, Services: true, Reason: "Restarts nginx on " + strings.TrimPrefix(why, "Server: ")}, nil
	})
	replace(t, &explainCmd, func(_ context.Context, _, _, _, cmd string, _ ...string) (string, error) {
		return "1. `" + cmd + "` restarts it", nil
	})
	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "approval",
		Pending: []infra.Approval{{ID: 3, Host: "web1", Cmd: "systemctl restart nginx", Context: "Server: web1"}}}})
	h.pumpUntil("the verdict", func() bool {
		return strings.Contains(h.topicOf(rmInfraKey("Acme")).AskText, "Haiku\\: changes services\\. Restarts nginx on web1")
	})
	if e := fmt.Sprint(f.Last("editMessageText")); !strings.Contains(e, "changes services") || !strings.Contains(e, "Explain") {
		t.Fatalf("edit %s", e)
	}
	top := h.topicOf(rmInfraKey("Acme"))
	n := len(posted(f))
	h.u.phoneUpdate(groupPress(42, buttonData(t, f, "Explain")))
	h.pumpUntil("explained", func() bool { return len(posted(f)) > n })
	r := f.Last("sendRichMessage")
	if !strings.Contains(posted(f)[n], "restarts it") || js(r["reply_parameters"]) != fmt.Sprintf(`{"allow_sending_without_reply":true,"message_id":%d}`, top.AskMsg) {
		t.Fatalf("explain %v", r)
	}
	if f.Last("editMessageReplyMarkup") != nil {
		t.Fatal("Explain took the buttons off")
	}
}

// TestRemoteInfraEdit: a reply to an approval edits its command, which is
// asked again; the old message says so.
func TestRemoteInfraEdit(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	calls := infraFake(t)
	pane := infra.PaneStatus{Name: "web1", Status: "idle prompt"}
	st := func(cmd string) {
		h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "approval", Panes: []infra.PaneStatus{pane},
			Pending: []infra.Approval{{ID: 4, Host: "web1", Cmd: cmd}}}})
	}
	st("rm -rf /tmp/x")
	top := h.topicOf(rmInfraKey("Acme"))
	m := groupMsg(42, top.Thread, "rm -rf /tmp/x/cache")
	m.Message.Reply = &tgbot.Message{ID: top.AskMsg}
	h.u.phoneUpdate(m)
	if strings.Join(calls.edits, ",") != "4 rm -rf /tmp/x/cache" {
		t.Fatalf("edits %v", calls.edits)
	}
	h.pumpUntil("✍", func() bool {
		return fmt.Sprint(f.Last("setMessageReaction")["reaction"]) == "[map[emoji:✍ type:emoji]]"
	})
	if len(calls.says) != 0 {
		t.Fatal("the edit went to Claude too")
	}
	st("rm -rf /tmp/x/cache")
	top = h.topicOf(rmInfraKey("Acme"))
	if top.AskCmd != "rm -rf /tmp/x/cache" || !strings.Contains(fmt.Sprint(f.Calls("editMessageText")), "asked again below") {
		t.Fatalf("after the edit %+v %v", top, f.Calls("editMessageText"))
	}
}

// TestRemoteInfraResult: an approved command's result answers its
// approval: exit code, time and its last lines, with a reaction.
func TestRemoteInfraResult(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "summary")
	infraFake(t)
	old := infra.Ran{N: 2, Cmd: "uptime", Exit: 0}
	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "approval",
		Panes:   []infra.PaneStatus{{Name: "web1", Status: "idle prompt", Ran: []infra.Ran{old}}},
		Pending: []infra.Approval{{ID: 5, Host: "web1", Cmd: "systemctl  restart nginx"}}}})
	ask := h.topicOf(rmInfraKey("Acme")).AskMsg
	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "working", Answered: map[int]string{5: "approved"},
		Panes: []infra.PaneStatus{{Name: "web1", Status: "running systemctl restart nginx", Ran: []infra.Ran{old}}}}})
	if top := h.topicOf(rmInfraKey("Acme")); len(top.Runs) != 1 || top.Runs[0].After != 2 || !strings.Contains(fmt.Sprint(f.Last("editMessageText")), "→ approved") {
		t.Fatalf("watch %+v", top.Runs)
	}
	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "working",
		Panes: []infra.PaneStatus{{Name: "web1", Status: "idle prompt", Ran: []infra.Ran{old,
			{N: 3, Cmd: "systemctl restart nginx", Exit: 1, Dur: 1500 * time.Millisecond, Tail: "Job failed\npassword=hunter2"}}}}}})
	top := h.topicOf(rmInfraKey("Acme"))
	r := f.Last("sendRichMessage")
	md := posted(f)[len(posted(f))-1]
	if len(top.Runs) != 0 || !strings.Contains(md, "❌ **exit 1** · 1.5s · `web1`") || !strings.Contains(md, "Job failed") || strings.Contains(md, "hunter2") ||
		js(r["reply_parameters"]) != fmt.Sprintf(`{"allow_sending_without_reply":true,"message_id":%d}`, ask) {
		t.Fatalf("result %v", r)
	}
	if re := f.Last("setMessageReaction"); fmt.Sprint(re["message_id"]) != fmt.Sprint(ask) || fmt.Sprint(re["reaction"]) != "[map[emoji:👎 type:emoji]]" {
		t.Fatalf("reaction %v", re)
	}
}

// TestRemoteInfraRunning: an approved command that runs long gets one
// message, a reply moved on as it runs, with Stop; its result replaces it.
func TestRemoteInfraRunning(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	infraFake(t)
	stopped := 0
	h.u.rm.topics[rmInfraKey("Acme")] = &rmTopic{Chat: -100555, Thread: 5, Header: 6, Name: "Infra",
		Runs: []rmWatch{{Pane: "web1", Cmd: "apt upgrade", Ask: 40, Since: time.Now()}}}
	pane := infra.PaneStatus{Name: "web1", Status: "running apt upgrade", Started: time.Now().Add(-2 * time.Minute), Stop: func() { stopped++ }}
	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "working", Panes: []infra.PaneStatus{pane}}})
	top := h.topicOf(rmInfraKey("Acme"))
	r := f.Last("sendRichMessage")
	if len(top.Runs) != 1 || top.Runs[0].Prog == 0 || !strings.Contains(posted(f)[len(posted(f))-1], "⏳ **Running** · 2m0s · `web1`") || fmt.Sprint(r["reply_parameters"]) == "<nil>" {
		t.Fatalf("progress %+v %v", top.Runs, r)
	}
	h.u.phoneUpdate(groupPress(42, buttonData(t, f, "Stop")))
	if stopped != 1 {
		t.Fatal("Stop sent no Ctrl+C")
	}
	n := len(posted(f))
	pane.Status, pane.Started, pane.Ran = "idle prompt", time.Time{}, []infra.Ran{{N: 1, Cmd: "apt upgrade", Exit: 130}}
	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "working", Panes: []infra.PaneStatus{pane}}})
	if top := h.topicOf(rmInfraKey("Acme")); len(top.Runs) != 0 || len(posted(f)) != n || !strings.Contains(fmt.Sprint(f.Last("editMessageText")), "exit 130") {
		t.Fatalf("result not in the progress message: %+v %v", top.Runs, f.Last("editMessageText"))
	}
}

// TestRemoteInfraTurn: the infra Claude's reply at a turn's end comes with
// the commands it ran, the files it changed and the notes it saved, folded.
func TestRemoteInfraTurn(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	infraFake(t)
	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "your turn", Last: "All good.",
		Tools: []string{"read-only · pane 1 · df -h", "pane 1 · looking at the screen", "web1:/etc/hosts", "pane 1 · editing /etc/hosts", "pane 1 · noting: disk at 80%"},
		Panes: []infra.PaneStatus{{Name: "web1", Ran: []infra.Ran{{N: 1, Cmd: "df -h", Exit: 0, Dur: time.Second, ByClaude: true}}}}}})
	h.topicOf(rmInfraKey("Acme"))
	last := posted(f)[len(posted(f))-1]
	for _, want := range []string{"All good.", "<summary>This turn: 1 command · 1 file · 1 note</summary>", "- `df -h` · web1 · ✓ 1s", "- ✏️ editing \\/etc\\/hosts", "- 📝 noting\\: disk at 80\\%"} {
		if !strings.Contains(last, want) {
			t.Fatalf("no %q in %s", want, last)
		}
	}
	if strings.Contains(last, "looking at the screen") {
		t.Fatal("a read in the summary")
	}
}

// TestRemoteInfraServers: /servers lists the organization's servers as
// buttons, a tap opens a terminal there and the buttons stay; /quick sends
// a saved request.
func TestRemoteInfraServers(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	calls := infraFake(t)
	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "idle"}})
	th := h.topicOf(rmInfraKey("Acme")).Thread
	h.u.phoneUpdate(groupMsg(42, th, "/servers"))
	h.pumpUntil("servers", func() bool { return f.Last("sendMessage") != nil })
	h.u.phoneUpdate(groupPress(42, button(t, f.Last("sendMessage"), "db1")))
	if strings.Join(calls.connects, ",") != "Acme/db1" {
		t.Fatalf("connects %v", calls.connects)
	}
	h.pumpUntil("answered", func() bool { return f.Last("answerCallbackQuery") != nil })
	if f.Last("editMessageReplyMarkup") != nil {
		t.Fatal("the servers' buttons went")
	}
	h.u.phoneUpdate(groupMsg(42, th, "/quick"))
	h.pumpUntil("no quick", func() bool { return strings.Contains(said(f), "No quick requests") })
	settingsFile(t, "[telegram]\ntoken = \"T0K\"\nchat_id = 42\n[telegram.orgs.Acme]\nmirror = \"full\"\nchat_id = -100555\nquick = [\"Disk usage on all servers\"]\n")
	h.u.rmConfig()
	h.u.phoneUpdate(groupMsg(42, th, "/quick"))
	h.pumpUntil("quick", func() bool { return said(f) == "Send to the infra Claude:" })
	h.u.phoneUpdate(groupPress(42, button(t, f.Last("sendMessage"), "Disk usage on all servers")))
	if strings.Join(calls.says, ",") != "Acme: Disk usage on all servers" {
		t.Fatalf("says %v", calls.says)
	}
}

// TestRemoteInfraVoice: a voice note in the Infra topic reaches the infra
// Claude as its words.
func TestRemoteInfraVoice(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	calls := infraFake(t)
	settingsFile(t, "[telegram]\ntoken = \"T0K\"\nchat_id = 42\napi_id = 5\n[telegram.api_hash]\ntoken = \"h\"\n[telegram.orgs.Acme]\nmirror = \"full\"\nchat_id = -100555\nchannel = 555\naccess_hash = 5550\n")
	os.MkdirAll(filepath.Dir(orgs.TelegramSession()), 0o700)
	os.WriteFile(orgs.TelegramSession(), nil, 0o600)
	replace(t, &tgTranscribe, func(context.Context, tgsetup.Account, tgsetup.Voice) (string, error) { return "check the disks", nil })
	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "idle"}})
	m := groupMsg(42, h.topicOf(rmInfraKey("Acme")).Thread, "")
	m.Message.Voice = &tgbot.File{ID: "v"}
	h.u.phoneUpdate(m)
	h.pumpUntil("said", func() bool { return len(calls.says) == 1 })
	if calls.says[0] != "Acme: 🎙 check the disks" {
		t.Fatalf("says %v", calls.says)
	}
	h.pumpUntil("seen", func() bool { return f.Last("setMessageReaction") != nil })
}

// TestRemoteInfraLost: a pane whose link dropped is told once, with
// Reconnect.
func TestRemoteInfraLost(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	infraFake(t)
	redials := 0
	lost := []infra.TabStatus{{Org: "Acme", Name: "Acme", State: "idle", Panes: []infra.PaneStatus{{Name: "web1", Lost: true, Redial: func() { redials++ }}}}}
	h.u.infraStatus(lost)
	h.topicOf(rmInfraKey("Acme"))
	n := len(posted(f))
	if !strings.Contains(posted(f)[n-1], "Lost the connection to `web1`") {
		t.Fatalf("posted %q", posted(f))
	}
	h.u.phoneUpdate(groupPress(42, buttonData(t, f, "Reconnect")))
	if redials != 1 {
		t.Fatal("no redial")
	}
	lost[0].State = "your turn"
	h.u.infraStatus(lost)
	if h.topicOf(rmInfraKey("Acme")); len(posted(f)) != n {
		t.Fatal("told twice")
	}
}

// TestRemoteInfraAlerts: with alerts on, a Nagios alert that comes after
// the first look posts in the Infra topic with Investigate; acknowledged
// ones and ones already up don't.
func TestRemoteInfraAlerts(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	infraFake(t)
	settingsFile(t, "[telegram]\ntoken = \"T0K\"\nchat_id = 42\n[telegram.orgs.Acme]\nmirror = \"full\"\nchat_id = -100555\nalerts = true\n")
	h.u.rmConfig()
	h.u.alerts["Acme"] = []links.Alert{{Host: "db1", State: "warning", Output: "load 5"}}
	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "idle"}})
	top := h.topicOf(rmInfraKey("Acme"))
	n := len(posted(f))
	if len(top.Alerts) != 1 || strings.Contains(strings.Join(posted(f), ""), "load 5") {
		t.Fatalf("first look %+v", top.Alerts)
	}
	h.u.alerts["Acme"] = append(h.u.alerts["Acme"], links.Alert{Host: "web1", Service: "HTTP", State: "critical", Output: "timeout"},
		links.Alert{Host: "web2", State: "down", Acked: true})
	h.u.remoteKick()
	h.topicOf(rmInfraKey("Acme"))
	if p := posted(f); len(p) != n+1 || !strings.Contains(p[n], "🚨 **CRITICAL** · `web1 / HTTP`") || !strings.Contains(p[n], "timeout") {
		t.Fatalf("posted %q", p[n:])
	}
	h.u.phoneUpdate(groupPress(42, buttonData(t, f, "Investigate")))
	found := false
	for _, col := range h.u.b.Columns {
		for _, c := range col.Cards {
			found = found || c.Title == "Investigate CRITICAL web1 / HTTP"
		}
	}
	if !found {
		t.Fatal("no card investigates it")
	}
}
