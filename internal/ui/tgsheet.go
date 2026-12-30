package ui

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/links"
	"github.com/lfdominguez/desk/internal/tgfmt"
)

// Desk Control's card messages are sheets: a heading, the fields that
// matter, then what was said, with hints in the footer. Topic headers,
// Inbox notices and requests are all tgMsgs a theme lays out
// (tgtheme.go), so they read alike on a phone.

// tgField is one line of a sheet: its label and its value as Markdown,
// escaped by whoever made it ("" leaves the line out).
type tgField struct{ K, V string }

// tgEsc is s masked, then escaped: escaping first could hide a token
// from Redact.
func tgEsc(s string) string { return tgfmt.Escape(tgfmt.Redact(s)) }

// tgLine is s masked and escaped on one line: a multi-line reason can't
// pass for paragraphs of the sheet.
func tgLine(s string) string { return tgEsc(strings.Join(strings.Fields(s), " ")) }

// tgFoot is s as a sheet's footer.
func tgFoot(s string) string { return "<footer>" + s + "</footer>" }

// cardMsg is card c as a message of kind: its title over cardFields,
// with the card's own values for themes that lay it out themselves.
func cardMsg(kind string, c *kanban.Card, col string) *tgMsg {
	return &tgMsg{Kind: kind, Title: tgEsc(c.Title), Fields: cardFields(c, col), Links: cardLinkFields(c), Card: &tgCard{
		Key: c.Key(), Org: tgEsc(c.Org), Title: tgEsc(c.Title), Status: tgEsc(statusWords(c)),
		Emoji: rmEmoji(c.Status), Column: tgEsc(col), Session: sessionWords(c),
	}}
}

// cardFields are card c's sheet fields: its key and organization, its
// state, column col (none when ""), and each link by what it is.
func cardFields(c *kanban.Card, col string) []tgField {
	card := "`" + c.Key() + "`"
	if c.Org != "" {
		card += " · " + tgEsc(c.Org)
	}
	fs := []tgField{{"Card", card}, {"Status", rmEmoji(c.Status) + " " + tgEsc(statusWords(c))}, {"Column", tgEsc(col)}}
	return append(fs, cardLinkFields(c)...)
}

// cardLinkFields are card c's links as fields, each by what it is, with its
// state, every value masked; a URL Redact would change carries a secret,
// so it is shown masked, not linked.
func cardLinkFields(c *kanban.Card) []tgField {
	var fs []tgField
	for _, l := range c.Links {
		v := tgEsc(cmp.Or(l.Ref, l.URL))
		if tgfmt.Redact(l.URL) == l.URL {
			v = "[" + v + "](" + l.URL + ")"
		}
		if l.State != "" {
			v += " · " + tgEsc(l.State)
		}
		fs = append(fs, tgField{linkLabel(l), v})
	}
	return fs
}

// linkLabel is what link l is, as its field's label.
func linkLabel(l kanban.Link) string {
	switch {
	case ticket(l):
		return "Ticket"
	case links.IsPR(l):
		return "PR"
	case l.Kind == links.KindGitHubCommit || l.Kind == links.KindGitLabCommit:
		return "Commit"
	}
	return "Link"
}

// sessionWords is card c's session in numbers: cost, turns, context.
func sessionWords(c *kanban.Card) string {
	s := c.Session
	if s.Turns == 0 {
		return ""
	}
	w := fmt.Sprintf("$%.2f · %d turns", s.Cost, s.Turns)
	if s.Window > 0 && s.Context > 0 {
		w += fmt.Sprintf(" · %d%% context", s.Context*100/s.Window)
	}
	return w
}
