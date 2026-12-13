package tgpic

import (
	"fmt"
	"strings"
)

// diffRows is how many rows a diff's picture shows at most; past them it
// says how many lines are left.
const diffRows = 60

// diffWraps is how many rows one long line takes at most.
const diffWraps = 3

// Diff is a unified diff (internal/diff's Unified: "@@ -a +b @@" hunks of
// " ", "-" and "+" lines) as a picture titled title: line numbers, removed
// lines on red, added on green, the first diffRows rows and how many lines
// more.
func Diff(title, unified string) []byte {
	type row struct {
		op       byte // ' ', '-', '+', '@'
		old, new int  // 0: none
		text     string
	}
	var rows []row
	add, del := 0, 0
	o, n := 0, 0
	for _, l := range strings.Split(strings.TrimRight(unified, "\n"), "\n") {
		if strings.HasPrefix(l, "@@") {
			fmt.Sscanf(l, "@@ -%d", &o)
			if i := strings.Index(l, " +"); i >= 0 {
				fmt.Sscanf(l[i:], " +%d", &n)
			}
			rows = append(rows, row{op: '@', text: l})
			continue
		}
		if l == "" || strings.HasPrefix(l, "--- ") || strings.HasPrefix(l, "+++ ") {
			continue
		}
		r := row{op: l[0], text: strings.ReplaceAll(l[1:], "\t", "    ")}
		switch r.op {
		case '-':
			r.old, o, del = o, o+1, del+1
		case '+':
			r.new, n, add = n, n+1, add+1
		default:
			r.op, r.old, r.new, o, n = ' ', o, n, o+1, n+1
		}
		rows = append(rows, r)
	}
	return render(func(p *pic) int {
		mono, monoB := newFace("GeistMono-Regular", 12), newFace("GeistMono-Bold", 12)
		small := newFace("Manrope-SemiBold", 13)
		y := p.head(title, "", 0) - 8
		x := 24 + p.text(small, fmt.Sprintf("+%d", add), 24, y+14, cGreen) + 10
		p.text(small, fmt.Sprintf("−%d", del), x, y+14, cRed)
		y += 28
		const lh = 18.0
		cw := mono.width("0")
		num := float64(len(fmt.Sprint(max(o, n)))) * cw
		gx := 24 + 2*num + 24 // where the text starts
		per := max(int((W-24-gx-8)/cw), 10)
		top := y
		p.rect(16, top, W-16, top+8, 8, cColumn) // the frame's rounded top; rows fill below
		p.rect(16, top+4, W-16, top+8, 0, cColumn)
		y += 8
		shown, left := 0, 0
		for i, r := range rows {
			if shown >= diffRows {
				left = len(rows) - i
				break
			}
			bg, ink, mark := cColumn, cText2, " "
			switch r.op {
			case '-':
				bg, ink, mark = mix(cColumn, cRed, 0.16), cText, "−"
			case '+':
				bg, ink, mark = mix(cColumn, cGreen, 0.14), cText, "+"
			case '@':
				bg, ink = cPanel, cAccTxt
			}
			parts := []string{r.text}
			if r.op != '@' {
				parts = chunks(r.text, per, diffWraps)
			}
			h := lh * float64(len(parts))
			p.rect(16, y, W-16, y+h, 0, bg)
			if r.op == '@' {
				p.text(mono, mono.clip(r.text, W-48), 24, y+13, ink)
			} else {
				if r.old > 0 {
					p.text(mono, fmt.Sprintf("%*d", len(fmt.Sprint(max(o, n))), r.old), 24, y+13, cText3)
				}
				if r.new > 0 {
					p.text(mono, fmt.Sprintf("%*d", len(fmt.Sprint(max(o, n))), r.new), 24+num+8, y+13, cText3)
				}
				p.text(monoB, mark, gx-cw-6, y+13, ink)
				for k, s := range parts {
					p.text(mono, s, gx, y+13+lh*float64(k), ink)
				}
			}
			y += h
			shown++
		}
		p.rect(16, y, W-16, y+8, 8, cColumn) // the frame's rounded bottom
		p.rect(16, y, W-16, y+4, 0, cColumn)
		y += 8
		if left > 0 {
			more := 0
			for _, r := range rows[len(rows)-left:] {
				if r.op != '@' {
					more++
				}
			}
			p.text(small, fmt.Sprintf("+ %d more lines", more), 24, y+22, cText3)
			y += 30
		}
		return int(y + 16)
	})
}

// chunks is s cut every n runes, k pieces at most (the last ending in an
// ellipsis when cut short).
func chunks(s string, n, k int) []string {
	r := []rune(s)
	var out []string
	for len(r) > n && len(out) < k-1 {
		out, r = append(out, string(r[:n])), r[n:]
	}
	if len(r) > n {
		r = append(r[:n-1], '…')
	}
	return append(out, string(r))
}
