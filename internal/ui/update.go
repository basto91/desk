package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lfdominguez/desk/internal/orgs"
	"github.com/lfdominguez/desk/internal/ui/kit"
	"github.com/lfdominguez/desk/internal/update"
)

// onMac gates the update check: macOS's desk.app has nothing else to tell
// it of a new release (the AppImage has AppImageUpdate, the rest their
// package managers). A var tests set.
var onMac = runtime.GOOS == "darwin"

// latestRelease is update.Latest, a var tests replace: never GitHub in tests.
var latestRelease = update.Latest

// updateEvery is how often a running desk asks again.
const updateEvery = 6 * time.Hour

// updateTick is the clock of the checks after the first, a var tests tick.
var updateTick = func() <-chan time.Time { return time.Tick(updateEvery) }

// updateBlinkFor is how long a newly shown chip blinks, every
// updateBlinkEvery, so a new release is noticed; then it stays still.
const (
	updateBlinkFor   = 8 * time.Second
	updateBlinkEvery = 500 * time.Millisecond
)

// updState is the update check: the latest release seen and what the user
// was already told of.
type updState struct {
	rel      update.Release
	newer    bool      // rel is newer than Version
	checking int       // checks under way
	off      bool      // the switch saved off: no chip, automatic answers dropped
	err      string    // Check now's failure; the automatic one stays quiet
	seen     updSeen   // kept across restarts
	blinked  string    // the release the chip blinked for, once a run
	blinkEnd time.Time // when its blinking stops
}

func (s *updState) sig() string {
	return fmt.Sprint(s.rel.Tag, s.newer, s.off, s.checking, s.err, s.seen, s.blinked)
}

// blinkAt is whether a blink ending at end is lit at now, and when it next
// changes (zero once over). It ends unlit.
func blinkAt(now, end time.Time) (lit bool, next time.Time) {
	left := end.Sub(now)
	if left <= 0 {
		return false, time.Time{}
	}
	step := left % updateBlinkEvery
	if step == 0 {
		step = updateBlinkEvery
	}
	return int(left/updateBlinkEvery)%2 == 1, now.Add(step)
}

// updSeen is update.json: the release notified and the one the chip was
// closed for, so neither comes back until another release.
type updSeen struct {
	Notified  string `json:"notified,omitempty"`
	Dismissed string `json:"dismissed,omitempty"`
}

// updFile is update.json, in desk's state folder.
func updFile() string {
	d, err := orgs.XDGDir("XDG_STATE_HOME", filepath.Join(".local", "state"))
	if err != nil {
		d = filepath.Join(".local", "state")
	}
	return filepath.Join(d, "desk", "update.json")
}

// loadSeen is update.json, empty when missing or unreadable.
func loadSeen() (s updSeen) {
	b, _ := os.ReadFile(updFile())
	json.Unmarshal(b, &s)
	return s
}

// save writes s as update.json (0600 in a 0700 folder); a failure only
// means telling again after a restart.
func (s updSeen) save() {
	b, _ := json.Marshal(s)
	if os.MkdirAll(filepath.Dir(updFile()), 0o700) == nil {
		writeAtomic(updFile(), string(b), 0o600)
	}
}

// updateStart is Run's: on macOS, the check now and every updateEvery.
func (u *ui) updateStart() {
	if !onMac {
		return
	}
	u.upd.seen, u.upd.off = loadSeen(), !orgs.UpdateCheck()
	u.updateCheck(false)
	tick := updateTick()
	go func() {
		for range tick {
			u.later(func() { u.updateCheck(false) })
		}
	}()
}

// updateCheck asks GitHub off the UI goroutine. manual is Settings' Check
// now: it asks with the check turned off too, and shows its failure.
func (u *ui) updateCheck(manual bool) {
	if !onMac || !manual && !orgs.UpdateCheck() {
		return
	}
	u.upd.checking++
	if manual {
		u.upd.err = ""
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		rel, err := latestRelease(ctx)
		u.later(func() { u.updateGot(rel, err, manual) })
	}()
}

// updateGot takes a check's answer on the UI goroutine: a newer release is
// notified once, unless Check now found it.
func (u *ui) updateGot(rel update.Release, err error, manual bool) {
	s := &u.upd
	s.checking--
	if s.off && !manual { // asked before the switch was saved off
		return
	}
	if err != nil {
		if manual {
			s.err = err.Error()
		}
		return
	}
	s.err = ""
	s.rel, s.newer = rel, update.Newer(Version, rel.Tag)
	if s.newer && s.seen.Notified != rel.Tag {
		s.seen.Notified = rel.Tag
		s.seen.save()
		if !manual { // Check now's answer is on its own line already
			desktopNotify("desk "+rel.Tag+" is available", "Its release page is a click away on desk's toolbar.")
		}
	}
}

// updateToggled follows Settings' switch once saved: off hides the chip,
// keeping what the last check found for Settings' line; on asks at once
// rather than at the next tick.
func (u *ui) updateToggled(on bool) {
	u.upd.off = !on
	if on {
		u.updateCheck(false)
	}
}

// updateChipShown is whether the toolbar shows the chip.
func (u *ui) updateChipShown() bool {
	return u.upd.newer && !u.upd.off && u.upd.seen.Dismissed != u.upd.rel.Tag
}

// updateChip is the toolbar's word of a newer desk: a click opens its
// release, × closes it until the next one.
func (u *ui) updateChip(gtx layout.Context) layout.Dimensions {
	if !u.updateChipShown() {
		return layout.Dimensions{}
	}
	k, rel := u.k, u.upd.rel // captured: × changes seen while the row is laid out
	// blinks where it is seen, not in a window behind others
	if u.focused && u.upd.blinked != rel.Tag {
		u.upd.blinked, u.upd.blinkEnd = rel.Tag, gtx.Now.Add(updateBlinkFor)
	}
	bg := kit.CPanelCard
	if lit, next := blinkAt(gtx.Now, u.upd.blinkEnd); !next.IsZero() {
		if lit {
			bg = kit.Mix(kit.CPanelCard, kit.CGreen, 0.35)
		}
		gtx.Execute(op.InvalidateCmd{At: next})
	}
	in := layout.Inset{Top: 5, Bottom: 5, Left: 10, Right: 10}
	return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d, clicked := k.Button(gtx, "tbUpdate", bg, kit.CHover, kit.RCtl, in, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(kit.Icon(13, kit.CGreen, kit.IcoDown)),
						layout.Rigid(kit.HGap(6)),
						layout.Rigid(k.Lbl("desk "+rel.Tag+" available", 12, kit.CText, kit.Medium(kit.Sans))))
				})
				if clicked {
					openURL(rel.Page)
				}
				return d
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d, clicked := k.Button(gtx, "tbUpdateX", bg, kit.CHover, kit.RCtl, layout.UniformInset(6), kit.Icon(11, kit.CText3, kit.IcoX))
				if clicked {
					u.upd.seen.Dismissed = rel.Tag
					u.upd.seen.save()
				}
				return d
			}))
	})
}

// updateLine is Settings' word on the running desk and the latest release.
func (u *ui) updateLine() string {
	s := &u.upd
	state := "not checked yet"
	switch {
	case s.checking > 0:
		state = "checking…"
	case s.err != "":
		state = "couldn't check: " + s.err
	case s.newer:
		state = s.rel.Tag + " available"
	case s.rel.Tag != "":
		state = "up to date"
	}
	return "desk " + Version + " · " + state
}

// cfgUpdates is Settings → General's updates, on macOS: the switch, the
// version line and Check now.
func (u *ui) cfgUpdates(gtx layout.Context) layout.Dimensions {
	if !onMac {
		return layout.Dimensions{}
	}
	k, d := u.k, u.cfg
	return layout.Inset{Bottom: 22}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.cfgToggle(gtx, "cfgUpdates", d.langs, "updates", "Check for updates",
					"desk asks GitHub for its latest release at start and every 6 hours, and says on the toolbar when there is a newer one. No account or data of yours goes with it.")
			}),
			layout.Rigid(kit.VGap(8)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, k.Lbl(u.updateLine(), 12, kit.CText2, kit.Sans)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						dim, ok := k.KBtn(gtx, "cfgUpdateCheck", kit.Secondary, "Check now", "")
						if ok {
							d.act = func() { u.updateCheck(true) }
						}
						return dim
					}))
			}))
	})
}
