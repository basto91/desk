package ui

import (
	"context"
	"encoding/json"
	"errors"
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
)

// TestPhoneInOrder: messages to a chat arrive in the order desk wrote them.
func TestPhoneInOrder(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "")
	const n = 40
	for i := range n {
		h.u.gnPost(fmt.Sprint("m", i), nil, "")
	}
	h.pumpUntil("all posted", func() bool { return len(posted(f)) == n })
	for i, p := range posted(f) {
		if p != fmt.Sprint("m", i) {
			t.Fatalf("message %d is %q", i, p)
		}
	}
}

// TestRemoteInfraNone: /servers and /quick without an infra workspace say
// so, and a long list of servers is cut.
func TestRemoteInfraNone(t *testing.T) {
	h := newHarness(t)
	hosts := infraHosts
	if got := hosts(nil, "Acme"); got != nil {
		t.Fatalf("hosts %v", got)
	}
	os.MkdirAll(filepath.Join(h.u.root, "Acme", ".desk"), 0o755)
	os.WriteFile(filepath.Join(h.u.root, "Acme", ".desk", "ssh_config"), []byte("Host web1\n  HostName 192.0.2.1\n"), 0o600)
	w := infra.New(h.u.root, func() {})
	defer w.Close()
	if got := hosts(w, "Acme"); !strings.Contains(strings.Join(got, ","), "web1") {
		t.Fatalf("hosts %v", got)
	}

	f := remoteOn(t, h, "full")
	infraFake(t)
	replace(t, &infraConnect, func(*infra.Workspace, string, string) bool { return false })
	replace(t, &infraSay, func(*infra.Workspace, string, string) bool { return false })
	settingsFile(t, "[telegram]\ntoken = \"T0K\"\nchat_id = 42\n[telegram.orgs.Acme]\nmirror = \"full\"\nchat_id = -100555\nquick = [\"Disk usage\"]\n")
	h.u.rmConfig()
	press := func(data string) string {
		n := len(f.Calls("answerCallbackQuery"))
		h.u.phoneUpdate(groupPress(42, data))
		h.pumpUntil("answered", func() bool { return len(f.Calls("answerCallbackQuery")) > n })
		return fmt.Sprint(f.Last("answerCallbackQuery")["text"])
	}
	if got := press(h.u.rmServers("Acme").Rows[0][0].Data); !strings.Contains(got, "no infra for Acme") {
		t.Fatalf("connect: %s", got)
	}
	if got := press(h.u.rmQuick("Acme").Rows[0][0].Data); !strings.Contains(got, "no infra for Acme") {
		t.Fatalf("quick: %s", got)
	}
	replace(t, &infraHosts, func(*infra.Workspace, string) []string { return nil })
	if got := h.u.rmServers("Acme").Text; got != "desk has no servers for Acme." {
		t.Fatal(got)
	}
	replace(t, &infraHosts, func(*infra.Workspace, string) []string { return make([]string, rmServersMax+1) })
	if got := h.u.rmServers("Acme").Text; !strings.Contains(got, fmt.Sprintf("the first %d of %d", rmServersMax, rmServersMax+1)) {
		t.Fatal(got)
	}
}

// TestRemoteWords: Haiku's verdict line, inline code and a turn's summary.
func TestRemoteWords(t *testing.T) {
	for want, r := range map[string]claude.Review{
		"not sure what it does, changes files, changes services": {Files: true, Services: true},
		"harmless": {Understood: true},
	} {
		if got := rmRiskLine(r, nil); !strings.HasPrefix(got, "🛡 Haiku: "+want+".") {
			t.Errorf("%q, want %q", got, want)
		}
	}
	if got := rmRiskLine(claude.Review{}, errors.New("no login\nmore")); got != "🛡 Haiku couldn't read it: no login" {
		t.Errorf("error: %q", got)
	}
	if got := rmCode("a`b"); got != "`` a`b ``" {
		t.Errorf("code %q", got)
	}
	got := rmTurn(infra.TabStatus{Tools: []string{"pane 1 · false", "pane 1 · true"},
		Panes: []infra.PaneStatus{{Name: "web1", Ran: []infra.Ran{{Cmd: "false", Exit: 1, ByClaude: true}, {Cmd: "true", ByClaude: true}}}}})
	if !strings.Contains(got, "This turn: 2 commands") || !strings.Contains(got, "✗ exit 1") {
		t.Errorf("turn %q", got)
	}
}

// TestRemoteInfraLongAsk: a long diff with a secret goes as a masked
// document, and a command too long for a picture's caption as text.
func TestRemoteInfraLongAsk(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	infraFake(t)
	settingsFile(t, "[telegram]\ntoken = \"T0K\"\nchat_id = 42\nscreen = true\n[telegram.orgs.Acme]\nmirror = \"full\"\nchat_id = -100555\n")
	h.u.rmConfig()
	pane := infra.PaneStatus{Name: "web1", Status: "idle prompt", Screen: func() string { return "$ " }, Picture: func() []byte { return []byte("\x89PNG") }}
	ask := func(a infra.Approval) *rmTopic {
		h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "approval", Panes: []infra.PaneStatus{pane}, Pending: []infra.Approval{a}}})
		return h.topicOf(rmInfraKey("Acme"))
	}
	top := ask(infra.Approval{ID: 1, Title: "Edit .env", Cmd: "+TOKEN=ghp_abcdefghijklmnopqrstuvwxyz0123456789\n" + strings.Repeat("+x\n", 1500)})
	d := f.Last("sendDocument")
	if top.AskMedia != "document" || strings.Contains(fmt.Sprint(d["file"]), "ghp_abc") || !strings.Contains(fmt.Sprint(d["caption"]), "lines, is the file above") {
		t.Fatalf("%q, caption %v", top.AskMedia, d["caption"])
	}
	if top = ask(infra.Approval{ID: 2, Host: "web1", Cmd: "echo " + strings.Repeat("<", 800)}); top.AskMedia != "" || top.Ask != "infra:2" || f.Last("sendPhoto") != nil {
		t.Fatalf("a long command: %+v", top)
	}
}

// TestRemoteInfraRefused: a message Telegram refuses, new or changed,
// stops the plan there and says why.
func TestRemoteInfraRefused(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	for method, op := range map[string]rmOp{
		"editMessageText": {out: tgbot.Out{Markdown: "x"}, edit: 41},
		"sendRichMessage": {out: tgbot.Out{Markdown: "x"}},
	} {
		f.Fail(method, "Bad Request: no")
		var why []string
		ok := rmDo(context.Background(), h.u.phone.bot, &rmTopic{Chat: -100555, Thread: 5}, op, func(what string, err error) bool {
			if err != nil {
				why = append(why, what+": "+err.Error())
			}
			return err != nil
		})
		if ok || len(why) != 1 || !strings.Contains(why[0], "Bad Request: no") {
			t.Errorf("%s: %t %q", method, ok, why)
		}
	}
}

// TestRemoteInfraTick: while an approved command runs, the topics are
// planned again every rmTickEvery.
func TestRemoteInfraTick(t *testing.T) {
	h := newHarness(t)
	remoteOn(t, h, "full")
	replace(t, &rmTickEvery, time.Millisecond)
	h.u.rmTick()
	h.u.rmTick() // one at a time
	if !h.u.rm.ticking {
		t.Fatal("not ticking")
	}
	h.pumpUntil("the tick", func() bool { return !h.u.rm.ticking })
}

// TestRemoteInfraExplainFails: an explanation that fails says why.
func TestRemoteInfraExplainFails(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	infraFake(t)
	replace(t, &explainCmd, func(context.Context, string, string, string, string, ...string) (string, error) {
		return "", errors.New("not logged in")
	})
	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "approval", Pending: []infra.Approval{{ID: 3, Host: "web1", Cmd: "ls"}}}})
	h.topicOf(rmInfraKey("Acme"))
	n := len(posted(f))
	h.u.phoneUpdate(groupPress(42, buttonData(t, f, "Explain")))
	h.pumpUntil("told", func() bool { return len(posted(f)) > n })
	if got := posted(f)[n]; !strings.Contains(got, "Couldn't explain it: not logged in") {
		t.Fatal(got)
	}
}

// TestRemoteInfraEditNot: only a reply to a command's approval edits it.
func TestRemoteInfraEditNot(t *testing.T) {
	h := newHarness(t)
	remoteOn(t, h, "full")
	calls := infraFake(t)
	h.u.rm.topics["k"] = &rmTopic{Ask: "r1", AskMsg: 9, AskPane: "web1"}
	if h.u.rmEditAsk("k", 9, "ls") || h.u.rmEditAsk("k", 8, "ls") || len(calls.edits) != 0 {
		t.Fatalf("edited %v", calls.edits)
	}
}

// TestRemoteInfraAlertsQuiet: a snoozed alert isn't posted, and turning
// the alerts off forgets the ones noted.
func TestRemoteInfraAlertsQuiet(t *testing.T) {
	h := newHarness(t)
	remoteOn(t, h, "full")
	a := links.Alert{Host: "db1", State: "down", Acked: true}
	h.u.alerts["Acme"] = []links.Alert{a}
	j := &rmJob{t: rmTopic{Alerts: []string{"old"}}}
	h.u.rmAlerts(j, "Acme", orgs.TelegramOrg{Alerts: true})
	if len(j.ops) != 0 || len(j.t.Alerts) != 0 {
		t.Fatalf("ops %v, alerts %v", j.ops, j.t.Alerts)
	}
	j = &rmJob{t: rmTopic{Alerts: []string{"old"}}}
	if h.u.rmAlerts(j, "Acme", orgs.TelegramOrg{}); j.t.Alerts != nil || !j.dirty {
		t.Fatalf("still noted: %+v", j.t)
	}
}

// TestRemoteCardAsks: a card's request replaced by another closes the
// first; without a mirror none goes; one edit in many that the file
// doesn't hold, or every match of one, still reads as a diff.
func TestRemoteCardAsks(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	infraFake(t)
	c := h.u.b.Add(h.u.b.Column("In progress"), kanban.Card{Title: "Fix login", Org: "Acme", Status: kanban.StatusWaiting})
	h.u.say(c.ID, "you", "fix it")
	ask := func(id string) {
		h.u.asks[c.ID] = &askState{r: &claude.Request{ID: id, Tool: "Bash", Input: json.RawMessage(`{"command":"ls"}`)}}
		h.u.save()
		h.topicOf(c.ID)
	}
	ask("r1")
	ask("r2")
	if top := h.topicOf(c.ID); top.Ask != "r2" || len(f.Calls("editMessageText")) == 0 {
		t.Fatalf("ask %q", top.Ask)
	}

	file := filepath.Join(t.TempDir(), "a.txt")
	os.WriteFile(file, []byte("x\nx\n"), 0o600)
	d := func(edits string) string {
		_, _, d := editDiff(&askState{r: &claude.Request{Tool: "MultiEdit", Input: json.RawMessage(fmt.Sprintf(`{"file_path":%q,"edits":%s}`, file, edits))}})
		return d
	}
	if got := d(`[{"old_string":"x","new_string":"y","replace_all":true}]`); strings.Count(got, "+y") != 2 {
		t.Errorf("all: %q", got)
	}
	if got := d(`[{"old_string":"nope","new_string":"y"},{"old_string":"x","new_string":"z"}]`); !strings.Contains(got, "-nope") || !strings.Contains(got, "+z") {
		t.Errorf("own text: %q", got)
	}
}
