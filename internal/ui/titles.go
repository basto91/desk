package ui

import (
	"context"
	"strings"
	"time"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/orgs"
	"github.com/lfdominguez/desk/internal/tgfmt"
)

// Card titles are Haiku's: asked once a card's session has rested a while
// after a turn (titleIdle), without an ask per turn, and only with what was
// said since the last one (Card.TitleRead): the titles stand for the rest. The title is wide, what the whole card is
// for, and changes only when the work moves elsewhere; the work at hand is a
// topic under it (kanban's Card.Entitle), and titletree.go shows the history.
// A title the user writes (Card.Named) stays theirs: topics go on under it.

// nameCard is claude.Title; tests replace it.
var nameCard = claude.Title

// titleMsgs is how many of the new messages Haiku reads, the latest;
// askedFirst and askedAgain how much of the request (runes), the first time
// and once the card has titles that say it.
const titleMsgs, askedFirst, askedAgain = 6, 2000, 300

// titleTreeMost and topicsMost are how much of a card's history Haiku reads.
const titleTreeMost, topicsMost = 6, 8

// titleIdle is how long a card's session rests after a turn before Haiku
// names it; tests shorten it.
var titleIdle = 2 * time.Minute

// titleSoon asks for card id's title once it has rested titleIdle: each
// call restarts the wait, so a card that keeps working is named only when
// it stops.
func (u *ui) titleSoon(id string) {
	u.titleWait[id]++
	n := u.titleWait[id]
	time.AfterFunc(titleIdle, func() {
		u.later(func() {
			if u.titleWait[id] == n {
				delete(u.titleWait, id)
				u.retitle(id)
			}
		})
	})
}

// retitle asks Haiku for card id's title and topic off the UI goroutine, one
// ask per card at a time, and puts them on the card, whose own title stays when
// the user wrote it. The Desk agent's session has neither.
// A card at work waits for its next turn's end; one with nothing new said
// isn't asked about.
func (u *ui) retitle(id string) {
	c := u.b.Card(id)
	if c == nil || c.Desk || u.titling[id] || c.Status == kanban.StatusWorking {
		return
	}
	text, read := u.titleText(c)
	if text == "" {
		return
	}
	u.titling[id] = true
	about, org, acct, dir := "Current title: "+c.Title+"\n"+titlesSoFar(c)+text, c.Org, orgs.Account(u.root, c.Org), u.cardDir(c)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		env, err := u.goEnv(org, "card") // part of the card's work: its sessions' provider
		var n claude.Naming
		if err == nil {
			n, err = nameCard(ctx, u.home, acct, dir, about, env...)
		}
		u.later(func() {
			delete(u.titling, id)
			c := u.b.Card(id)
			if err != nil || n.Title == "" || c == nil {
				return // ponytail: a failed ask keeps the title; the next rest asks again
			}
			c.TitleRead = read
			title := tgfmt.Clip(n.Title, 60)
			if c.Named {
				title = c.Title
			}
			c.Entitle(title, tgfmt.Clip(n.Topic, 80), time.Now())
			u.save()
		})
	}()
}

// titlesSoFar is c's history as Haiku reads it, "" none.
func titlesSoFar(c *kanban.Card) string {
	t := c.TitleTree(titleTreeMost, topicsMost)
	if t == "" {
		return ""
	}
	return "\nIts titles so far, oldest first, each with its pieces of work:\n" + t
}

// titleText is what Haiku reads to name c, past its titles: its request (its
// notes, else the first message) and the latest of what was said since it was
// last named, each cut short; "" with nothing new. read is the conversation's
// length by then, the next Card.TitleRead.
func (u *ui) titleText(c *kanban.Card) (text string, read int) {
	asked := c.Notes
	var said []string
	for _, m := range u.chat(c.ID) {
		if m.Who == "you" || m.Who == "claude" {
			if asked == "" && m.Who == "you" {
				asked = m.Text
			}
			said = append(said, m.Who+": "+tgfmt.Clip(strings.TrimSpace(m.Text), 600))
		}
	}
	read = len(said)
	from := c.TitleRead
	if from > read { // another conversation than the one read
		from = 0
	}
	if from == read {
		return "", read
	}
	most := askedFirst
	if from > 0 {
		most = askedAgain
	}
	var b strings.Builder
	if asked != "" {
		b.WriteString("\nWhat was asked:\n" + tgfmt.Clip(asked, most) + "\n")
	}
	b.WriteString("\nLatest of the conversation:\n" + strings.Join(said[max(from, read-titleMsgs):], "\n\n") + "\n")
	return b.String(), read
}
