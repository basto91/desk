// Package bin is desk's own bin: what desk removes (an organization's .desk
// folder, for now) is moved here instead of deleted, restored from Settings →
// Bin, and deleted for good once it has been here longer than the user keeps
// things (settings.toml's [bin] days). Each item is a folder of its own,
// <Dir>/<id>/, holding item.json and the moved file or folder as data. No GUI.
package bin

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
)

// Item is one thing in the bin.
type Item struct {
	ID   string    `json:"id"`
	Kind string    `json:"kind"` // what it was, for whoever restores it: KindOrg…
	Name string    `json:"name"` // what the user calls it
	From string    `json:"from"` // where it was, and goes back to
	At   time.Time `json:"at"`   // when it was put here
}

// KindOrg is an organization's .desk folder; Name is the organization.
const KindOrg = "org"

// Days is how long an item stays when settings.toml doesn't say.
const Days = 30

// Bin is the bin at Dir.
type Bin struct{ Dir string }

// Default is the bin beside the board: $XDG_DATA_HOME/desk/bin.
func Default() Bin {
	dir := os.Getenv("XDG_DATA_HOME")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".local", "share")
	}
	return Bin{filepath.Join(dir, "desk", "bin")}
}

// ErrTaken is Restore's refusal when something is where the item was.
var ErrTaken = errors.New("something is already there")

// ErrLeft is a move across file systems that copied everything but couldn't
// remove all of the original: the copy is kept (Put's item stays in the bin),
// and what is left of the original stays where it was.
var ErrLeft = errors.New("copied, but not all of the original could be removed")

const meta = "item.json"

// data is where an item's file or folder is kept.
func (b Bin) data(id string) string { return filepath.Join(b.Dir, id, "data") }

// Put moves path, a full one, into the bin as an item of kind named name. A
// path on another file system than the bin is copied there, then removed.
func (b Bin) Put(kind, name, path string) (Item, error) {
	path = filepath.Clean(path)
	if _, err := os.Lstat(path); err != nil {
		return Item{}, err
	}
	it := Item{ID: newID(), Kind: kind, Name: name, From: path, At: time.Now().UTC()}
	dir := filepath.Join(b.Dir, it.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil { // 0700: a desk.toml may hold tokens
		return Item{}, err
	}
	err := writeMeta(dir, it)
	if err == nil {
		err = move(path, b.data(it.ID))
	}
	if errors.Is(err, ErrLeft) {
		return it, err
	}
	if err != nil {
		os.RemoveAll(dir)
		return Item{}, err
	}
	return it, nil
}

// List is what the bin holds, newest first. An item whose item.json doesn't
// read is left out (Purge leaves it too: it isn't desk's to judge).
func (b Bin) List() ([]Item, error) {
	ents, err := os.ReadDir(b.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, e := range ents {
		if it, err := b.Get(e.Name()); err == nil {
			out = append(out, it)
		}
	}
	slices.SortFunc(out, func(x, y Item) int { return y.At.Compare(x.At) })
	return out, nil
}

// Get is the item id.
func (b Bin) Get(id string) (Item, error) {
	if !valid(id) {
		return Item{}, fmt.Errorf("%q: no such item", id)
	}
	raw, err := os.ReadFile(filepath.Join(b.Dir, id, meta))
	if err != nil {
		return Item{}, err
	}
	var it Item
	if err := json.Unmarshal(raw, &it); err != nil {
		return Item{}, err
	}
	it.ID = id
	return it, nil
}

// Restore moves item id back where it was and takes it out of the bin;
// with something there now it refuses (ErrTaken), leaving both alone.
func (b Bin) Restore(id string) (Item, error) {
	it, err := b.Get(id)
	if err != nil {
		return Item{}, err
	}
	if _, err := os.Lstat(it.From); err == nil {
		return it, fmt.Errorf("%s: %w", it.From, ErrTaken)
	}
	if err := os.MkdirAll(filepath.Dir(it.From), 0o755); err != nil {
		return it, err
	}
	if err := move(b.data(id), it.From); err != nil {
		return it, err // ErrLeft too: the item keeps what is left of it
	}
	return it, os.RemoveAll(filepath.Join(b.Dir, id))
}

// Delete deletes item id for good. Its data goes first: when some of it
// can't, item.json still lists what is left, to try again.
func (b Bin) Delete(id string) error {
	if !valid(id) {
		return fmt.Errorf("%q: no such item", id)
	}
	if err := os.RemoveAll(b.data(id)); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(b.Dir, id))
}

// Purge deletes for good the items put here more than days before now
// (days 0 or less: none), and says which.
func (b Bin) Purge(days int, now time.Time) ([]Item, error) {
	if days <= 0 {
		return nil, nil
	}
	its, err := b.List()
	var gone []Item
	for _, it := range its {
		if Expires(it, days).After(now) {
			continue
		}
		if derr := b.Delete(it.ID); derr != nil {
			err = errors.Join(err, derr)
			continue
		}
		gone = append(gone, it)
	}
	return gone, err
}

// maxDays bounds Expires, a century: a number of days past what a date
// holds would wrap around to one long gone.
const maxDays = 36500

// Expires is when it goes for good, kept days days.
func Expires(it Item, days int) time.Time { return it.At.AddDate(0, 0, min(days, maxDays)) }

func writeMeta(dir string, it Item) error {
	raw, _ := json.MarshalIndent(it, "", "  ") // an Item always encodes
	return os.WriteFile(filepath.Join(dir, meta), raw, 0o600)
}

// newID is a fresh item id: when, then random, so a folder listing reads in
// order. A var tests replace.
var newID = func() string {
	r := make([]byte, 4)
	rand.Read(r)
	return time.Now().UTC().Format("20060102T150405") + "-" + hex.EncodeToString(r)
}

// valid says whether id can only name a folder right inside the bin.
func valid(id string) bool {
	return id != "" && id != "." && id != ".." && !strings.ContainsAny(id, `/\`)
}

// move renames from to to; across file systems, a copy then a removal.
func move(from, to string) error {
	err := Rename(from, to)
	if err == nil || !crossDevice(err) {
		return err
	}
	if err := copyAll(from, to); err != nil {
		os.RemoveAll(to)
		return err
	}
	if err := os.RemoveAll(from); err != nil {
		return fmt.Errorf("%w: %v", ErrLeft, err)
	}
	return nil
}

// Rename is os.Rename: a var tests (ui's too) replace to see a move across
// file systems.
var Rename = os.Rename

// crossDevice says whether err is a rename refused for crossing file
// systems: EXDEV, or Windows' ERROR_NOT_SAME_DEVICE (17).
func crossDevice(err error) bool {
	var no syscall.Errno
	return errors.As(err, &no) && (no == syscall.EXDEV || runtime.GOOS == "windows" && no == 17)
}

// copyAll copies from, a file, link or folder, to to, keeping modes. Folders
// are made writable for the copy and get their own mode at the end, so a
// read-only one copies too.
func copyAll(from, to string) error {
	type dir struct {
		path string
		perm fs.FileMode
	}
	var dirs []dir
	err := filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		dst := filepath.Join(to, rel)
		perm := fs.FileMode(0o700)
		if fi, err := d.Info(); err == nil {
			perm = fi.Mode().Perm()
		}
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			t, err := os.Readlink(p)
			if err == nil {
				err = os.Symlink(t, dst)
			}
			return err
		case d.IsDir():
			dirs = append(dirs, dir{dst, perm})
			return os.MkdirAll(dst, 0o700)
		}
		raw, err := os.ReadFile(p)
		if err == nil {
			err = os.WriteFile(dst, raw, perm)
		}
		return err
	})
	for i := len(dirs) - 1; i >= 0 && err == nil; i-- { // the deepest first: a parent's mode last
		err = os.Chmod(dirs[i].path, dirs[i].perm)
	}
	return err
}
