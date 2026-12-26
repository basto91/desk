// Package update asks GitHub for desk's latest release and says whether it
// is newer than the running one. No GUI: ui decides what to show.
package update

import (
	"slices"
	"strconv"
	"strings"
)

// Newer is whether tag, a release's YYYY.MM.DD[.N], comes after cur, the
// running desk's Version. A dev build (dev-<commit>) has nothing to compare
// with; a nightly (YYYY.MM.DD~git<commit>) counts as its date, so only a
// later release, or a later .N that day, is newer than it.
func Newer(cur, tag string) bool {
	t, ok := parse(tag)
	if !ok {
		return false
	}
	base, _, _ := strings.Cut(cur, "~")
	c, ok := parse(base)
	return ok && slices.Compare(t, c) > 0
}

// parse is v's numbers, the missing .N as 0, or false when v isn't
// YYYY.MM.DD or YYYY.MM.DD.N.
func parse(v string) ([]int, bool) {
	parts := strings.Split(v, ".")
	if len(parts) < 3 || len(parts) > 4 {
		return nil, false
	}
	n := make([]int, 4)
	for i, p := range parts {
		x, err := strconv.Atoi(p)
		if err != nil || x < 0 {
			return nil, false
		}
		n[i] = x
	}
	return n, true
}
