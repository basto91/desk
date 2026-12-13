// Package tgpic draws the pictures Desk Control sends to Telegram (a diff,
// the board, a time report) in desk's dark look, as PNG, with no GPU or
// window: x/image/vector for the shapes, desk's embedded fonts for the
// text. Every text drawn goes through tgfmt.Redact first: a picture can't
// be masked later.
package tgpic

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"sync"

	"github.com/lfdominguez/desk/internal/fonts"
	"github.com/lfdominguez/desk/internal/tgfmt"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// W is a picture's width in dp; px is the pixels per dp (a phone's 2x), so
// pictures are 1080 px wide.
const (
	W  = 540
	px = 2
)

// maxH caps a picture's height in dp: Telegram takes photos whose sides add
// up to 10000 px at most.
const maxH = 4400

// kit's tokens (internal/ui/kit, which needs Gio): the same hexes.
var (
	cPane   = rgb(0x0e0f13)
	cPanel  = rgb(0x22232a)
	cCard   = rgb(0x1c1d23)
	cColumn = rgb(0x17181d)
	cLine   = rgb(0x2c2d34)
	cText   = rgb(0xf5f5f7)
	cText2  = rgb(0xb8b8c0)
	cText3  = rgb(0x85858e)
	cAccTxt = rgb(0x64b5ff)
	cGreen  = rgb(0x30d158)
	cRed    = rgb(0xff6961)
)

func rgb(h uint32) color.NRGBA { return color.NRGBA{uint8(h >> 16), uint8(h >> 8), uint8(h), 0xff} }

// mix is a + (b-a)·f, opaque.
func mix(a, b color.NRGBA, f float64) color.NRGBA {
	m := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*f) }
	return color.NRGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 0xff}
}

// Tile is a headline number: its label, its value, the value's color (zero:
// the text's).
type Tile struct {
	Label, Value string
	Color        color.NRGBA
}

var fontFiles = sync.OnceValue(func() map[string]*sfnt.Font {
	m := map[string]*sfnt.Font{}
	for _, n := range []string{"Manrope-Regular", "Manrope-SemiBold", "Manrope-Bold", "GeistMono-Regular", "GeistMono-Bold"} {
		b, _ := fonts.FS.ReadFile(n + ".ttf")
		if f, err := opentype.Parse(b); err == nil {
			m[n] = f
		}
	}
	return m
})

// face is a font at a size, Manrope and Geist Mono filling the glyphs it
// lacks. Not for two goroutines: each picture makes its own.
type face struct {
	fonts []*sfnt.Font
	faces []font.Face
	buf   sfnt.Buffer
	size  float64 // dp
}

func newFace(name string, size float64) *face {
	f := &face{size: size}
	for _, n := range []string{name, "Manrope-Regular", "GeistMono-Regular"} {
		ff := fontFiles()[n]
		if ff == nil || (len(f.fonts) > 0 && ff == f.fonts[0]) {
			continue
		}
		if fc, err := opentype.NewFace(ff, &opentype.FaceOptions{Size: size * px, DPI: 72, Hinting: font.HintingFull}); err == nil {
			f.fonts, f.faces = append(f.fonts, ff), append(f.faces, fc)
		}
	}
	return f
}

func (f *face) pick(r rune) font.Face {
	for i, ff := range f.fonts {
		if g, err := ff.GlyphIndex(&f.buf, r); err == nil && g != 0 {
			return f.faces[i]
		}
	}
	return f.faces[0]
}

// width is s's width in dp.
func (f *face) width(s string) float64 {
	var w fixed.Int26_6
	for _, r := range s {
		a, _ := f.pick(r).GlyphAdvance(r)
		w += a
	}
	return float64(w) / 64 / px
}

// clip is s cut to w dp, with an ellipsis when cut.
func (f *face) clip(s string, w float64) string {
	if f.width(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && f.width(string(r)+"…") > w {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

// wrap is s in lines of w dp at most, n lines at most (the last one cut).
func (f *face) wrap(s string, w float64, n int) []string {
	var out []string
	line := ""
	words := strings.Fields(s)
	for i, word := range words {
		next := strings.TrimSpace(line + " " + word)
		if f.width(next) <= w || line == "" {
			line = next
			continue
		}
		if len(out) == n-1 {
			return append(out, f.clip(line+" "+strings.Join(words[i:], " "), w))
		}
		out, line = append(out, f.clip(line, w)), word
	}
	return append(out, f.clip(line, w))
}

// pic is a picture being laid out (img nil: only measured) or drawn; x, y
// and sizes are in dp.
type pic struct {
	img  *image.RGBA
	said []string // the texts drawn, in order: what tests read
}

// render lays out f once to measure its height, then draws it on a
// picture that tall: the PNG's bytes.
func render(f func(p *pic) int) []byte {
	h := min(f(&pic{}), maxH)
	p := &pic{img: image.NewRGBA(image.Rect(0, 0, W*px, h*px))}
	draw.Draw(p.img, p.img.Bounds(), image.NewUniform(cPane), image.Point{}, draw.Src)
	f(p)
	var b bytes.Buffer
	png.Encode(&b, p.img) // to memory: no error
	return b.Bytes()
}

// rect fills x0,y0–x1,y1 with c, its corners rounded by r.
func (p *pic) rect(x0, y0, x1, y1, r float64, c color.NRGBA) {
	if p.img == nil || x1 <= x0 || y1 <= y0 {
		return
	}
	// the rasterizer covers the box alone, its origin at the box's corner
	b := image.Rect(int(x0*px), int(y0*px), int(x1*px+1), int(y1*px+1))
	z := vector.NewRasterizer(b.Dx(), b.Dy())
	ox, oy := float64(b.Min.X), float64(b.Min.Y)
	x0, y0, x1, y1, r = x0*px-ox, y0*px-oy, x1*px-ox, y1*px-oy, min(r*px, (x1-x0)*px/2, (y1-y0)*px/2)
	const k = 0.4477 // 1 − the circle's cubic constant
	f := func(v float64) float32 { return float32(v) }
	z.MoveTo(f(x0+r), f(y0))
	z.LineTo(f(x1-r), f(y0))
	z.CubeTo(f(x1-r*k), f(y0), f(x1), f(y0+r*k), f(x1), f(y0+r))
	z.LineTo(f(x1), f(y1-r))
	z.CubeTo(f(x1), f(y1-r*k), f(x1-r*k), f(y1), f(x1-r), f(y1))
	z.LineTo(f(x0+r), f(y1))
	z.CubeTo(f(x0+r*k), f(y1), f(x0), f(y1-r*k), f(x0), f(y1-r))
	z.LineTo(f(x0), f(y0+r))
	z.CubeTo(f(x0), f(y0+r*k), f(x0+r*k), f(y0), f(x0+r), f(y0))
	z.ClosePath()
	z.Draw(p.img, b, image.NewUniform(c), image.Point{})
}

// text draws s (redacted) with f, its baseline at y; the width it took.
func (p *pic) text(f *face, s string, x, y float64, c color.NRGBA) float64 {
	s = tgfmt.Redact(s)
	p.said = append(p.said, s)
	if p.img != nil {
		d := font.Drawer{Dst: p.img, Src: image.NewUniform(c), Dot: fixed.Point26_6{X: fixed.Int26_6(x * px * 64), Y: fixed.Int26_6(y * px * 64)}}
		for _, r := range s {
			d.Face = f.pick(r)
			d.DrawString(string(r))
		}
	}
	return f.width(s)
}

// head draws a picture's title and the line under it from y; the y after.
func (p *pic) head(title, sub string, y float64) float64 {
	big, small := newFace("Manrope-Bold", 22), newFace("Manrope-Regular", 13)
	p.text(big, big.clip(title, W-48), 24, y+28, cText)
	y += 40
	if sub != "" {
		p.text(small, small.clip(sub, W-48), 24, y+14, cText3)
		y += 22
	}
	return y + 12
}

// tiles draws ts three to a row from y; the y after.
func (p *pic) tiles(ts []Tile, y float64) float64 {
	if len(ts) == 0 {
		return y
	}
	label, value := newFace("Manrope-SemiBold", 12), newFace("Manrope-Bold", 22)
	const gap, h = 10.0, 68.0
	per := min(3, len(ts))
	w := (W - 48 - gap*float64(per-1)) / float64(per)
	for i, t := range ts {
		x := 24 + float64(i%per)*(w+gap)
		ty := y + float64(i/per)*(h+gap)
		p.rect(x, ty, x+w, ty+h, 8, cPanel)
		p.text(label, label.clip(t.Label, w-24), x+12, ty+22, cText3)
		c := t.Color
		if c.A == 0 {
			c = cText
		}
		p.text(value, value.clip(t.Value, w-24), x+12, ty+52, c)
	}
	rows := (len(ts) + per - 1) / per
	return y + float64(rows)*(h+gap) + 8
}
