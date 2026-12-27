package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/diff"
	"github.com/lfdominguez/desk/internal/infra"
	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/tgbot"
)

// TestRemoteDiffPhoto: an infra file approval goes as its diff's picture,
// the diff folded in the caption, with Allow and Deny; no document.
func TestRemoteDiffPhoto(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	infraFake(t)
	d, _, _ := diff.Unified("a\nb\n", "a\nc\n", 3)
	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "approval",
		Pending: []infra.Approval{{ID: 3, Cmd: d, Title: "Claude wants to edit a file", File: "web1:/etc/hosts", Fixed: true}}}})
	if top := h.topicOf(rmInfraKey("Acme")); top.Ask != "infra:3" || top.AskMedia != "photo" {
		t.Fatalf("ask %+v", top)
	}
	p := f.Last("sendPhoto")
	if c := fmt.Sprint(p["caption"]); !strings.HasPrefix(fmt.Sprint(p["file"]), "\x89PNG") || !strings.Contains(c, "<pre>") || !strings.Contains(c, "+c") {
		t.Fatalf("photo %v", p)
	}
	button(t, p, "Allow")
	button(t, p, "Deny")
	if f.Last("sendDocument") != nil {
		t.Fatal("a document for a diff the caption holds")
	}
}

// TestRemoteDiffMasked: a diff Redact would mask goes as text, masked, not
// as a picture.
func TestRemoteDiffMasked(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	infraFake(t)
	d, _, _ := diff.Unified("a\n", "TOKEN=ghp_abcdefghijklmnopqrstuvwxyz0123456789\n", 3)
	h.u.infraStatus([]infra.TabStatus{{Org: "Acme", Name: "Acme", State: "approval",
		Pending: []infra.Approval{{ID: 4, Cmd: d, Title: "Claude wants to edit a file", Fixed: true}}}})
	if top := h.topicOf(rmInfraKey("Acme")); top.Ask != "infra:4" || top.AskMedia != "" {
		t.Fatalf("ask %+v", top)
	}
	if f.Last("sendPhoto") != nil || strings.Contains(strings.Join(posted(f), "\n"), "ghp_abc") {
		t.Fatal("a secret's diff as a picture, or unmasked")
	}
}

// TestRemoteEditPhoto: a card's Edit request goes to its topic as the
// picture of its diff against the file, with Allow once.
func TestRemoteEditPhoto(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	file := filepath.Join(t.TempDir(), "main.go")
	os.WriteFile(file, []byte("package main\n\nfunc main() {}\n"), 0o600)
	c := h.u.b.Add(h.u.b.Column("In progress"), kanban.Card{Title: "Fix main", Org: "Acme", Status: kanban.StatusWaiting})
	h.u.say(c.ID, "you", "fix main")
	in, _ := json.Marshal(map[string]any{"file_path": file, "old_string": "func main() {}", "new_string": "func main() { run() }"})
	h.u.asks[c.ID] = &askState{r: &claude.Request{ID: "r1", Tool: "Edit", Input: in, Line: "Edit " + file}}
	h.u.save()
	if top := h.topicOf(c.ID); top.Ask != "r1" || top.AskMedia != "photo" {
		t.Fatalf("ask %+v", top)
	}
	p := f.Last("sendPhoto")
	if c := fmt.Sprint(p["caption"]); !strings.Contains(c, "Wants to edit") || !strings.Contains(c, "+func main() { run() }") {
		t.Fatalf("photo %v", p)
	}
	button(t, p, "Allow once")
}

// TestRemoteEditLong: a Write too long for the caption sends its diff as
// a .diff document after the picture.
func TestRemoteEditLong(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	file := filepath.Join(t.TempDir(), "notes.txt")
	c := h.u.b.Add(h.u.b.Column("In progress"), kanban.Card{Title: "Notes", Org: "Acme", Status: kanban.StatusWaiting})
	h.u.say(c.ID, "you", "write notes")
	in, _ := json.Marshal(map[string]any{"file_path": file, "content": strings.Repeat("a line of notes\n", 200)})
	h.u.asks[c.ID] = &askState{r: &claude.Request{ID: "r2", Tool: "Write", Input: in, Line: "Write " + file}}
	h.u.save()
	h.topicOf(c.ID)
	h.pumpUntil("the document", func() bool { return f.Last("sendDocument") != nil })
	if d := f.Last("sendDocument"); d["file_name"] != "notes.txt.diff" || !strings.Contains(fmt.Sprint(f.Last("sendPhoto")["caption"]), "follows as a file") {
		t.Fatalf("document %v", d)
	}
}

// phoneEdit asks the phone (card c not mirrored: Globex) for tool's edit
// with input in.
func phoneEdit(h *harness, tool string, in map[string]any) (*kanban.Card, *fakeClaude) {
	c := h.u.b.Add(h.u.b.Column("In progress"), kanban.Card{Title: "Fix main", Org: "Globex", Status: kanban.StatusWorking})
	fk := &fakeClaude{}
	h.u.procs[c.ID] = fk
	b, _ := json.Marshal(in)
	h.u.onEvent(c.ID, 0, claude.Event{Kind: claude.KindAsk, Ask: &claude.Request{ID: "r1", Tool: tool, Input: b, Line: tool + " " + fmt.Sprint(in["file_path"])}})
	return &c, fk
}

// TestPhoneEditPhoto: a card that isn't mirrored sends its Edit to the
// private chat as its diff's picture, with Allow once, Deny and Allow
// every; a press answers it and its caption says so.
func TestPhoneEditPhoto(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	file := filepath.Join(t.TempDir(), "main.go")
	os.WriteFile(file, []byte("package main\n\nfunc main() {}\n"), 0o600)
	c, fk := phoneEdit(h, "Edit", map[string]any{"file_path": file, "old_string": "func main() {}", "new_string": "func main() { run() }"})
	h.pumpUntil("the picture", func() bool { return f.Last("sendPhoto") != nil })
	p := f.Last("sendPhoto")
	if cp := fmt.Sprint(p["caption"]); fmt.Sprint(p["chat_id"]) != "42" || !strings.Contains(cp, h.u.b.Card(c.ID).Key()) || !strings.Contains(cp, "Wants to edit") || !strings.Contains(cp, "+func main() { run() }") {
		t.Fatalf("photo %v", p)
	}
	button(t, p, "Deny")
	button(t, p, "Allow every Edit")
	h.u.phoneUpdate(tgbot.Update{Callback: &tgbot.Callback{ID: "cb", Data: button(t, p, "Allow once"), From: tgbot.User{ID: 42},
		Message: &tgbot.Message{ID: 7, Chat: tgbot.Chat{ID: 42, Type: "private"}, Caption: "Wants to edit", Photo: []tgbot.File{{ID: "x"}}}}})
	h.pumpUntil("the caption", func() bool { return f.Last("editMessageCaption") != nil })
	if len(fk.replies) != 1 || !strings.HasPrefix(fk.replies[0], "r1 allow") || !strings.Contains(fmt.Sprint(f.Last("editMessageCaption")["caption"]), "→ Allowed") {
		t.Fatalf("replies %v, caption %v", fk.replies, f.Last("editMessageCaption"))
	}
	f.Fail("sendPhoto", "Bad Request: no")
	phoneEdit(h, "Edit", map[string]any{"file_path": file, "old_string": "package main", "new_string": "package app"})
	h.pumpUntil("toast", func() bool { return strings.Contains(h.u.toast, "Phone: ") })
}

// TestPhoneEditMasked: an edit with something to mask goes as text.
func TestPhoneEditMasked(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	phoneEdit(h, "Write", map[string]any{"file_path": filepath.Join(t.TempDir(), ".env"), "content": "TOKEN=ghp_abcdefghijklmnopqrstuvwxyz0123456789\n"})
	h.pumpUntil("the text", func() bool { return f.Last("sendRichMessage") != nil })
	if p := lastPosted(f); !strings.Contains(p, "Permission needed") || strings.Contains(p, "ghp_abc") || f.Last("sendPhoto") != nil {
		t.Fatalf("a secret on the phone: %q", p)
	}
}

// TestPhoneEditLong: a diff the caption can't hold follows the picture as
// a .diff document.
func TestPhoneEditLong(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	phoneEdit(h, "Write", map[string]any{"file_path": filepath.Join(t.TempDir(), "notes.txt"), "content": strings.Repeat("a line of notes\n", 200)})
	h.pumpUntil("the document", func() bool { return f.Last("sendDocument") != nil })
	if f.Last("sendDocument")["file_name"] != "notes.txt.diff" || f.Last("sendPhoto") == nil {
		t.Fatalf("document %v", f.Last("sendDocument"))
	}
}

// TestEditDiff: an Edit is diffed against the file (its lines numbered as
// there), else as its own text; a Write against what's there; other tools
// not at all.
func TestEditDiff(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a.txt")
	os.WriteFile(file, []byte("1\n2\n3\n4\n5\n6\n7\n8\n"), 0o600)
	ask := func(tool string, in map[string]any) *askState {
		b, _ := json.Marshal(in)
		return &askState{r: &claude.Request{Tool: tool, Input: b}}
	}
	if _, verb, d := editDiff(ask("Edit", map[string]any{"file_path": file, "old_string": "7", "new_string": "seven"})); verb != "edit" || !strings.HasPrefix(d, "@@ -4 +4 @@") {
		t.Fatalf("%s %q", verb, d)
	}
	if _, _, d := editDiff(ask("Edit", map[string]any{"file_path": file, "old_string": "nine", "new_string": "9"})); d != "@@ -1 +1 @@\n-nine\n+9\n" {
		t.Fatalf("not in the file: %q", d)
	}
	if _, verb, d := editDiff(ask("Write", map[string]any{"file_path": file, "content": "1\n"})); verb != "write" || !strings.Contains(d, "-8") {
		t.Fatalf("write: %s %q", verb, d)
	}
	if _, _, d := editDiff(ask("Bash", map[string]any{"command": "ls"})); d != "" {
		t.Fatal(d)
	}
}

// TestGeneralPictures: /board and /digest answer with a picture, then
// their text; /time with its range's picture, the others as buttons that
// send theirs.
func TestGeneralPictures(t *testing.T) {
	h := newHarness(t)
	f := remoteOn(t, h, "full")
	h.u.b.Add(h.u.b.Column("In progress"), kanban.Card{Title: "Fix login", Org: "Acme", Status: kanban.StatusWorking, Labels: []string{"auth"}})
	h.u.b.Add(h.u.b.Column("Review"), kanban.Card{Title: "Pick a color", Org: "Acme", Status: kanban.StatusWaiting})
	h.u.b.Add(h.u.b.Column("Done"), kanban.Card{Title: "Ship it", Org: "Acme", Status: kanban.StatusDone})
	h.u.save()
	photo := func(text string) map[string]any {
		t.Helper()
		n := len(f.Calls("sendPhoto"))
		h.ask(f, text) // the text comes after the picture
		if len(f.Calls("sendPhoto")) != n+1 {
			t.Fatalf("%s: no picture", text)
		}
		return f.Last("sendPhoto")
	}
	if p := photo("/board"); p["caption"] != "The board" || !strings.HasPrefix(fmt.Sprint(p["file"]), "\x89PNG") {
		t.Fatalf("board %v", p)
	}
	if p := photo("/digest week"); p["caption"] != "Digest · Last 7 days" {
		t.Fatalf("digest %v", p)
	}
	p := photo("/time")
	if p["caption"] != "Time · Today" {
		t.Fatalf("time %v", p)
	}
	n, k := len(f.Calls("sendPhoto")), len(posted(f))
	h.u.phoneUpdate(dmPress(button(t, p, "This week")))
	h.pumpUntil("this week", func() bool { return len(posted(f)) > k }) // its text, after its picture
	if len(f.Calls("sendPhoto")) != n+1 {
		t.Fatal("no picture for the range pressed")
	}
	if c := f.Last("sendPhoto")["caption"]; c != "Time · This week" {
		t.Fatalf("pressed: %v", c)
	}
	if got := h.ask(f, "/time someday"); !strings.Contains(got, "Say which") {
		t.Fatalf("bad range: %s", got)
	}
	f.Fail("sendPhoto", "Bad Request: no")
	h.u.phoneUpdate(dm("/board"))
	h.pumpUntil("toast", func() bool { return strings.Contains(h.u.toast, "Telegram: ") })
}
