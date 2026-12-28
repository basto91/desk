package kanban

import (
	"slices"
	"strings"
	"time"
)

// A card's title is wide: what its whole session is about, however many
// pieces of work that takes. Each piece is a topic under the title it was
// done for, so Card.Titles reads as a short tree of the card's history.

// Title is a wide title a card had and the work done under it, oldest first.
type Title struct {
	Text   string    `json:"text"`
	At     time.Time `json:"at"`
	Topics []Topic   `json:"topics,omitempty"`
}

// Topic is one piece of a card's work, in a few words.
type Topic struct {
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

// Entitle gives c its wide title and notes topic (the work at hand, "" none)
// under it: a title that changed starts a new root, the same ones add
// nothing. The first time, the title c had until then becomes the first topic.
func (c *Card) Entitle(title, topic string, now time.Time) {
	ts := slices.Clone(c.Titles)
	if len(ts) == 0 {
		t := Title{Text: title, At: c.Created}
		if c.Title != "" && !strings.EqualFold(c.Title, title) {
			t.Topics = []Topic{{c.Title, c.Created}}
		}
		ts = append(ts, t)
	} else if !strings.EqualFold(ts[len(ts)-1].Text, title) {
		ts = append(ts, Title{Text: title, At: now})
	}
	t := &ts[len(ts)-1]
	if n := len(t.Topics); topic != "" && !strings.EqualFold(topic, t.Text) && (n == 0 || !strings.EqualFold(topic, t.Topics[n-1].Text)) {
		t.Topics = append(slices.Clone(t.Topics), Topic{topic, now})
	}
	c.Title, c.Titles = t.Text, ts
}

// Topic is what c works on now under its title, "" unknown.
func (c Card) Topic() string {
	if n := len(c.Titles); n > 0 {
		if ts := c.Titles[n-1].Topics; len(ts) > 0 {
			return ts[len(ts)-1].Text
		}
	}
	return ""
}

// TitleTree is c's titles and their topics as a nested Markdown list, oldest
// first: the last titles, and the last topics of each. "" without any.
func (c Card) TitleTree(titles, topics int) string {
	var b strings.Builder
	for _, t := range c.Titles[max(0, len(c.Titles)-titles):] {
		b.WriteString("- " + t.Text + "\n")
		for _, x := range t.Topics[max(0, len(t.Topics)-topics):] {
			b.WriteString("  - " + x.Text + "\n")
		}
	}
	return b.String()
}
