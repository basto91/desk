package ui

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/gitw"
	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/orgs"
	"github.com/lfdominguez/desk/internal/tgfmt"
	"github.com/lfdominguez/desk/internal/ui/kit"
)

// Import Claude Code session: a session started outside desk (a terminal,
// an IDE, another app) made a card, so it goes on here. Claude Code keeps
// it as a transcript (claude.Transcripts) that `--resume` finds only from
// the folder it ran in, so the card runs there: inside an organization, or
// a worktree another program keeps elsewhere of a repository one holds
// (Card.Worktree, KeepTree: desk never removes it).

// imported is a session the palette offers, and where its card goes.
type imported struct {
	claude.Transcript
	org, dir string // the organization and the folder in it ("" its own)
	tree     string // the session's folder when no organization holds it
}

// orgHome is an organization's folder, symlinks resolved as the folder a
// session ran in is.
type orgHome struct{ org, dir string }

// realDir is p with its symlinks resolved, else p.
func realDir(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// orgHolding is the organization whose folder holds dir (the innermost
// of nested ones) and dir's path inside it, "" the folder itself; as
// acpOrg, over folders resolved.
func orgHolding(homes []orgHome, dir string) (org, sub string, ok bool) {
	best := ""
	for _, h := range homes {
		if within(dir, h.dir) && len(h.dir) > len(best) {
			best, org = h.dir, h.org
		}
	}
	if best == "" {
		return "", "", false
	}
	rel, _ := filepath.Rel(best, dir)
	if rel == "." {
		rel = ""
	}
	return org, filepath.ToSlash(rel), true
}

// place says where transcript t's card goes: the organization holding its
// folder, else the one holding the main checkout of the repository its
// folder is a worktree of (mains caches git's answer per folder). A folder
// gone (a worktree removed since) can't be resumed.
//
// ponytail: the card runs in the organization's spelling of the folder
// (orgs.Dir), as every card does; when the session ran through another
// path to it (a symlink), Claude Code may not find it from there. Running
// in t.Dir as written would take a card folder outside orgs.Dir.
func place(homes []orgHome, t claude.Transcript, mains map[string]string) (imported, bool) {
	if fi, err := os.Stat(t.Dir); err != nil || !fi.IsDir() {
		return imported{}, false
	}
	if org, sub, ok := orgHolding(homes, realDir(t.Dir)); ok {
		return imported{Transcript: t, org: org, dir: sub}, true
	}
	main, seen := mains[t.Dir]
	if !seen {
		main, _ = gitw.Main(t.Dir)
		mains[t.Dir] = main
	}
	if main == "" {
		return imported{}, false
	}
	org, sub, ok := orgHolding(homes, realDir(main))
	return imported{Transcript: t, org: org, dir: sub, tree: t.Dir}, ok
}

// importable is every session of the accounts in groups (organizations by
// their Claude profile) that an organization can take and no card has,
// newest first. It reads files and runs git: never on the UI goroutine.
func importable(home string, groups map[string][]orgHome, known map[string]bool) []imported {
	var out []imported
	mains := map[string]string{}
	for profile, homes := range groups {
		for _, t := range claude.Transcripts(home, profile) {
			if known[t.ID] {
				continue
			}
			if s, ok := place(homes, t, mains); ok {
				out = append(out, s)
			}
		}
	}
	slices.SortFunc(out, func(a, b imported) int { return b.At.Compare(a.At) })
	return out
}

// allCards calls f on every card, archived ones too.
func (u *ui) allCards(f func(c *kanban.Card)) {
	for i := range u.b.Columns {
		for j := range u.b.Columns[i].Cards {
			f(&u.b.Columns[i].Cards[j])
		}
	}
	for i := range u.b.Archive {
		f(&u.b.Archive[i])
	}
}

// cardOfSession is the card already holding Claude session sid, archived
// or not; "" none.
func (u *ui) cardOfSession(sid string) (id string) {
	u.allCards(func(c *kanban.Card) {
		if id == "" && (c.Session.ID == sid || c.WSSession == sid) {
			id = c.ID
		}
	})
	return id
}

// openImport opens the palette on the sessions Import can take, read off
// the UI goroutine: the palette says it's reading until they come.
func (u *ui) openImport() {
	u.openPalette()
	p := u.pal
	p.importing = true
	groups := map[string][]orgHome{}
	for _, o := range u.orgList {
		prof := claude.Profile(u.home, orgs.Account(u.root, o))
		groups[prof] = append(groups[prof], orgHome{o, realDir(orgs.Dir(u.root, o, ""))})
	}
	known := map[string]bool{}
	u.allCards(func(c *kanban.Card) { known[c.Session.ID], known[c.WSSession] = true, true })
	home := u.home
	go func() {
		list := importable(home, groups, known)
		u.later(func() {
			if u.pal == p {
				p.imports, p.read = list, true
			}
		})
	}()
}

// importItems is what the palette lists while importing.
func (u *ui) importItems() []*palItem {
	now := time.Now()
	var out []*palItem
	for _, s := range u.pal.imports {
		where := s.org
		if s.dir != "" {
			where += " / " + s.dir
		}
		folder, when := u.tilde(s.Dir), ago(s.At, now)
		sub := "· " + where
		if s.tree != "" { // a folder no organization holds: say which
			sub += " · " + folder
		}
		out = append(out, &palItem{id: "import:" + s.ID, kind: palAction, title: s.Title, sub: sub + " · " + when, ico: kit.IcoChat,
			preview: [][2]string{{"Organization", s.org}, {"Folder", folder}, {"Last used", when}, {"First prompt", tgfmt.Clip(s.Prompt, 200)}},
			run:     func() { u.importSession(s) }})
	}
	return out
}

// importRead is what importSession reads off the UI goroutine: the
// conversation, already written as a chat file (chat) for importDone to
// move into place, and a foreign worktree's branches.
type importRead struct {
	chat         string
	turns        int
	last         string
	branch, base string
	err          error // the transcript couldn't be read: no card
	chatErr      error // the chat couldn't be written: the card all the same
}

// importSession makes session s a card: the transcript (megabytes) is read
// and its chat written off the UI goroutine, with a foreign worktree's
// branch for Review & ship; then importDone.
func (u *ui) importSession(s imported) {
	if id := u.cardOfSession(s.ID); id != "" {
		u.openSession(id)
		return
	}
	u.showToast("Importing "+tgfmt.Clip(s.Title, 60)+"…", false)
	tmp := kanban.ChatPath(u.path, "import-"+s.ID+".tmp")
	go func() {
		var r importRead
		said, err := claude.Conversation(s.Path)
		if r.err = err; err == nil {
			msgs, turns := chatOf(said)
			r.turns, r.chat = turns, tmp
			if n := len(msgs); n > 0 {
				r.last = firstLine(msgs[n-1].Text)
			}
			os.Remove(tmp) // a leftover of an import that died
			r.chatErr = kanban.AppendChat(tmp, msgs...)
		}
		if s.tree != "" {
			r.branch = gitw.Branch(s.tree)
			if m, err := gitw.Main(s.tree); err == nil {
				r.base = gitw.DefaultBranch(m)
			}
		}
		u.later(func() { u.importDone(s, r) })
	}()
}

// importDone puts the card In progress with its conversation, and opens
// its session: the next message resumes the session where it was.
func (u *ui) importDone(s imported, r importRead) {
	if r.err != nil {
		u.showToast("Not imported: "+firstLine(r.err.Error()), true)
		return
	}
	if id := u.cardOfSession(s.ID); id != "" { // imported twice over: the first one stands
		os.Remove(r.chat)
		u.openSession(id)
		return
	}
	c := kanban.Card{Org: s.org, Dir: s.dir, Title: tgfmt.Clip(s.Title, 80), Last: r.last, Session: kanban.Session{ID: s.ID, Turns: r.turns}}
	if s.tree != "" {
		c.Worktree, c.KeepTree, c.Branch, c.Base = s.tree, true, r.branch, r.base
	}
	id := u.b.Add(u.b.Column("In progress"), c).ID
	err := r.chatErr
	if err == nil {
		err = os.Rename(r.chat, u.chatFile(id))
	}
	delete(u.chats, id) // read from the file when shown
	u.lastOrg = s.org
	u.save()
	u.openSession(id)
	if err != nil { // the session resumes all the same: only desk's copy of what was said is missing
		u.showToast("Chat not saved: "+err.Error(), true)
		return
	}
	u.showToast(u.b.Card(id).Key()+" goes on with "+tgfmt.Clip(s.Title, 60), false)
}

// chatOf is a transcript's conversation as a card's chat, and how many
// times the user spoke in it.
func chatOf(said []claude.Said) (msgs []kanban.ChatMsg, turns int) {
	for _, s := range said {
		var m kanban.ChatMsg
		switch {
		case s.You != "":
			m, turns = kanban.ChatMsg{Who: "you", Text: s.You}, turns+1
		case s.Kind == claude.KindText:
			m = kanban.ChatMsg{Who: "claude", Text: s.Text}
		default:
			m = toolMsg(s.Event)
		}
		m.At = cmp.Or(s.At, time.Now())
		msgs = append(msgs, m)
	}
	return msgs, turns
}
