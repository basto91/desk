package tgpic

import (
	"fmt"
	"image/color"
)

// Board is a list of cards in sections, under a title and headline tiles:
// the board by column, or the digest by part.
type Board struct {
	Title, Sub string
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

// Draw is b as a picture.
func (b Board) Draw() []byte {
	return render(func(p *pic) int {
		y := p.head(b.Title, b.Sub, 0)
		y = p.tiles(b.Tiles, y)
		hd, cnt := newFace("Manrope-Bold", 15), newFace("Manrope-SemiBold", 13)
		key, meta := newFace("GeistMono-Regular", 11), newFace("Manrope-Regular", 11)
		title, pill := newFace("Manrope-SemiBold", 14), newFace("Manrope-SemiBold", 10)
		for _, s := range b.Sections {
			if y > maxH-120 {
				break
			}
			p.rect(24, y+12, W-24, y+36, 6, cColumn)
			p.rect(24, y+12, 28, y+36, 2, s.Color)
			x := 38 + p.text(hd, hd.clip(s.Title, W-140), 38, y+29, cText)
			p.text(cnt, fmt.Sprint(s.Count), x+8, y+29, cText3)
			y += 44
			for i, c := range s.Cards {
				if i == sectionCards || y > maxH-80 {
					break
				}
				lines := title.wrap(c.Title, W-80, 2)
				h := 30 + 19*float64(len(lines))
				if len(c.Labels) > 0 || c.Status != "" {
					h += 22
				}
				p.rect(24, y, W-24, y+h, 6, cCard)
				p.rect(24, y, 28, y+h, 2, c.Color)
				p.text(key, c.Key, 40, y+19, cText3)
				if c.Org != "" {
					o := meta.clip(c.Org, 160)
					p.text(meta, o, W-36-meta.width(o), y+19, cText3)
				}
				for k, l := range lines {
					p.text(title, l, 40, y+40+19*float64(k), cText)
				}
				ly := y + 34 + 19*float64(len(lines))
				lx := 40.0
				if c.Status != "" {
					p.rect(lx, ly-1, lx+8, ly+7, 4, c.Color)
					lx += 14 + p.text(pill, c.Status, lx+14, ly+7, c.Color) + 10
				}
				for _, l := range c.Labels {
					w := pill.width(l.Name) + 16
					if lx+w > W-40 {
						break
					}
					p.rect(lx, ly-6, lx+w, ly+12, 9, mix(cCard, l.Color, 0.22))
					p.text(pill, l.Name, lx+8, ly+7, mix(l.Color, cText, 0.35))
					lx += w + 6
				}
				y += h + 8
			}
			if more := s.Count - min(len(s.Cards), sectionCards); more > 0 && len(s.Cards) > 0 {
				p.text(cnt, fmt.Sprintf("+ %d more", more), 40, y+12, cText3)
				y += 20
			}
			y += 8
		}
		return int(y + 4)
	})
}
