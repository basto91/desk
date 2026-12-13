package tgpic

import (
	"image/color"
	"time"
)

// Time is a time report: tiles, a bar per day (you and Claude stacked),
// and where the time went (Rows, as bars).
type Time struct {
	Title, Sub  string
	Tiles       []Tile
	Days        []Day
	Rows        []Day // by organization: Label its name
	You, Claude color.NRGBA
}

// Day is one bar: its label, what it reads ("1h 20m"), you and Claude.
type Day struct {
	Label, Total string
	You, Claude  time.Duration
}

// Draw is t as a picture.
func (t Time) Draw() []byte {
	return render(func(p *pic) int {
		y := p.head(t.Title, t.Sub, 0)
		y = p.tiles(t.Tiles, y)
		small, tiny := newFace("Manrope-SemiBold", 12), newFace("Manrope-Regular", 10)
		peak := time.Duration(1)
		for _, d := range t.Days {
			peak = max(peak, d.You+d.Claude)
		}
		if len(t.Days) > 0 {
			const ch = 150.0 // the chart's height
			p.text(small, "By day", 24, y+14, cText2)
			lx := W - 24 - small.width("Claude") - 14
			p.rect(lx, y+5, lx+9, y+14, 2, t.Claude)
			p.text(small, "Claude", lx+14, y+14, cText3)
			lx -= small.width("You") + 30
			p.rect(lx, y+5, lx+9, y+14, 2, t.You)
			p.text(small, "You", lx+14, y+14, cText3)
			y += 28
			p.rect(16, y, W-16, y+ch+50, 8, cColumn)
			base := y + 20 + ch
			slot := (W - 48) / float64(len(t.Days))
			bw := min(slot*0.6, 56)
			for i, d := range t.Days {
				x := 24 + slot*float64(i) + (slot-bw)/2
				hy, hc := ch*float64(d.You)/float64(peak), ch*float64(d.Claude)/float64(peak)
				p.rect(x, base-hy-hc, x+bw, base-hy, 3, t.Claude)
				p.rect(x, base-hy, x+bw, base, 3, t.You)
				if hy > 3 && hc > 3 { // square the join
					p.rect(x, base-hy-3, x+bw, base-hy+3, 0, t.You)
				}
				if d.You+d.Claude > 0 {
					p.text(tiny, d.Total, x+bw/2-tiny.width(d.Total)/2, base-hy-hc-5, cText3)
				}
				l := tiny.clip(d.Label, slot-2)
				p.text(tiny, l, x+bw/2-tiny.width(l)/2, base+16, cText3)
			}
			y += ch + 62
		}
		if len(t.Rows) > 0 {
			p.text(small, "By organization", 24, y+14, cText2)
			y += 26
			peak := time.Duration(1)
			for _, r := range t.Rows {
				peak = max(peak, r.You+r.Claude)
			}
			name := newFace("Manrope-SemiBold", 13)
			for _, r := range t.Rows {
				if y > maxH-40 {
					break
				}
				p.text(name, name.clip(r.Label, 150), 24, y+15, cText)
				p.text(name, r.Total, W-24-name.width(r.Total), y+15, cText3)
				x0, full := 184.0, W-24-name.width("00h 00m")-12-184
				wy, wc := full*float64(r.You)/float64(peak), full*float64(r.Claude)/float64(peak)
				p.rect(x0, y+4, x0+full, y+18, 3, cColumn)
				p.rect(x0+wy, y+4, x0+wy+wc, y+18, 3, t.Claude)
				p.rect(x0, y+4, x0+wy, y+18, 3, t.You)
				y += 26
			}
		}
		return int(y + 12)
	})
}
