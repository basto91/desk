package ui

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/lfdominguez/desk/internal/bin"
	"github.com/lfdominguez/desk/internal/orgs"
)

// desksBin is the bin desk moves what it removes to: beside the board. A var
// tests point at their own folder.
var desksBin = bin.Default

// orgCards is how many cards of org the board has, archived ones too: an
// organization with cards isn't removed, since Adopt would make it one again
// at the next start, and its cards would lose their folder.
func (u *ui) orgCards(org string) (n int) {
	for _, col := range u.b.Columns {
		for _, c := range col.Cards {
			if c.Org == org {
				n++
			}
		}
	}
	for _, c := range u.b.Archive {
		if c.Org == org {
			n++
		}
	}
	return n
}

// removeOrg moves org's .desk folder (its desk.toml, drawings, servers file,
// logs) to desk's bin, so it is no longer an organization; its folder and
// what else is in it stay. It refuses, before moving anything, an
// organization with cards, one that would stay one (orgs.Stays), and one with
// a drawing that can't be saved.
func (u *ui) removeOrg(org string) (bin.Item, error) {
	if n := u.orgCards(org); n > 0 {
		return bin.Item{}, fmt.Errorf("%s has %d cards: delete them, archived ones too, before removing it", org, n)
	}
	if err := orgs.Stays(u.root, org); err != nil {
		return bin.Item{}, err
	}
	desk := filepath.Join(orgs.Dir(u.root, org, ""), orgs.DeskDir)
	if err := u.drawFlush(desk); err != nil {
		return bin.Item{}, err
	}
	it, err := desksBin().Put(bin.KindOrg, org, desk)
	if errors.Is(err, bin.ErrLeft) {
		u.drawDrop(desk)
		u.reloadConfig() // in the bin, but what is left may keep it an organization: the user sees which
		return it, fmt.Errorf("%s is in the bin, but some of its .desk is left: %w", org, err)
	}
	if err != nil {
		return it, err
	}
	if slices.Contains(orgs.List(u.root), org) { // another folder has one of its name
		if _, err := desksBin().Restore(it.ID); err != nil {
			u.drawDrop(desk)
			u.reloadConfig()
			return it, fmt.Errorf("another folder has an organization %s too, and this one's .desk is still in the bin: %w", org, err)
		}
		return bin.Item{}, fmt.Errorf("another folder has an organization %s too: rename one of the two first", org)
	}
	u.drawDrop(desk)
	u.reloadConfig()
	return it, nil
}

// drawFlush saves the open drawings under dir, a text being typed too, so
// they go to the bin as they are.
func (u *ui) drawFlush(dir string) error {
	for p, st := range u.draws {
		if !within(p, dir) {
			continue
		}
		st.ed.EndText()
		st.failed = -1 // one that failed before tries again
		u.drawSave(st)
		if st.ed.Busy() || st.failed == st.ed.Gen {
			return fmt.Errorf("the drawing %s isn't saved: finish it first", drawName(p))
		}
	}
	return nil
}

// drawDrop closes the open drawings under dir, moved away: the next save of
// one would make dir again, in the way of a Restore.
func (u *ui) drawDrop(dir string) {
	for p, st := range u.draws {
		if within(p, dir) {
			st.drawStop()
			delete(u.draws, p)
			delete(u.chats, drawChatKey(p))
		}
	}
	u.drawRead()
}

// restoreBin puts bin item id back where it was; an organization's .desk
// makes it one again.
func (u *ui) restoreBin(id string) (bin.Item, error) {
	it, err := desksBin().Restore(id)
	if errors.Is(err, bin.ErrTaken) {
		return it, fmt.Errorf("%s: %s has a new %s; move it away first", it.Name, u.tilde(filepath.Dir(it.From)), filepath.Base(it.From))
	}
	if it.Kind == bin.KindOrg { // with an error too: it may be back but for its copy in the bin
		u.reloadConfig()
	}
	return it, err
}

// purgeBin deletes for good what has been in the bin longer than settings.toml
// keeps things, at start and then every binEvery; off the UI goroutine.
func purgeBin(stop <-chan struct{}) {
	for {
		if days, err := orgs.BinDaysRead(); err == nil { // a settings.toml that doesn't read: no guess at its days
			desksBin().Purge(days, time.Now())
		}
		select {
		case <-stop:
			return
		case <-time.After(binEvery):
		}
	}
}

const binEvery = time.Hour
