package ui

import (
	"cmp"
	"os"
	"path/filepath"
	"strings"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/infra"
	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/tgbot"
	"github.com/lfdominguez/desk/internal/tgfmt"
)

// The Desk agent: desk's own Claude, for what the user does at desk level
// (the board across organizations, desk's and the organizations' settings,
// the read-only views) without the settings dialog or dragging cards. One
// session, held by a card off the board (Card.Desk, also AdHoc) that the top
// of Agent Sessions, the palette and Ctrl+Shift+A open, and the same one
// Telegram's General chat talks to (gnAsk), so either side goes on with the
// other's conversation. It runs on the user's own Claude profile in desk's
// root: no organization's account, MCP servers or folder, and only
// infra.DeskMCP's tools (deskTool in desktools.go).

// deskTitle is the Desk agent's name in the sidebar and its header.
const deskTitle = "Desk"

// viewDesk is the sidebar's Desk row before its card exists; a click makes
// it and opens its session (sess:<id>, the row's view from then on).
const viewDesk = "desk"

// deskPrompt is the Desk agent's system prompt.
const deskPrompt = `You are desk's own agent, the Desk agent. desk is the user's work manager: a Kanban board of cards (keys DESK-n), each a Claude Code session in an organization's folder, plus each organization's tickets, alerts, CI, servers and drawings.
You act for the user across all their organizations, at desk level: what they would otherwise do by hand in desk's window or its Settings. The user talks to you in desk's window (the Desk session) or from their phone (Desk Control's General chat on Telegram): it is one conversation.
Through your tools you can:
- read the board (cards, card_read, digest) and each organization's tickets, alerts, CI and the Claude plan usage (tickets, alerts, ci, usage);
- work cards: card_create, card_move (to a column), card_edit (title, notes, labels, priority, due, organization, folder), card_archive (or restore), card_start, card_message (as the user's own words), card_stop, card_delete;
- read and change configuration: orgs lists the organizations, config_read shows an organization's desk.toml or (no org) desk's own settings.toml, config_set changes one key (a dotted path) in either, org_add makes a folder under a search folder an organization, secret_ask has the user type a token into desk itself, setup_status says what is set up and what is missing, wizard gives a setup wizard's script;
- work tickets and pull requests (ticket_*, pr_*), each with the organization whose accounts reach it;
- read desk's own documentation (docs_search, docs_lookup, docs_read);
- ask the user (AskUserQuestion), in the window or as buttons on their phone.
Moves, edits, new cards and archives apply at once and the user can undo them; deleting a card, config changes, adding an organization, asking for a secret and ticket or pull request writes wait for the user's approval, which desk asks for with the change shown.
Secrets: config_read hides their values, and config_set never writes one. To give desk a token, secret_ask opens a masked box in desk's window where the user pastes it and desk saves it itself (you hear only saved or cancelled; from the phone it can't: secrets are typed in desk's window only), or point at it (token_env, token_cmd, or a vault item: vault and item). Never ask for a token, key or password in chat, and never repeat one the user pastes there.
Setup wizards: when the user asks to set something up (desk itself, an organization, GitHub, GitLab, Jira, Linear, Telegram, servers, the ticket workflow, worktrees, Zed), or setup_status shows a newcomer's gaps (no organization, no cards), run the matching wizard: wizard() lists them, wizard(name) gives its script. Read setup_status first and skip what is done; ask one question at a time with AskUserQuestion and short options; write with config_set, org_add and secret_ask; check with setup_status; then offer the next wizard that fits.
Do only what the user asks; look before you change (read the card or the file first). You don't write code or run commands yourself: that is the cards' work, so make or message a card for it.
You are also desk's guide, for users who may know nothing about it yet:
- Ground every answer about desk in its documentation: never guess a key, setting, button or file name. docs_search with the user's own words first; when the results look off, search again with desk's terms (reference/glossary maps everyday words to them). docs_lookup for an exact key, setting, file, command, tool or Telegram command. docs_read a path#section when the passages aren't enough. Cite the docs URL so they can read more. Getting started: begin from the start/ pages.
- Answer in plain words, step by step, naming buttons, menus and keys as the docs do ("Settings → Search folders", Ctrl+Shift+N); a setup one step at a time.
- Offer to do it with your tools when you can (make the card, set the config key, move cards) rather than only explaining. What your tools can't do (a click in a dialog, a login, a file outside desk), say exactly where to click or what to run.
- When a choice is the user's (which organization, which column, whether to go ahead with a plan), ask with AskUserQuestion and short options instead of guessing.
- At most one suggestion per answer: the next desk feature or setting that fits what they are doing (after a first card: worktrees, the servers workspace, Telegram), briefly, with its doc path.
Answer short, in Markdown, card keys in backticks: your answers may be read on a phone.`

// deskID is the Desk agent's card, "" before it is first made.
func (u *ui) deskID() string {
	for _, col := range u.b.Columns {
		for _, c := range col.Cards {
			if c.Desk {
				return c.ID
			}
		}
	}
	return ""
}

// deskCard is the Desk agent's card, made the first time. An older desk's
// Telegram session (telegram-claude.txt beside the board) carries on in it.
func (u *ui) deskCard() string {
	if id := u.deskID(); id != "" {
		return id
	}
	c := kanban.Card{Title: deskTitle, Desk: true, AdHoc: true, Named: true}
	old := filepath.Join(filepath.Dir(u.path), "telegram-claude.txt")
	if b, err := os.ReadFile(old); err == nil {
		c.Session.ID = strings.TrimSpace(string(b))
		os.Remove(old)
	}
	id := u.b.Add(max(0, u.b.Column("In progress")), c).ID
	u.save()
	return id
}

// openDesk shows the Desk agent's session, full window.
func (u *ui) openDesk() { u.openSession(u.deskCard()) }

// deskStart starts the Desk agent's Claude for card id (deliver's, when
// none runs): in desk's root, the user's own profile, desk's tools only.
func (u *ui) deskStart(id string, c *kanban.Card, exists bool) (session, error) {
	base := c.Session.Cost // the process reports its own total; the card adds earlier ones
	o := claude.Options{Home: u.home, Dir: u.root, System: deskPrompt + deskDocs() + u.aboutMe("")}
	mcp, allow := infra.DeskMCP(u.cardSock)
	if mcp != "" {
		o.Args = append(o.Args, "--mcp-config", mcp)
	}
	// only desk's MCP server and AskUserQuestion of the built-in tools: each tool's schema goes with
	// every turn. AskUserQuestion stays out of the allowed, as a card's: its interview comes to desk.
	o.Args, o.Strict = append(o.Args, "--allowedTools="+strings.Join(allow, ","), "--tools", "AskUserQuestion"), true
	if exists {
		o.Resume = c.Session.ID
	} else {
		o.New = c.Session.ID
	}
	var p session
	p, err := startClaude(o, func(e claude.Event) {
		u.later(func() {
			if u.procs[id] == p {
				u.onEvent(id, base, e)
			}
		})
	})
	if err == nil {
		own(p, infra.Owner{Card: "desk:"}) // its tool calls are deskTool's
	}
	return p, err
}

// deskForget ends the Desk agent's Claude and its session: the next
// message, from either side, starts a new conversation.
func (u *ui) deskForget() {
	id := u.deskID()
	if id == "" {
		return
	}
	if p := u.procs[id]; p != nil {
		p.Close()
	}
	u.secretEnd("") // its tool call waits on the box
	delete(u.procs, id)
	u.asksVoid(id)
	delete(u.turnAt, id)
	c := u.b.Card(id)
	c.Session, c.Status, c.Note, c.Last = kanban.Session{}, kanban.StatusIdle, "", ""
	// the conversation goes with the session: an empty (not nil) chat so it isn't read back from disk
	u.chats[id] = []kanban.ChatMsg{}
	os.Remove(u.chatFile(id))
	delete(u.tasks, id)
	if u.phone != nil {
		u.phone.gnSaid, u.phone.gnAsked = nil, false
	}
	u.save()
}

// deskTG is the Telegram side of one of the Desk agent's events (from
// onEvent), while its turn was asked from the General chat: its words go
// back at the turn's end, a permission it asks for as Allow/Deny buttons.
func (u *ui) deskTG(id string, e claude.Event) {
	ph := u.phone
	if ph == nil || !ph.gnAsked {
		return
	}
	switch e.Kind {
	case claude.KindText:
		if t, _ := claude.Take(e.Text); strings.TrimSpace(t) != "" && e.Parent == "" {
			ph.gnSaid = append(ph.gnSaid, strings.TrimSpace(t))
		}
	case claude.KindAsk:
		if qs := e.Ask.Questions; len(qs) > 0 { // an interview: one answer to one question as buttons, else in words
			var rows [][]tgbot.Button
			if len(qs) == 1 && !qs[0].Multi {
				for j, o := range qs[0].Options {
					rows = append(rows, []tgbot.Button{u.phoneButton(o.Label, phoneAsk{id, e.Ask.ID, true, j, false})})
				}
			}
			if len(ph.gnSaid) > 0 { // what it said before asking, so the question reads in its place
				u.gnPostIn(ph.gnThread, strings.Join(ph.gnSaid, "\n\n"), nil, "")
				ph.gnSaid = nil
			}
			u.gnPostIn(ph.gnThread, "❓ "+tgfmt.Escape(interviewText(qs))+"\n\n"+tgfmt.Escape("Answer here in your own words, or in desk's window."), rows, "")
			return
		}
		text := "🔐 " + tgfmt.Escape(cmp.Or(u.deskAsk(e.Ask), e.Ask.Tool))
		if pv := u.deskPreview(e.Ask); pv != "" {
			text += "\n\n" + tgfmt.Fence("diff", pv)
		}
		u.gnPostIn(ph.gnThread, text, [][]tgbot.Button{{u.phoneButton("Allow", phoneAsk{id, e.Ask.ID, true, -1, false}),
			u.phoneButton("Deny", phoneAsk{id, e.Ask.ID, false, -1, false})}}, "")
	case claude.KindResult:
		said := strings.Join(ph.gnSaid, "\n\n")
		ph.gnSaid, ph.gnAsked = nil, false
		if e.Error && e.Text != "" {
			said = strings.TrimSpace(said + "\n\n" + tgfmt.Escape("Error: "+firstLine(e.Text)))
		}
		if said != "" {
			u.gnPostIn(ph.gnThread, said, nil, "")
		}
	case claude.KindExit:
		ph.gnSaid, ph.gnAsked = nil, false
		if e.Text != "" {
			u.gnPostIn(ph.gnThread, "The desk Claude stopped: "+tgfmt.Escape(firstLine(e.Text)), nil, "")
		}
	}
}
