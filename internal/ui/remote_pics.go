package ui

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lfdominguez/desk/internal/diff"
	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/tgbot"
	"github.com/lfdominguez/desk/internal/tgfmt"
	"github.com/lfdominguez/desk/internal/tgpic"
	"github.com/lfdominguez/desk/internal/ui/kit"
)

// Desk Control's pictures (internal/tgpic draws them): a file change's diff
// in its approval (an infra file approval, a card's Edit or Write), /board,
// /digest and /time. The text goes along: a diff folded in the caption
// when it fits, else as a .diff document; a list after the picture.

// timeWords are /time's (and time_report's) words for timeSpans.
var timeWords = []string{"today", "week", "7days", "month"}

// rmDiffCaption is head (HTML) with d folded under it when a caption that
// long fits Telegram (1024), else with a line saying the whole diff follows
// as a file; fits says which.
func rmDiffCaption(head, d string) (string, bool) {
	d = strings.TrimRight(d, "\n")
	if h := head + "\n<blockquote expandable><pre>" + html.EscapeString(d) + "</pre></blockquote>"; tgfmt.Len(h) <= 1024 {
		return h, true
	}
	return head + fmt.Sprintf("\nThe whole diff, %d lines, follows as a file.", strings.Count(d, "\n")+1), false
}

// rmDiffDoc is the op that sends diff d as the document name.
func rmDiffDoc(d, name string) rmOp {
	return rmOp{out: tgbot.Out{Text: "The whole diff", Silent: true}, file: []byte(d), name: name}
}

// editMax is the largest file a card's edit is diffed against.
const editMax = 1 << 20

// editDiff is a card's Edit, MultiEdit or Write request r as the file it
// changes, a verb and a unified diff ("" when r is none of them). Against
// the file as it reads now when the edit applies to it, so the lines are
// numbered; else the edit's own old and new text.
func editDiff(r *askState) (path, verb, d string) {
	var in struct {
		Path    string `json:"file_path"`
		Content string `json:"content"`
		edit
		Edits []edit `json:"edits"`
	}
	if r == nil || json.Unmarshal(r.r.Input, &in) != nil || in.Path == "" {
		return "", "", ""
	}
	var old string
	if st, err := os.Stat(in.Path); err == nil && st.Size() <= editMax {
		b, _ := os.ReadFile(in.Path)
		old = string(b)
	}
	next := old
	switch r.r.Tool {
	case "Write":
		next, verb = in.Content, "write"
	case "Edit", "MultiEdit":
		verb = "edit"
		if r.r.Tool == "Edit" {
			in.Edits = []edit{in.edit}
		}
		for _, e := range in.Edits {
			if e.Old == "" || !strings.Contains(next, e.Old) { // not as the file reads: the edits' own text
				var o, n []string
				for _, e := range in.Edits {
					o, n = append(o, e.Old), append(n, e.New)
				}
				old, next = strings.Join(o, "\n"), strings.Join(n, "\n")
				break
			}
			n := 1
			if e.All {
				n = -1
			}
			next = strings.Replace(next, e.Old, e.New, n)
		}
	default:
		return "", "", ""
	}
	d, _, _ = diff.Unified(old, next, 3)
	return in.Path, verb, d
}

// edit is one of an Edit's (or MultiEdit's) changes.
type edit struct {
	Old string `json:"old_string"`
	New string `json:"new_string"`
	All bool   `json:"replace_all"`
}

// diffPic is a card's file edit as Telegram gets it: a photo of its diff.
type diffPic struct {
	caption    string        // HTML, the diff folded in when it fits
	draw       func() []byte // the picture: pure, for any goroutine
	diff, name string        // the diff as a document named name, when the caption can't fold it ("" otherwise)
}

// editPic is card request a as a diffPic under head (HTML), nil when it
// isn't a file's edit or something in it would be masked (a picture can't
// be masked: it goes as text then).
func editPic(a *askState, head string) *diffPic {
	path, verb, d := editDiff(a)
	if d == "" || tgfmt.Redact(d) != d || tgfmt.Redact(path) != path {
		return nil
	}
	h, fits := rmDiffCaption(head+"🔐 <b>Wants to "+verb+"</b> <code>"+html.EscapeString(path)+"</code>", d)
	p := &diffPic{caption: h, draw: func() []byte { return tgpic.Diff(path, d) }}
	if !fits {
		p.diff, p.name = d, filepath.Base(path)+".diff"
	}
	return p
}

// rmEditPic makes j's request for card request a, when editPic takes it,
// a photo of its diff, the document after it when the caption can't hold it.
func (u *ui) rmEditPic(j *rmJob, a *askState) {
	p := editPic(a, "")
	if p == nil {
		return
	}
	j.ask.Markdown, j.ask.HTML = "", p.caption
	j.askKind, j.askName, j.askFile = "photo", "edit.png", p.draw
	if p.diff != "" {
		j.ops = append(j.ops, rmDiffDoc(p.diff, p.name))
	}
}

// phonePic sends card's diffPic p to the private chat's thread with rows
// (off the UI goroutine), then its document when it has one; the photo is
// kept as card's for the replies to it.
func (u *ui) phonePic(thread int64, p *diffPic, rows [][]tgbot.Button, card string) {
	bot, chat := u.phone.bot, u.phone.chat
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		id, err := bot.Media(ctx, tgbot.Out{Chat: chat, Thread: thread, HTML: p.caption, Rows: rows}, "photo", "edit.png", p.draw())
		if err == nil && p.diff != "" {
			_, err = bot.Media(ctx, tgbot.Out{Chat: chat, Thread: thread, Text: "The whole diff", Silent: true}, "document", p.name, []byte(p.diff))
		}
		u.later(func() {
			if id != 0 {
				u.phone.cards[id] = card
			}
			if err != nil {
				u.showToast("Phone: "+firstLine(err.Error()), true)
			}
		})
	}()
}

// gnPicAt sends the picture pic draws (off the UI goroutine) as a photo
// with caption and rows, then md (redacted, split) after it, in order.
func (u *ui) gnPicAt(chat, thread int64, name, caption string, pic func() []byte, md string, rows [][]tgbot.Button) {
	bot := u.phone.bot
	parts := tgfmt.Split(tgfmt.Redact(md), tgfmt.RichMax)
	caption = tgfmt.Redact(caption)
	u.phone.inOrder(chat, func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if _, err := bot.Media(ctx, tgbot.Out{Chat: chat, Thread: thread, Text: caption, Rows: rows}, "photo", name, pic()); err != nil {
			u.later(func() { u.showToast("Telegram: "+firstLine(err.Error()), true) })
			return
		}
		u.gnParts(ctx, bot, chat, thread, parts, nil, "")
	})
}

// picCard is card c in a picture: its status in words and color, else its
// column's color.
func picCard(c kanban.Card, col color.NRGBA, org bool) tgpic.Card {
	p := tgpic.Card{Key: c.Key(), Title: cardTitle(&c), Status: statusName[c.Status], Color: col}
	if sc, ok := statusColor[c.Status]; ok {
		p.Color = sc
	}
	if org {
		p.Org = c.Org
	}
	for _, l := range c.Labels {
		p.Labels = append(p.Labels, tgpic.Label{Name: l, Color: labelColor(l)})
	}
	return p
}

// gnBoardPic answers /board: the board (org's, "" every one) as a picture,
// a section per column (Done counted), then gnBoard's text.
func (u *ui) gnBoardPic(org string) {
	if org != "" {
		o, ok := u.gnOrg(org)
		if !ok {
			u.gnPost(u.gnBoard(org), nil, "")
			return
		}
		org = o
	}
	b := tgpic.Board{Title: cmp.Or(org, "The board"), Of: "column"}
	open, waiting, done := 0, 0, 0
	for i, col := range u.b.Columns {
		s := tgpic.Section{Title: col.Title, Color: u.colAccent(i)}
		for _, c := range col.Cards {
			if c.Parent != "" || c.AdHoc || (org != "" && c.Org != org) { // the board's own, as gnBoard
				continue
			}
			s.Count++
			if col.Title == "Done" {
				done++
				continue
			}
			open++
			if u.asks[c.ID] != nil || c.Status == kanban.StatusWaiting {
				waiting++
			}
			s.Cards = append(s.Cards, picCard(c, s.Color, org == ""))
		}
		if s.Count > 0 {
			b.Sections = append(b.Sections, s)
		}
	}
	b.Tiles = []tgpic.Tile{{Label: "Open", Value: fmt.Sprint(open)}, {Label: "Your turn", Value: fmt.Sprint(waiting), Color: kit.CAccText}, {Label: "Done", Value: fmt.Sprint(done), Color: kit.CGreen}}
	u.gnPicAt(u.phone.chat, u.phone.thread, "board.png", b.Title, b.Draw, u.gnBoard(org), nil)
}

// gnDigestPic answers /digest: span's (digestSpans') digest as a picture,
// a tile and a section per part, then digestText.
func (u *ui) gnDigestPic(span int) {
	since := digestSince(span, time.Now())
	b := tgpic.Board{Title: "Digest", Sub: "Since " + since.Format("Mon Jan 2"), Of: "part"}
	tones := []color.NRGBA{kit.CGreen, kit.Accents[5], kit.COrange, kit.Accents[7]}
	for part, cs := range u.digestCards("", since) {
		b.Tiles = append(b.Tiles, tgpic.Tile{Label: digestParts[part], Value: fmt.Sprint(len(cs)), Color: tones[part]})
		if len(cs) == 0 {
			continue
		}
		s := tgpic.Section{Title: digestParts[part], Color: tones[part], Count: len(cs)}
		for _, c := range cs {
			s.Cards = append(s.Cards, picCard(c, tones[part], true))
		}
		b.Sections = append(b.Sections, s)
	}
	u.gnPicAt(u.phone.chat, u.phone.thread, "digest.png", b.Title+" · "+digestSpans[span], b.Draw, u.digestText("", since), nil)
}

// gnTimePic answers /time: span's (timeSpans') report as a picture (tiles,
// a bar a day, by organization), timeText after it, and the other ranges as
// buttons under the picture.
func (u *ui) gnTimePic(span int) {
	r := u.report(span, "", timeNow())
	t := tgpic.Time{Title: "Time · " + timeSpans[span], You: cYou, Claude: cClaude,
		Sub: r.from.Format("Mon Jan 2") + " – " + r.to.AddDate(0, 0, -1).Format("Mon Jan 2"),
		Tiles: []tgpic.Tile{{Label: "You", Value: dur(r.you), Color: cYou}, {Label: "Claude", Value: dur(r.claude), Color: cClaude},
			{Label: "Finished", Value: fmt.Sprint(r.finished)}, {Label: "Cycle time", Value: dur(r.cycle)}, {Label: "Lead time", Value: dur(r.lead)}}}
	for _, d := range r.days {
		l := d.day.Format("Mon")
		if len(r.days) > 7 {
			l = d.day.Format("2")
		}
		t.Days = append(t.Days, tgpic.Day{Label: l, Total: dur(d.you + d.claude), You: d.you, Claude: d.claude})
	}
	for _, o := range r.orgs {
		t.Rows = append(t.Rows, tgpic.Day{Label: o.name, Total: dur(o.total()), You: o.you, Claude: o.claude})
	}
	var row []tgbot.Button
	for i, s := range timeSpans {
		if i != span {
			row = append(row, u.gnKeepButton(s, "", func() string { u.gnTimePic(i); return s }))
		}
	}
	u.gnPicAt(u.phone.chat, u.phone.thread, "time.png", t.Title, t.Draw, timeText(r), [][]tgbot.Button{row})
}
