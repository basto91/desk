package ui

import (
	"fmt"
	"github.com/lfdominguez/desk/internal/testwait"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/lfdominguez/desk/internal/infra"
)

// TestPickAt: a picker row's list index counts the group headers above it,
// and New server the gap above it.
func TestPickAt(t *testing.T) {
	rows := []pickRow{{}, {group: "web", host: infra.Host{Name: "a"}}, {group: "web", host: infra.Host{Name: "b"}}, {group: "db", host: infra.Host{Name: "c"}}}
	rows = append(rows, pickRow{add: true}) // after a gap
	for i, want := range []int{0, 2, 3, 5, 7} {
		if got := pickAt(rows, i); got != want {
			t.Errorf("row %d: list index %d, want %d", i, got, want)
		}
	}
}

// pickerHarness opens Acme's server picker over a servers file of n hosts
// in group web.
func pickerHarness(t *testing.T, n int) *harness {
	t.Helper()
	for _, v := range []string{"XDG_STATE_HOME", "XDG_CONFIG_HOME", "XDG_RUNTIME_DIR", "XDG_CACHE_HOME"} {
		t.Setenv(v, t.TempDir()) // never the user's infra session
	}
	h := newHarness(t)
	var b strings.Builder
	b.WriteString("#@ group web\n")
	for i := range n {
		fmt.Fprintf(&b, "Host h%02d\n", i)
	}
	os.MkdirAll(filepath.Join(h.u.root, "Acme", ".desk"), 0o755)
	if err := os.WriteFile(filepath.Join(h.u.root, "Acme", ".desk", "ssh_config"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	h.u.infra = infra.New(h.u.root, func() {})
	t.Cleanup(h.u.infra.Close)
	h.frame()
	h.u.pickSel = 5 // a picker opened anew starts at the top
	now := time.Now()
	h.u.serversClicked("Acme", now)
	h.u.serversClicked("Acme", now)
	h.frame()
	if h.u.pick != "Acme" || h.u.pickSel != 0 {
		t.Fatalf("picker %q, sel %d", h.u.pick, h.u.pickSel)
	}
	return h
}

// TestPickerKeys: up and down move the picker's selection within its rows,
// page up and down by a page, and a new search starts it at the top.
func TestPickerKeys(t *testing.T) {
	h := pickerHarness(t, 30)
	h.send(press(key.NameDownArrow, 0), press(key.NameDownArrow, 0))
	if h.u.pickSel != 2 {
		t.Fatalf("down twice: %d", h.u.pickSel)
	}
	h.send(press(key.NameUpArrow, 0), press(key.NameUpArrow, 0), press(key.NameUpArrow, 0))
	if h.u.pickSel != 0 {
		t.Fatalf("up past the top: %d", h.u.pickSel)
	}
	h.send(press(key.NamePageDown, 0))
	if h.u.pickSel != pickPage {
		t.Fatalf("page down: %d", h.u.pickSel)
	}
	h.send(press(key.NamePageUp, 0))
	if h.u.pickSel != 0 {
		t.Fatalf("page up: %d", h.u.pickSel)
	}
	for range 40 {
		h.r.Queue(press(key.NameDownArrow, 0))
	}
	h.frame()
	if h.u.pickSel != 32 { // the org's Claude, 30 hosts, this machine and New server
		t.Fatalf("down past the end: %d", h.u.pickSel)
	}
	h.send(key.Event{Name: key.NameUpArrow, State: key.Release})
	if h.u.pickSel != 32 {
		t.Fatalf("a release moved it: %d", h.u.pickSel)
	}
	h.u.pickQ.SetText("h1")
	h.frame()
	if h.u.pickSel != 0 {
		t.Fatalf("a new search kept the selection: %d", h.u.pickSel)
	}
	h.u.pickSel = 99 // fewer rows than it was at: kept inside them
	h.frame()
	if n := len(h.u.pickRows("Acme", "h1")); h.u.pickSel != n-1 {
		t.Fatalf("sel %d of %d rows", h.u.pickSel, n)
	}
}

// TestPickerReveal: moving down keeps the selected row in the list's view,
// and back at the top shows the first row again.
func TestPickerReveal(t *testing.T) {
	h := pickerHarness(t, 60)
	if h.u.pickList.Position.First != 0 {
		t.Fatalf("opened scrolled: %d", h.u.pickList.Position.First)
	}
	rows := h.u.pickRows("Acme", "")
	for range 50 {
		h.send(press(key.NameDownArrow, 0))
		at, pos := pickAt(rows, h.u.pickSel), h.u.pickList.Position
		if at < pos.First || at >= pos.First+pos.Count {
			t.Fatalf("sel %d (row %d) out of view: rows %d..%d", h.u.pickSel, at, pos.First, pos.First+pos.Count)
		}
	}
	if h.u.pickList.Position.First == 0 {
		t.Fatal("the list didn't scroll")
	}
	first := h.u.pickList.Position.First
	h.send(press(key.NameUpArrow, 0))
	if h.u.pickList.Position.First != first {
		t.Fatal("the list scrolled for a row in view")
	}
	h.send(press(key.NameHome, 0)) // not the picker's: nothing moves
	for h.u.pickSel > 0 {
		h.send(press(key.NameUpArrow, 0))
	}
	if h.u.pickList.Position.First != 0 {
		t.Fatalf("back at the top, the list starts at %d", h.u.pickList.Position.First)
	}
}

// TestPickerEnter: enter opens the selected server, not the first.
func TestPickerEnter(t *testing.T) {
	for _, k := range []key.Name{key.NameReturn, key.NameEnter} {
		h := pickerHarness(t, 3)
		h.send(press(key.NameDownArrow, 0), press(key.NameDownArrow, 0))
		h.send(press(k, 0))
		if h.u.pick != "" || h.u.view != "srv:Acme" {
			t.Fatalf("%s: picker %q, view %q", k, h.u.pick, h.u.view)
		}
		open := func() bool {
			for _, o := range h.u.infra.Tree() {
				for _, g := range o.Groups {
					for _, x := range g.Hosts {
						if x.Open {
							return x.Name == "h01"
						}
					}
				}
			}
			return false
		}
		for end := time.Now().Add(testwait.Long); time.Now().Before(end) && !open(); time.Sleep(50 * time.Millisecond) {
			h.frame()
		}
		if !open() {
			t.Fatalf("%s: h01 isn't the one open", k)
		}
	}
}

// TestPickerPinned: a pinned server comes first, under Pinned, and only
// there; enter on it opens it in its own group.
func TestPickerPinned(t *testing.T) {
	h := pickerHarness(t, 3)
	h.u.infra.TogglePin("Acme", "web", "h02")
	h.frame()
	rows := h.u.pickRows("Acme", "")
	var names []string
	for _, r := range rows {
		names = append(names, r.head()+":"+r.host.Name)
	}
	if got := strings.Join(names, " "); got != ": Pinned:h02 web:h00 web:h01 this machine:local :" {
		t.Fatalf("rows %s", got)
	}
	if rows[1].group != "web" || !rows[1].pin {
		t.Fatalf("pinned row %+v", rows[1])
	}
	if got := pickAt(rows, 2); got != 4 { // Claude, Pinned, h02, web, h00
		t.Fatalf("h00 at %d", got)
	}
	h.send(press(key.NameDownArrow, 0), press(key.NameReturn, 0))
	for end := time.Now().Add(testwait.Long); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		h.frame()
		for _, o := range h.u.infra.Tree() {
			for _, g := range o.Groups {
				for _, x := range g.Hosts {
					if x.Open && x.Name == "h02" && g.Name == "web" {
						return
					}
				}
			}
		}
	}
	t.Fatal("h02 didn't open")
}

// TestPickerPinKey: Ctrl+P pins the selected server, which moves under
// Pinned still selected, and again unpins it.
func TestPickerPinKey(t *testing.T) {
	h := pickerHarness(t, 3)
	h.send(press(key.NameDownArrow, 0), press(key.NameDownArrow, 0)) // h01
	h.send(press("P", key.ModShortcut))
	rows := h.u.pickRows("Acme", "")
	if r := rows[h.u.pickSel]; !r.pin || r.host.Name != "h01" || h.u.pickSel != 1 {
		t.Fatalf("after pin: sel %d %+v", h.u.pickSel, r)
	}
	h.send(press("P", key.ModShortcut))
	rows = h.u.pickRows("Acme", "")
	if r := rows[h.u.pickSel]; r.pin || r.host.Name != "h01" || h.u.pickSel != 2 {
		t.Fatalf("after unpin: sel %d %+v", h.u.pickSel, r)
	}
}

// TestPickerFixed: a server the form can't change (a hosts-cmd's, this
// machine) shows why in place of Edit, and Ctrl+E on it does nothing; Pin
// still works.
func TestPickerFixed(t *testing.T) {
	h := pickerHarness(t, 1)
	dir := filepath.Join(h.u.root, "Acme", ".desk")
	os.WriteFile(filepath.Join(dir, "servers-dynamic.conf"), []byte("Host dyn\n"), 0o600)
	os.WriteFile(filepath.Join(dir, "ssh_config"), []byte("Include servers-dynamic.conf\n#@ group web\nHost h00\n"), 0o600)
	h.u.infra.Reload()
	for end := time.Now().Add(testwait.Long); time.Now().Before(end) && len(h.u.pickRows("Acme", "")) != 5; time.Sleep(10 * time.Millisecond) {
		h.frame()
	}
	full := image.Rectangle{Max: h.size}
	for _, name := range []string{"dyn", "local"} {
		rows := h.u.pickRows("Acme", "")
		h.u.pickSel = slices.IndexFunc(rows, func(r pickRow) bool { return r.host.Name == name })
		h.frame()
		if f := rows[h.u.pickSel].host.Fixed; f == "" {
			t.Fatalf("%s: not fixed", name)
		}
		if _, ok := h.seek("pickEdit", full, h.frame); ok {
			t.Errorf("%s: Edit shown", name)
		}
		if _, ok := h.seek("pickFixed", full, h.frame); !ok {
			t.Errorf("%s: no tag", name)
		}
		h.send(press("E", key.ModShortcut))
		if h.u.srvForm != nil {
			t.Fatalf("%s: Ctrl+E opened the form", name)
		}
	}
	h.u.pickSel = slices.IndexFunc(h.u.pickRows("Acme", ""), func(r pickRow) bool { return r.host.Name == "h00" })
	h.frame()
	if _, ok := h.seek("pickEdit", full, h.frame); !ok {
		t.Error("h00 has Edit")
	}
}

// TestPickerPinButton: the selected host's Pin button pins it, as Ctrl+P.
func TestPickerPinButton(t *testing.T) {
	h := pickerHarness(t, 3)
	h.send(press(key.NameDownArrow, 0), press(key.NameDownArrow, 0)) // h01
	h.clickButton("pickPin")
	rows := h.u.pickRows("Acme", "")
	if r := rows[1]; !r.pin || r.host.Name != "h01" {
		t.Fatalf("after Pin: %+v", r)
	}
}

// TestPickerPinReveals: a server pinned far down the list moves to the top,
// and the list scrolls with it.
func TestPickerPinReveals(t *testing.T) {
	h := pickerHarness(t, 40)
	for range 4 {
		h.send(press(key.NamePageDown, 0))
	}
	if h.u.pickList.Position.First == 0 {
		t.Fatal("the list didn't scroll down")
	}
	h.send(press("P", key.ModShortcut))
	if !h.u.pickRows("Acme", "")[h.u.pickSel].pin {
		t.Fatal("not pinned")
	}
	h.frame()
	if at := pickAt(h.u.pickRows("Acme", ""), h.u.pickSel); h.u.pickList.Position.First > at {
		t.Fatalf("the pinned row %d is above the view at %d", at, h.u.pickList.Position.First)
	}
}
