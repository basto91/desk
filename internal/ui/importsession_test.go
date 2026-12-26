package ui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/orgs"

	"gioui.org/io/key"
)

// transcript writes Claude Code's transcript of session sid, run in dir,
// under the harness's home: a prompt, a reply with a tool use, its name.
func (h *harness) transcript(sid, dir string, at time.Time) {
	h.t.Helper()
	writeTranscript(h.t, h.u.home, sid, dir, "Login bug "+sid, "Fix the login bug", at)
}

// writeTranscript writes a transcript as Claude Code keeps it under home:
// prompt, a reply with a tool use, Claude Code's name for it, made at at.
func writeTranscript(t *testing.T, home, sid, dir, title, prompt string, at time.Time) {
	t.Helper()
	folder := filepath.Join(home, ".claude", "projects", strings.NewReplacer("/", "-", `\`, "-", ":", "-").Replace(dir))
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	q := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	lines := []string{
		`{"type":"user","cwd":` + q(dir) + `,"entrypoint":"cli","timestamp":"2026-01-02T10:00:00Z","message":{"role":"user","content":` + q(prompt) + `}}`,
		`{"type":"assistant","cwd":` + q(dir) + `,"timestamp":"2026-01-02T10:00:05Z","message":{"role":"assistant","content":[{"type":"text","text":"Found it."},{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"go test ./...","description":"Run the tests"}}]}}`,
		`{"type":"ai-title","aiTitle":` + q(title) + `}`,
	}
	p := filepath.Join(folder, sid+".jsonl")
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(p, at, at)
}

// importing opens Import from the palette's action and waits until the
// sessions are read.
func (h *harness) importing() {
	h.t.Helper()
	h.send(ctrlK)
	h.u.pal.q.SetText("import claude code")
	h.frame()
	h.send(press(key.NameReturn, 0))
	if h.u.pal == nil || !h.u.pal.importing {
		h.t.Fatal("Import Claude Code session didn't open its palette")
	}
	h.pumpUntil("the sessions read", func() bool { return h.u.pal.read })
}

// TestImportSession: a session run in an organization's folder is listed,
// newest first; picking it makes a card In progress in that folder with
// its conversation, opened, and the next message resumes that session.
func TestImportSession(t *testing.T) {
	h := newHarness(t)
	h.u.home = t.TempDir()
	api := orgs.Dir(h.u.root, "Acme", "api")
	now := time.Now()
	h.transcript("s-old", orgs.Dir(h.u.root, "Globex", ""), now.Add(-time.Hour))
	h.transcript("s-new", api, now)
	h.transcript("s-gone", filepath.Join(h.u.root, "Acme", "removed"), now) // its folder is gone: can't resume
	h.transcript("s-out", t.TempDir(), now)                                 // no organization holds it
	h.importing()
	if o := h.palOrder(); strings.Join(o, " ") != "import:s-new import:s-old" {
		t.Fatalf("lists %v", o)
	}
	h.palGo("login", "import:s-new")
	h.pumpUntil("the card", func() bool { return h.cards() == 1 })
	c := h.only()
	if c.Org != "Acme" || c.Dir != "api" || c.Session.ID != "s-new" || c.Session.Turns != 1 || c.Title != "Login bug s-new" || c.Worktree != "" {
		t.Fatalf("card %+v", c)
	}
	if col, _ := h.u.b.Find(c.ID); h.u.b.Columns[col].Title != "In progress" || h.u.view != "sess:"+c.ID {
		t.Fatalf("column %q, view %q", h.u.b.Columns[col].Title, h.u.view)
	}
	chat := kanban.LoadChat(h.u.chatFile(c.ID))
	if len(chat) != 3 || chat[0].Who != "you" || chat[1].Text != "Found it." || chat[2].Cmd != "go test ./..." || c.Last != "go test ./..." && c.Last != chat[2].Text {
		t.Fatalf("chat %+v", chat)
	}
	h.u.send(c.ID, "go on")
	h.pumpUntil("its Claude", func() bool { return len(h.claudes) > 0 })
	if o := h.claudes[0].opts; o.Resume != "s-new" || o.Dir != api {
		t.Fatalf("started %+v", o)
	}
	h.importing() // a session a card has isn't offered again
	if o := h.palOrder(); strings.Join(o, " ") != "import:s-old" {
		t.Fatalf("lists %v", o)
	}
}

// TestImportForeignWorktree: a session run in a worktree another program
// keeps outside the organizations goes to the organization of its
// repository, running in that worktree with its branch, which archiving
// never removes.
func TestImportForeignWorktree(t *testing.T) {
	h := newHarness(t)
	h.u.home = t.TempDir()
	repo, _ := gitRepo(t, h, "Acme")
	wt := filepath.Join(t.TempDir(), "elsewhere", "fix-login")
	git(t, repo, "worktree", "add", "-q", "-b", "fix-login", wt)
	h.transcript("s-wt", wt, time.Now())
	h.importing()
	h.palGo("", "import:s-wt") // the list as read, nothing typed
	h.pumpUntil("the card", func() bool { return h.cards() == 1 })
	c := h.only()
	if c.Org != "Acme" || c.Dir != "" || c.Worktree != wt || !c.KeepTree || c.Branch != "fix-login" || c.Base != "main" || !h.hasButton("pnReview") {
		t.Fatalf("card %+v, review shown %v", c, h.hasButton("pnReview"))
	}
	h.u.dropWorktree(*c)
	if _, err := os.Stat(wt); err != nil {
		t.Fatal("removed another program's worktree")
	}
}

// TestImportAgain: picking a session a card took meanwhile opens that
// card; a transcript that can't be read says so and makes none.
func TestImportAgain(t *testing.T) {
	h := newHarness(t)
	c := h.u.b.Add(0, kanban.Card{Title: "x", Org: "Acme", Session: kanban.Session{ID: "s1"}})
	h.u.importSession(imported{Transcript: claude.Transcript{ID: "s1"}})
	if h.u.view != "sess:"+c.ID {
		t.Fatalf("view %q", h.u.view)
	}
	h.u.view = ""
	tmp := filepath.Join(t.TempDir(), "chat.tmp")
	os.WriteFile(tmp, nil, 0o600)
	h.u.importDone(imported{Transcript: claude.Transcript{ID: "s1"}}, importRead{chat: tmp})
	if _, err := os.Stat(tmp); h.u.view != "sess:"+c.ID || h.cards() != 1 || err == nil {
		t.Fatalf("view %q, %d cards, its chat left: %v", h.u.view, h.cards(), err == nil)
	}
	h.u.importDone(imported{Transcript: claude.Transcript{ID: "s2"}}, importRead{err: errors.New("gone\nmore")})
	if h.cards() != 1 || !h.u.toastBad || h.u.toast != "Not imported: gone" {
		t.Fatalf("%d cards, toast %q", h.cards(), h.u.toast)
	}
	h.u.importDone(imported{Transcript: claude.Transcript{ID: "s4"}}, importRead{chatErr: errors.New("disk full")})
	if h.cards() != 2 || !h.u.toastBad || h.u.toast != "Chat not saved: disk full" { // the card all the same
		t.Fatalf("%d cards, toast %q", h.cards(), h.u.toast)
	}
	h.u.importDone(imported{Transcript: claude.Transcript{ID: "s5"}}, importRead{chat: filepath.Join(t.TempDir(), "never-written")})
	if h.cards() != 3 || !h.u.toastBad || !strings.HasPrefix(h.u.toast, "Chat not saved") {
		t.Fatalf("%d cards, toast %q", h.cards(), h.u.toast)
	}
	h.u.importSession(imported{Transcript: claude.Transcript{ID: "s3", Title: "t", Path: filepath.Join(t.TempDir(), "missing.jsonl")}})
	h.pumpUntil("its refusal", func() bool { return strings.HasPrefix(h.u.toast, "Not imported") && h.u.toast != "Not imported: gone" })
	if h.cards() != 3 {
		t.Fatal("made a card of a missing transcript")
	}
}

// TestImportArchived: a session an archived card has isn't offered, and
// picking it opens that card rather than making a second one.
func TestImportArchived(t *testing.T) {
	h := newHarness(t)
	h.u.home = t.TempDir()
	h.transcript("s-done", orgs.Dir(h.u.root, "Acme", "api"), time.Now())
	c := h.u.b.Add(0, kanban.Card{Title: "x", Org: "Acme", Session: kanban.Session{ID: "s-done"}})
	h.u.b.ArchiveCard(c.ID)
	h.importing()
	if o := h.palOrder(); len(o) != 0 {
		t.Fatalf("lists %v", o)
	}
	h.u.importSession(imported{Transcript: claude.Transcript{ID: "s-done"}})
	if h.u.view != "sess:"+c.ID || h.cards() != 0 {
		t.Fatalf("view %q, %d cards", h.u.view, h.cards())
	}
}

// TestImportDetached: a foreign worktree on no branch (detached HEAD) is
// imported, but has no Review to ship from.
func TestImportDetached(t *testing.T) {
	h := newHarness(t)
	h.u.home = t.TempDir()
	repo, _ := gitRepo(t, h, "Acme")
	wt := filepath.Join(t.TempDir(), "detached")
	git(t, repo, "worktree", "add", "-q", "--detach", wt)
	h.transcript("s-det", wt, time.Now())
	h.importing()
	h.palGo("login", "import:s-det")
	h.pumpUntil("the card", func() bool { return h.cards() == 1 })
	c := h.only()
	if c.Worktree != wt || c.Branch != "" || h.hasButton("pnReview") {
		t.Fatalf("card %+v, review shown %v", c, h.hasButton("pnReview"))
	}
	var said string
	h.u.rvAct(c.ID, "push", func(s string) { said = s })
	if !strings.HasPrefix(said, "Not now") {
		t.Fatalf("push said %q", said)
	}
}

// TestOrgHolding: the innermost organization holding a folder, and the
// folder inside it; a folder that isn't there is taken as written.
func TestOrgHolding(t *testing.T) {
	if p := filepath.FromSlash("/no/such/./dir"); realDir(p) != filepath.Clean(p) {
		t.Errorf("realDir(%s) = %s", p, realDir(p))
	}
	homes := []orgHome{{"Acme", filepath.FromSlash("/w/acme")}, {"Inner", filepath.FromSlash("/w/acme/inner")}}
	for dir, want := range map[string]string{
		"/w/acme":           "Acme:",
		"/w/acme/api/v2":    "Acme:api/v2",
		"/w/acme/inner/x":   "Inner:x",
		"/w/acmeish":        "",
		"/w":                "",
		"/elsewhere/acme/x": "",
	} {
		org, sub, ok := orgHolding(homes, filepath.FromSlash(dir))
		got := ""
		if ok {
			got = org + ":" + sub
		}
		if got != want {
			t.Errorf("orgHolding(%s) = %q, want %q", dir, got, want)
		}
	}
}
