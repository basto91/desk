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
// what else is in it stay. It refuses an organization with cards, and one
// whose search folder takes every subfolder (all), which would stay one.
func (u *ui) removeOrg(org string) (bin.Item, error) {
	if n := u.orgCards(org); n > 0 {
		return bin.Item{}, fmt.Errorf("%s has %d cards: delete them, archived ones too, before removing it", org, n)
	}
	it, err := desksBin().Put(bin.KindOrg, org, filepath.Join(orgs.Dir(u.root, org, ""), orgs.DeskDir))
	if errors.Is(err, bin.ErrLeft) {
		u.reloadConfig() // in the bin, but what is left may keep it an organization: the user sees which
		return it, fmt.Errorf("%s is in the bin, but some of its .desk is left: %w", org, err)
	}
	if err != nil {
		return it, err
	}
	if slices.Contains(orgs.List(u.root), org) {
		desksBin().Restore(it.ID)
		return bin.Item{}, fmt.Errorf("%s stays an organization: its search folder takes every subfolder", org)
	}
	u.reloadConfig()
	return it, nil
}

// restoreBin puts bin item id back where it was; an organization's .desk
// makes it one again.
func (u *ui) restoreBin(id string) (bin.Item, error) {
	it, err := desksBin().Restore(id)
	if errors.Is(err, bin.ErrTaken) {
		return it, fmt.Errorf("%s: %s has a new %s; move it away first", it.Name, u.tilde(filepath.Dir(it.From)), filepath.Base(it.From))
	}
	if err == nil && it.Kind == bin.KindOrg {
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
