package update

import "testing"

// TestNewer: dated tags compare number by number; a dev build never hears
// of one; a nightly compares by its date; a tag of another shape is never newer.
func TestNewer(t *testing.T) {
	for _, c := range []struct {
		cur, tag string
		want     bool
	}{
		{"2026.12.08", "2026.12.20", true},
		{"2026.12.08", "2026.12.08.1", true},
		{"2026.12.08.1", "2026.12.08.2", true},
		{"2026.12.08.2", "2026.12.08.10", true},
		{"2026.12.08", "2027.01.01", true},
		{"2026.12.08", "2026.12.08", false},
		{"2026.12.08.1", "2026.12.08", false},
		{"2026.12.20", "2026.12.08", false},
		{"2026.12.08~git1a2b3c4", "2026.12.08", false},
		{"2026.12.08~git1a2b3c4", "2026.12.08.1", true},
		{"2026.12.08~git1a2b3c4", "2026.12.09", true},
		{"2026.12.09~git1a2b3c4", "2026.12.08", false},
		{"dev", "2026.12.08", false},
		{"dev-1a2b3c4", "2026.12.08", false},
		{"dev-1a2b3c4-dirty", "2099.01.01", false},
		{"", "2026.12.08", false},
		{"2026.12.08", "nightly", false},
		{"2026.12.08", "v2026.12.09", false},
		{"2026.12.08", "2026.12", false},
		{"2026.12.08", "2026.12.09.1.1", false},
		{"2026.12.08", "2026.12.-9", false},
		{"2026.12.08", "", false},
	} {
		if got := Newer(c.cur, c.tag); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.cur, c.tag, got, c.want)
		}
	}
}
