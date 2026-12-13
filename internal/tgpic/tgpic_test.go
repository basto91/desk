package tgpic

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lfdominguez/desk/internal/diff"
)

// decode checks b is a PNG W·px wide, and keeps it as name under
// $TGPIC_OUT when that is set (to look at).
func decode(t *testing.T, b []byte, name string) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if s := img.Bounds().Size(); s.X != W*px || s.Y < 100 || s.Y > maxH*px {
		t.Fatalf("size %v", s)
	}
	if dir := os.Getenv("TGPIC_OUT"); dir != "" {
		os.WriteFile(filepath.Join(dir, name), b, 0o644)
	}
	return img
}

// has says some pixel of img is c.
func has(img image.Image, c color.NRGBA) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if color.NRGBAModel.Convert(img.At(x, y)) == c {
				return true
			}
		}
	}
	return false
}

func TestDiff(t *testing.T) {
	old := "server {\n\tlisten 80;\n\tserver_name example.com;\n\troot /srv/www;\n}\n"
	next := "server {\n\tlisten 443 ssl;\n\tserver_name example.com www.example.com;\n\troot /srv/www;\n\tindex index.html;\n}\n"
	u, _, _ := diff.Unified(old, next, 3)
	img := decode(t, Diff("/etc/nginx/sites-enabled/site.conf", "--- a\n+++ b\n"+u), "diff.png")
	if !has(img, mix(cColumn, cRed, 0.16)) || !has(img, mix(cColumn, cGreen, 0.14)) {
		t.Fatal("no removed or added line's background")
	}
}

func TestDiffLong(t *testing.T) {
	var a, b strings.Builder
	for i := range 200 {
		fmt.Fprintf(&a, "line %d\n", i)
		fmt.Fprintf(&b, "line %d changed\n", i)
	}
	u, _, _ := diff.Unified(a.String(), b.String(), 3)
	short, _, _ := diff.Unified("a\n", "b\n", 3)
	long, one := decode(t, Diff("big.txt", u), "diff-long.png"), decode(t, Diff("one.txt", short), "diff-one.png")
	// diffRows rows and the "more" line, not 400 rows
	if h := long.Bounds().Dy(); h > one.Bounds().Dy()+diffRows*18*px+80*px {
		t.Fatalf("a long diff drew %d px", h)
	}
}

func TestChunks(t *testing.T) {
	if got := chunks("abcdefgh", 3, 2); len(got) != 2 || got[0] != "abc" || got[1] != "de…" {
		t.Fatal(got)
	}
	if got := chunks("ab", 3, 2); len(got) != 1 || got[0] != "ab" {
		t.Fatal(got)
	}
}

func TestBoard(t *testing.T) {
	blue, purple := rgb(0x0a84ff), rgb(0xbf5af2)
	var many []Card
	for i := range 20 {
		many = append(many, Card{Key: fmt.Sprintf("DESK-%d", 30+i), Title: "Backlog item", Color: blue})
	}
	b := Board{Title: "The board", Sub: "Acme, Globex", Tiles: []Tile{{Label: "Cards", Value: "24"}, {Label: "Waiting on you", Value: "2", Color: blue}},
		Sections: []Section{
			{Title: "In progress", Color: rgb(0xffd60a), Count: 2, Cards: []Card{
				{Key: "DESK-12", Title: "Fix the login redirect loop after the session expires on the mobile site", Status: "Working", Org: "Acme", Color: purple,
					Labels: []Label{{"auth", blue}, {"bug", rgb(0xff6fa8)}}},
				{Key: "DESK-14", Title: "Rotate the API token", Status: "Your turn", Org: "Globex", Color: blue},
			}},
			{Title: "Backlog", Color: rgb(0x8e8e9a), Count: 20, Cards: many},
			{Title: "Done", Color: rgb(0x30d158), Count: 31},
		}}
	img := decode(t, b.Draw(), "board.png")
	if !has(img, purple) {
		t.Fatal("no status color")
	}
}

// TestLimits: long text is cut, a glyph no font has still draws, and a
// picture stops at maxH however much is asked.
func TestLimits(t *testing.T) {
	long := strings.Repeat("a very long title that goes on ", 12)
	secs := func(n int) []Section {
		var out []Section
		for i := range n {
			var cs []Card
			for range 10 {
				cs = append(cs, Card{Key: "DESK-1", Title: long + "🙂", Org: long, Status: "Working", Labels: []Label{{long, rgb(0xff0000)}}})
			}
			out = append(out, Section{Title: fmt.Sprint("Column ", i), Count: 10, Cards: cs})
		}
		return out
	}
	if s := decode(t, Board{Title: long, Sub: long, Of: "column", Sections: secs(40)}.Draw(), "board-long.png").Bounds().Dy(); s < (maxH-300)*px {
		t.Fatalf("board %d px", s)
	}
	var rows []Day
	for range 300 {
		rows = append(rows, Day{Label: long, Total: "1h", You: time.Hour})
	}
	if s := decode(t, Time{Title: "Time", Rows: rows}.Draw(), "time-long.png").Bounds().Dy(); s < (maxH-100)*px {
		t.Fatalf("time %d px", s)
	}
	f := newFace("Manrope-Regular", 12)
	if got := f.wrap("supercalifragilisticexpialidocious word", 40, 3); len(got) != 2 || !strings.HasSuffix(got[0], "…") {
		t.Fatal(got)
	}
	if f.pick('\U0010FFFD') != f.faces[0] {
		t.Fatal("a glyph none has: not the first face")
	}
}

// said lays b out as Draw picks and is what it draws, joined.
func said(b Board) string {
	p := &pic{}
	b.layout(p, b.fit())
	return strings.Join(p.said, "\n")
}

// TestBoardFits: a board too tall draws fewer cards a section before it
// leaves sections out; those left out are counted at the bottom.
func TestBoardFits(t *testing.T) {
	sec := func(n int) []Section {
		var out []Section
		for i := range n {
			var cs []Card
			for k := range 10 {
				cs = append(cs, Card{Key: fmt.Sprint("DESK-", i*10+k), Title: "A card"})
			}
			out = append(out, Section{Title: fmt.Sprint("Column ", i), Count: 10, Cards: cs})
		}
		return out
	}
	s := said(Board{Of: "column", Sections: sec(6)}) // 60 cards don't fit, 6 sections of fewer do
	if !strings.Contains(s, "Column 5") || strings.Contains(s, "see the text below") || !strings.Contains(s, "more") {
		t.Fatalf("shrunk: %s", s)
	}
	s = said(Board{Of: "column", Sections: sec(60)})
	if !strings.Contains(s, "Column 0") || strings.Contains(s, "Column 59") || !strings.Contains(s, "more columns,") || !strings.Contains(s, "cards — see the text below") {
		t.Fatalf("cut: %s", s[max(0, len(s)-300):])
	}
	if plural(1, "card") != "card" || plural(2, "card") != "cards" {
		t.Fatal("plural")
	}
}

func TestTime(t *testing.T) {
	blue, purple := rgb(0x0a84ff), rgb(0xbf5af2)
	tm := Time{Title: "Time · This week", Sub: "Mon Dec 7 – Sat Dec 12", You: blue, Claude: purple,
		Tiles: []Tile{{Label: "You", Value: "6h 10m", Color: blue}, {Label: "Claude", Value: "9h 40m", Color: purple}, {Label: "Finished", Value: "7"}}}
	for i, d := range []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat"} {
		tm.Days = append(tm.Days, Day{Label: d, Total: "2h", You: time.Duration(i) * 20 * time.Minute, Claude: time.Duration(6-i) * 25 * time.Minute})
	}
	tm.Rows = []Day{{Label: "Acme", Total: "9h 10m", You: 4 * time.Hour, Claude: 5 * time.Hour}, {Label: "Globex", Total: "6h 40m", You: 2 * time.Hour, Claude: 4 * time.Hour}}
	img := decode(t, tm.Draw(), "time.png")
	if !has(img, blue) || !has(img, purple) {
		t.Fatal("no bars")
	}
}
