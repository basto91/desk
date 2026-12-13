package tgpic

import (
	"cmp"
	"fmt"
	"image/color"
)

// Board is a list of cards in sections, under a title and headline tiles:
// the board by column, or the digest by part.
type Board struct {
	Title, Sub string
	Of         string // what a section is ("column"; "" section), for the count of those left out
	Tiles      []Tile
	Sections   []Section
}

// Section is a column (or a digest's part): its cards drawn, Count cards
// in all (more than len(Cards): the rest counted).
type Section struct {
	Title string
	Color color.NRGBA
	Count int
	Cards []Card
}

// Card is one card: its key, title, status (said in Color), organization
// and labels.
type Card struct {
	Key, Title, Status, Org string
	Color                   color.NRGBA
	Labels                  []Label
}

// Label is a label and its color.
type Label struct {
	Name  string
	Color color.NRGBA
}

// sectionCards is how many cards a section draws at most.
const sectionCards = 8

// Draw is b as a picture: when it would be taller than maxH, each section
// draws fewer cards (down to one), and only then are the last sections
// left out, counted at the bottom.
func (b Board) Draw() []byte {
	per := b.fit()
	return render(func(p *pic) int { h, _ := b.layout(p, per); return h })
}

// fit is how many cards a section draws so that every section fits, one
// when none does.
func (b Board) fit() int {
	per := sectionCards
	for ; per > 1; per-- {
		if _, cut := b.layout(&pic{}, per); !cut {
			break
		}
	}
	return per
}

// boardFaces are the faces a board draws with.
type boardFaces struct{ hd, cnt, key, meta, title, pill *face }

// layout lays b out on p, per cards a section at most: its height, and
// whether sections were left out.
func (b Board) layout(p *pic, per int) (int, bool) {
	y := p.head(b.Title, b.Sub, 0)
	y = p.tiles(b.Tiles, y)
	f := boardFaces{newFace("Manrope-Bold", 15), newFace("Manrope-SemiBold", 13), newFace("GeistMono-Regular", 11),
		newFace("Manrope-Regular", 11), newFace("Manrope-SemiBold", 14), newFace("Manrope-SemiBold", 10)}
	for si, s := range b.Sections {
		if y > maxH-200 { // the rest counted, in the room left (a section of one card and the note fit in it)
			cards, n := 0, len(b.Sections)-si
			for _, s := range b.Sections[si:] {
				cards += s.Count
			}
			msg := fmt.Sprintf("+ %d more %s, %d %s — see the text below", n, plural(n, cmp.Or(b.Of, "section")), cards, plural(cards, "card"))
			p.text(f.cnt, f.cnt.clip(msg, W-48), 24, y+20, cText2)
			return int(y + 34), true
		}
		p.rect(24, y+12, W-24, y+36, 6, cColumn)
		p.rect(24, y+12, 28, y+36, 2, s.Color)
		x := 38 + p.text(f.hd, f.hd.clip(s.Title, W-140), 38, y+29, cText)
		p.text(f.cnt, fmt.Sprint(s.Count), x+8, y+29, cText3)
		y += 44
		drawn := 0
		for _, c := range s.Cards {
			if drawn == per { // Draw picked per so these fit, the last section's included
				break
			}
			drawn++
			y = p.card(c, y, f) + 8
		}
		if more := s.Count - drawn; more > 0 && len(s.Cards) > 0 {
			p.text(f.cnt, fmt.Sprintf("+ %d more", more), 40, y+12, cText3)
			y += 20
		}
		y += 8
	}
	return int(y + 4), false
}

// card draws c from y; the y after it.
func (p *pic) card(c Card, y float64, f boardFaces) float64 {
	lines := f.title.wrap(c.Title, W-80, 2)
	h := 30 + 19*float64(len(lines))
	if len(c.Labels) > 0 || c.Status != "" {
		h += 22
	}
	p.rect(24, y, W-24, y+h, 6, cCard)
	p.rect(24, y, 28, y+h, 2, c.Color)
	p.text(f.key, c.Key, 40, y+19, cText3)
	if c.Org != "" {
		o := f.meta.clip(c.Org, 160)
		p.text(f.meta, o, W-36-f.meta.width(o), y+19, cText3)
	}
	for k, l := range lines {
		p.text(f.title, l, 40, y+40+19*float64(k), cText)
	}
	ly, lx := y+34+19*float64(len(lines)), 40.0
	if c.Status != "" {
		p.rect(lx, ly-1, lx+8, ly+7, 4, c.Color)
		lx += 14 + p.text(f.pill, c.Status, lx+14, ly+7, c.Color) + 10
	}
	for _, l := range c.Labels {
		w := f.pill.width(l.Name) + 16
		if lx+w > W-40 {
			break
		}
		p.rect(lx, ly-6, lx+w, ly+12, 9, mix(cCard, l.Color, 0.22))
		p.text(f.pill, l.Name, lx+8, ly+7, mix(l.Color, cText, 0.35))
		lx += w + 6
	}
	return y + h
}

// plural is word for n of it: "card", "cards".
func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}
