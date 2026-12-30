package ui

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lfdominguez/desk/internal/orgs"
	"github.com/lfdominguez/desk/internal/update"
)

// fakeUpdate makes this a Mac running version cur, GitHub's latest rel (or
// err), and records the notifications and the checks; tick is the 6-hourly
// clock the test ticks.
func fakeUpdate(t *testing.T, cur string, rel update.Release, err error) (notes *[]string, asked *atomic.Int32, tick chan time.Time) {
	notes, asked, tick = new([]string), new(atomic.Int32), make(chan time.Time)
	oldMac, oldVer := onMac, Version
	onMac, Version = true, cur
	latestRelease = func(context.Context) (update.Release, error) { asked.Add(1); return rel, err }
	updateTick = func() <-chan time.Time { return tick }
	desktopNotify = func(title, _ string) { *notes = append(*notes, title) }
	t.Cleanup(func() {
		onMac, Version, latestRelease = oldMac, oldVer, update.Latest
		updateTick = func() <-chan time.Time { return time.Tick(updateEvery) }
	})
	return
}

var rel20 = update.Release{Tag: "2026.12.20", Page: "https://github.com/acme/desk/releases/tag/2026.12.20"}

// TestUpdateNewer: a newer release shows the chip and notifies once, also
// across a restart (a second ui on the same state folder); the tick asks again.
func TestUpdateNewer(t *testing.T) {
	h := newHarness(t)
	state := os.Getenv("XDG_STATE_HOME")
	notes, asked, tick := fakeUpdate(t, "2026.12.08", rel20, nil)
	h.u.updateStart()
	h.pumpUntil("the check", func() bool { return h.u.upd.checking == 0 && asked.Load() == 1 })
	if !h.u.upd.newer || h.u.upd.rel != rel20 || len(*notes) != 1 || (*notes)[0] != "desk 2026.12.20 is available" {
		t.Fatalf("state %+v, notes %v", h.u.upd, *notes)
	}
	tick <- time.Now()
	h.pumpUntil("the second check", func() bool { return asked.Load() == 2 && h.u.upd.checking == 0 })
	if len(*notes) != 1 {
		t.Fatalf("notified again: %v", *notes)
	}
	h2 := newHarness(t) // it quiets desktopNotify: record again
	desktopNotify = func(title, _ string) { *notes = append(*notes, title) }
	t.Setenv("XDG_STATE_HOME", state)
	h2.u.updateStart()
	h2.pumpUntil("the restart's check", func() bool { return asked.Load() == 3 && h2.u.upd.checking == 0 })
	if !h2.u.upd.newer || len(*notes) != 1 {
		t.Fatalf("after a restart: newer %v, notes %v", h2.u.upd.newer, *notes)
	}
}

// TestUpdateSame: the running release, a dev build and a failure show
// nothing and notify nothing; the failure is kept only for Check now.
func TestUpdateSame(t *testing.T) {
	for _, c := range []struct {
		cur string
		err error
	}{{"2026.12.20", nil}, {"dev-1a2b3c4", nil}, {"2026.12.08", errors.New("offline")}} {
		h := newHarness(t)
		notes, _, _ := fakeUpdate(t, c.cur, rel20, c.err)
		h.u.updateStart()
		h.pumpUntil("the check", func() bool { return h.u.upd.checking == 0 })
		if h.u.upd.newer || len(*notes) != 0 || h.u.upd.err != "" {
			t.Errorf("%s %v: %+v, notes %v", c.cur, c.err, h.u.upd, *notes)
		}
	}
}

// TestUpdateOff: check = false asks nothing, not even on the tick; Check
// now asks anyway and shows its failure.
func TestUpdateOff(t *testing.T) {
	h := newHarness(t)
	_, asked, tick := fakeUpdate(t, "2026.12.08", update.Release{}, errors.New("API rate limit exceeded"))
	if err := orgs.SaveUpdateCheck(false); err != nil {
		t.Fatal(err)
	}
	h.u.updateStart()
	tick <- time.Now()
	h.frame()
	if asked.Load() != 0 {
		t.Fatalf("asked %d times with the check off", asked.Load())
	}
	h.u.updateCheck(true)
	h.pumpUntil("Check now", func() bool { return h.u.upd.checking == 0 })
	if asked.Load() != 1 || h.u.upd.err != "API rate limit exceeded" {
		t.Fatalf("asked %d, err %q", asked.Load(), h.u.upd.err)
	}
}

// TestUpdateNotMac: off macOS nothing is asked.
func TestUpdateNotMac(t *testing.T) {
	h := newHarness(t)
	_, asked, _ := fakeUpdate(t, "2026.12.08", rel20, nil)
	onMac = false
	h.u.updateStart()
	h.u.updateCheck(true)
	h.frame()
	if asked.Load() != 0 || h.u.upd.checking != 0 {
		t.Fatalf("asked %d off macOS", asked.Load())
	}
	h.u.openConfig(cfgFolders)
	h.u.cfg.set.sub[cfgFolders] = "general"
	h.frame()
	if _, ok := h.seek("cfgUpdateCheck", image.Rectangle{Max: h.size}, h.frame); ok {
		t.Fatal("General shows Check now off macOS")
	}
}

// TestUpdateFileNoHome: without a state folder or a home, update.json is
// under the working folder's .local/state, as the Telegram session is.
func TestUpdateFileNoHome(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	t.Chdir(t.TempDir())
	if got, want := updFile(), filepath.Join(".local", "state", "desk", "update.json"); got != want {
		t.Fatalf("%q, want %q", got, want)
	}
}

// TestUpdateChip: the chip opens the release's page; its × hides it for
// that release, across a restart, until a newer one.
func TestUpdateChip(t *testing.T) {
	h := newHarness(t)
	fakeUpdate(t, "2026.12.08", rel20, nil)
	var opened []string
	old := openURL
	openURL = func(s string) { opened = append(opened, s) }
	t.Cleanup(func() { openURL = old })
	h.u.updateStart()
	h.pumpUntil("the check", func() bool { return h.u.upd.checking == 0 })
	h.clickButton("tbUpdate")
	if len(opened) != 1 || opened[0] != rel20.Page {
		t.Fatalf("opened %v", opened)
	}
	h.clickButton("tbUpdateX")
	if h.u.upd.seen.Dismissed != "2026.12.20" || loadSeen().Dismissed != "2026.12.20" {
		t.Fatalf("dismissed %+v, file %+v", h.u.upd.seen, loadSeen())
	}
	if h.u.updateChipShown() {
		t.Fatal("the chip is still there")
	}
	h.u.updateGot(update.Release{Tag: "2026.12.21", Page: rel20.Page}, nil, false)
	h.clickButton("tbUpdate") // a newer release brings it back
	if len(opened) != 2 {
		t.Fatalf("opened %v", opened)
	}
}

// TestUpdateSettings: General shows the version, Check now asks and says
// what it found, and the switch saved off turns the check off.
func TestUpdateSettings(t *testing.T) {
	h := newHarness(t)
	notes, asked, _ := fakeUpdate(t, "2026.12.08", rel20, nil)
	h.u.openConfig(cfgFolders)
	h.u.cfg.set.sub[cfgFolders] = "general"
	h.frame()
	h.clickButton("cfgUpdateCheck")
	h.pumpUntil("Check now", func() bool { return asked.Load() == 1 && h.u.upd.checking == 0 })
	if got := h.u.updateLine(); got != "desk 2026.12.08 · 2026.12.20 available" {
		t.Fatalf("line %q", got)
	}
	if len(*notes) != 0 || h.u.upd.seen.Notified != "2026.12.20" {
		t.Fatalf("Check now notified %v, seen %+v", *notes, h.u.upd.seen) // the line says it: no notification, none later either
	}
	h.u.upd.rel, h.u.upd.newer = update.Release{Tag: "2026.12.08"}, false
	if got := h.u.updateLine(); got != "desk 2026.12.08 · up to date" {
		t.Fatalf("line %q", got)
	}
	h.u.upd.checking = 1
	if got := h.u.updateLine(); got != "desk 2026.12.08 · checking…" {
		t.Fatalf("line %q", got)
	}
	h.u.upd.checking, h.u.upd.err = 0, "offline"
	if got := h.u.updateLine(); got != "desk 2026.12.08 · couldn't check: offline" {
		t.Fatalf("line %q", got)
	}
	h.u.upd = updState{}
	if got := h.u.updateLine(); got != "desk 2026.12.08 · not checked yet" {
		t.Fatalf("line %q", got)
	}
	h.frame()
	h.clickButton("cfgUpdates") // the switch (kit.Switch, id cfgUpdates): off
	h.u.saveConfig()            // Settings' Save
	if orgs.UpdateCheck() {
		t.Fatal("saved off, still on")
	}
}

// TestUpdateErrCleared: Check now's failure goes once a later check answers.
func TestUpdateErrCleared(t *testing.T) {
	h := newHarness(t)
	fakeUpdate(t, "2026.12.08", rel20, nil)
	h.u.upd.checking = 2
	h.u.updateGot(update.Release{}, errors.New("offline"), true)
	h.u.updateGot(rel20, nil, false)
	if h.u.upd.err != "" || h.u.updateLine() != "desk 2026.12.08 · 2026.12.20 available" {
		t.Fatalf("err %q, line %q", h.u.upd.err, h.u.updateLine())
	}
}

// TestUpdateToggle: saving the switch off hides the chip at once; on again
// checks at once, not at the next tick; a Save that leaves it alone asks nothing.
func TestUpdateToggle(t *testing.T) {
	h := newHarness(t)
	_, asked, _ := fakeUpdate(t, "2026.12.08", rel20, nil)
	h.u.updateStart()
	h.pumpUntil("the check", func() bool { return h.u.upd.checking == 0 })
	h.u.openConfig(cfgFolders)
	h.u.cfg.set.sub[cfgFolders] = "general"
	h.frame()
	h.clickButton("cfgUpdates")
	h.u.saveConfig()
	if h.u.updateChipShown() || orgs.UpdateCheck() {
		t.Fatalf("off: chip %v, check %v", h.u.updateChipShown(), orgs.UpdateCheck())
	}
	h.u.openConfig(cfgFolders)
	h.u.cfg.set.sub[cfgFolders] = "general"
	h.frame()
	h.clickButton("cfgUpdates")
	h.u.saveConfig()
	h.pumpUntil("the check on again", func() bool { return asked.Load() == 2 && h.u.upd.checking == 0 })
	if !h.u.updateChipShown() {
		t.Fatal("on again: no chip")
	}
	h.u.openConfig(cfgFolders)
	h.u.cfg.set.sub[cfgFolders] = "general"
	h.frame()
	h.u.cfg.langs.ed("card").SetText("Spanish") // another General field
	h.u.saveConfig()
	h.frame()
	if asked.Load() != 2 {
		t.Fatalf("a Save without the switch asked again: %d", asked.Load())
	}
}

// TestUpdateBlinkAt: the blink alternates every updateBlinkEvery, ends
// unlit and asks for no frame once over.
func TestUpdateBlinkAt(t *testing.T) {
	end := time.Unix(1000, 0)
	for _, c := range []struct {
		left time.Duration
		lit  bool
		next time.Duration
	}{
		{updateBlinkEvery + 100*time.Millisecond, true, 100 * time.Millisecond},
		{2 * updateBlinkEvery, false, updateBlinkEvery},
		{updateBlinkEvery - time.Millisecond, false, updateBlinkEvery - time.Millisecond},
	} {
		now := end.Add(-c.left)
		lit, next := blinkAt(now, end)
		if lit != c.lit || next != now.Add(c.next) {
			t.Errorf("%v left: lit %v next %v", c.left, lit, next.Sub(now))
		}
	}
	if lit, next := blinkAt(end, end); lit || !next.IsZero() {
		t.Fatalf("over: lit %v next %v", lit, next)
	}
}

// TestUpdateChipBlinks: the chip starts blinking once it is drawn in the
// focused window, once a release; unfocused it waits.
func TestUpdateChipBlinks(t *testing.T) {
	h := newHarness(t)
	fakeUpdate(t, "2026.12.08", rel20, nil)
	h.u.updateStart()
	h.pumpUntil("the check", func() bool { return h.u.upd.checking == 0 })
	h.frame()
	if h.u.upd.blinked != "" {
		t.Fatal("blinked in a window not looked at")
	}
	h.u.focused = true
	h.frame()
	end := h.u.upd.blinkEnd
	if h.u.upd.blinked != rel20.Tag || !end.After(time.Now()) {
		t.Fatalf("blinked %q until %v", h.u.upd.blinked, end)
	}
	h.frame()
	if h.u.upd.blinkEnd != end {
		t.Fatal("the blink started again")
	}
}

// TestUpdateOffKeepsFound: saved off, the chip goes but Settings' line keeps
// what the last check found; an automatic answer asked before the switch went
// off is dropped, notifying nothing.
func TestUpdateOffKeepsFound(t *testing.T) {
	h := newHarness(t)
	notes, _, _ := fakeUpdate(t, "2026.12.08", rel20, nil)
	h.u.upd.checking = 1
	h.u.updateGot(rel20, nil, false)
	h.u.updateToggled(false)
	if h.u.updateChipShown() || h.u.updateLine() != "desk 2026.12.08 · 2026.12.20 available" {
		t.Fatalf("off: chip %v, line %q", h.u.updateChipShown(), h.u.updateLine())
	}
	h.u.upd = updState{checking: 1}
	h.u.updateToggled(false)
	h.u.updateGot(rel20, nil, false)
	if h.u.upd.newer || len(*notes) != 1 {
		t.Fatalf("a late answer counted: %+v, notes %v", h.u.upd, *notes)
	}
}

// TestUpdateSwitchSavedLast: a Save refused after the switch was read leaves
// it unsaved, so the retry still sees it changed.
func TestUpdateSwitchSavedLast(t *testing.T) {
	h := newHarness(t)
	fakeUpdate(t, "2026.12.08", rel20, nil)
	h.u.openConfig(cfgFolders)
	d := h.u.cfg
	d.langs.on["updates"] = false
	d.phone.ed("redact").SetText("(") // not a regular expression: savePhone refuses
	if h.u.saveFolders(d) || !orgs.UpdateCheck() {
		t.Fatalf("refused Save: ok, or the switch saved anyway (check %v)", orgs.UpdateCheck())
	}
}

// TestUpdateSoulOnGeneral: the updates row doesn't push SOUL onto the Search
// folders page.
func TestUpdateSoulOnGeneral(t *testing.T) {
	h := newHarness(t)
	fakeUpdate(t, "2026.12.08", rel20, nil)
	h.u.openConfig(cfgFolders)
	h.u.cfg.set.sub[cfgFolders] = "folders"
	h.frame()
	if h.has("Who desk's agent is") || !h.has("Search folders") {
		t.Fatal("SOUL on the Search folders page")
	}
}
