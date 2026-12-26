package bin

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// org makes dir/Acme/.desk with a desk.toml and a link inside, and says .desk.
func org(t *testing.T, dir string) string {
	t.Helper()
	d := filepath.Join(dir, "Acme", ".desk")
	if err := os.MkdirAll(filepath.Join(d, "drawings"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "desk.toml"), []byte("token = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("desk.toml", filepath.Join(d, "link")); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestPutRestore(t *testing.T) {
	dir := t.TempDir()
	b := Bin{filepath.Join(dir, "bin")}
	d := org(t, dir)
	it, err := b.Put(KindOrg, "Acme", d)
	if err != nil {
		t.Fatal(err)
	}
	if it.Kind != KindOrg || it.Name != "Acme" || it.From != d || it.ID == "" {
		t.Fatalf("item %+v", it)
	}
	if _, err := os.Stat(d); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("still there: %v", err)
	}
	if fi, err := os.Stat(filepath.Join(b.Dir, it.ID)); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("item folder %v %v", fi, err)
	}
	its, err := b.List()
	if err != nil || len(its) != 1 || its[0].ID != it.ID || !its[0].At.Equal(it.At) {
		t.Fatalf("list %+v %v", its, err)
	}
	back, err := b.Restore(it.ID)
	if err != nil || back.Name != "Acme" {
		t.Fatalf("restore %+v %v", back, err)
	}
	if raw, err := os.ReadFile(filepath.Join(d, "desk.toml")); err != nil || string(raw) != "token = 1\n" {
		t.Fatalf("restored %q %v", raw, err)
	}
	if its, _ := b.List(); len(its) != 0 {
		t.Fatalf("left in the bin: %+v", its)
	}
}

func TestPutMissing(t *testing.T) {
	dir := t.TempDir()
	b := Bin{filepath.Join(dir, "bin")}
	if _, err := b.Put(KindOrg, "Acme", filepath.Join(dir, "none")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("err %v", err)
	}
	if its, _ := b.List(); len(its) != 0 {
		t.Fatalf("items %+v", its)
	}
}

func TestPutBinUnwritable(t *testing.T) {
	dir := t.TempDir()
	d := org(t, dir)
	file := filepath.Join(dir, "file")
	os.WriteFile(file, nil, 0o600)
	if _, err := (Bin{file}).Put(KindOrg, "Acme", d); err == nil {
		t.Fatal("a bin under a file took it")
	}
	if _, err := os.Stat(d); err != nil {
		t.Fatalf("moved anyway: %v", err)
	}
}

func TestPutMetaFails(t *testing.T) {
	dir := t.TempDir()
	b := Bin{filepath.Join(dir, "bin")}
	d := org(t, dir)
	old := newID
	t.Cleanup(func() { newID = old })
	newID = func() string { return "x" }
	os.MkdirAll(filepath.Join(b.Dir, "x", meta), 0o700) // item.json can't be written
	if _, err := b.Put(KindOrg, "Acme", d); err == nil {
		t.Fatal("put without its item.json")
	}
	if _, err := os.Stat(d); err != nil {
		t.Fatalf("moved anyway: %v", err)
	}
}

func TestPutMoveFails(t *testing.T) {
	dir := t.TempDir()
	b := Bin{filepath.Join(dir, "bin")}
	d := org(t, dir)
	old := Rename
	t.Cleanup(func() { Rename = old })
	Rename = func(string, string) error { return os.ErrPermission }
	if _, err := b.Put(KindOrg, "Acme", d); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("err %v", err)
	}
	if ents, _ := os.ReadDir(b.Dir); len(ents) != 0 {
		t.Fatalf("an item was left: %v", ents)
	}
}

func TestPutAcrossDevices(t *testing.T) {
	dir := t.TempDir()
	b := Bin{filepath.Join(dir, "bin")}
	d := org(t, dir)
	old := Rename
	t.Cleanup(func() { Rename = old })
	Rename = func(a, c string) error { return &os.LinkError{Op: "rename", Old: a, New: c, Err: syscall.EXDEV} }
	it, err := b.Put(KindOrg, "Acme", d)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(d); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("not removed after the copy: %v", err)
	}
	data := b.data(it.ID)
	if fi, err := os.Stat(filepath.Join(data, "desk.toml")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("copy %v %v", fi, err)
	}
	if l, err := os.Readlink(filepath.Join(data, "link")); err != nil || l != "desk.toml" {
		t.Fatalf("link %q %v", l, err)
	}
	if fi, err := os.Stat(filepath.Join(data, "drawings")); err != nil || !fi.IsDir() {
		t.Fatalf("folder %v %v", fi, err)
	}
	if _, err := b.Restore(it.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(d, "desk.toml")); err != nil {
		t.Fatalf("restored across: %v", err)
	}
}

func TestCopyFails(t *testing.T) {
	dir := t.TempDir()
	if err := copyAll(filepath.Join(dir, "none"), filepath.Join(dir, "to")); err == nil {
		t.Fatal("copied nothing")
	}
	d := org(t, dir)
	old := Rename
	t.Cleanup(func() { Rename = old })
	Rename = func(a, c string) error { return &os.LinkError{Op: "rename", Old: a, New: c, Err: syscall.EXDEV} }
	to := filepath.Join(dir, "to")
	os.MkdirAll(filepath.Join(to, "drawings"), 0o755)
	os.WriteFile(filepath.Join(to, "link"), nil, 0o600) // the link can't be made over it
	if err := move(d, to); err == nil {
		t.Fatal("moved over a file")
	}
	if _, err := os.Stat(to); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("half a copy left: %v", err)
	}
	if _, err := os.Stat(d); err != nil {
		t.Fatalf("the original went: %v", err)
	}
}

func TestCopyUnreadable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads anything")
	}
	dir := t.TempDir()
	f := filepath.Join(dir, "f")
	os.WriteFile(f, []byte("x"), 0o000)
	if err := copyAll(f, filepath.Join(dir, "to")); err == nil {
		t.Fatal("copied an unreadable file")
	}
}

func TestCrossDevice(t *testing.T) {
	if !crossDevice(&os.LinkError{Err: syscall.EXDEV}) || crossDevice(os.ErrPermission) || crossDevice(syscall.ENOENT) {
		t.Fatal("crossDevice")
	}
}

func TestRestoreTaken(t *testing.T) {
	dir := t.TempDir()
	b := Bin{filepath.Join(dir, "bin")}
	d := org(t, dir)
	it, _ := b.Put(KindOrg, "Acme", d)
	os.MkdirAll(d, 0o755) // a new .desk made meanwhile
	if _, err := b.Restore(it.ID); !errors.Is(err, ErrTaken) {
		t.Fatalf("err %v", err)
	}
	if its, _ := b.List(); len(its) != 1 {
		t.Fatalf("item gone: %+v", its)
	}
}

func TestRestoreParentGone(t *testing.T) {
	dir := t.TempDir()
	b := Bin{filepath.Join(dir, "bin")}
	d := org(t, dir)
	it, _ := b.Put(KindOrg, "Acme", d)
	os.RemoveAll(filepath.Join(dir, "Acme"))
	if _, err := b.Restore(it.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(d, "desk.toml")); err != nil {
		t.Fatalf("restored: %v", err)
	}
}

func TestRestoreFails(t *testing.T) {
	dir := t.TempDir()
	b := Bin{filepath.Join(dir, "bin")}
	d := org(t, dir)
	it, _ := b.Put(KindOrg, "Acme", d)
	os.RemoveAll(filepath.Join(dir, "Acme"))
	os.WriteFile(filepath.Join(dir, "Acme"), nil, 0o600) // its parent is a file now
	if _, err := b.Restore(it.ID); err == nil {
		t.Fatal("restored under a file")
	}
	os.Remove(filepath.Join(dir, "Acme"))
	old := Rename
	t.Cleanup(func() { Rename = old })
	Rename = func(string, string) error { return os.ErrPermission }
	if _, err := b.Restore(it.ID); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("err %v", err)
	}
	if _, err := b.Restore("nope"); err == nil {
		t.Fatal("restored an item that isn't")
	}
}

func TestBadIDs(t *testing.T) {
	b := Bin{t.TempDir()}
	for _, id := range []string{"", ".", "..", "../x", `a\b`} {
		if _, err := b.Get(id); err == nil {
			t.Errorf("Get(%q)", id)
		}
		if err := b.Delete(id); err == nil {
			t.Errorf("Delete(%q)", id)
		}
	}
}

func TestListSkipsBroken(t *testing.T) {
	dir := t.TempDir()
	b := Bin{filepath.Join(dir, "bin")}
	if its, err := b.List(); err != nil || its != nil {
		t.Fatalf("no bin: %+v %v", its, err)
	}
	d := org(t, dir)
	it, _ := b.Put(KindOrg, "Acme", d)
	os.MkdirAll(filepath.Join(b.Dir, "junk"), 0o700)
	os.MkdirAll(filepath.Join(b.Dir, "bad"), 0o700)
	os.WriteFile(filepath.Join(b.Dir, "bad", meta), []byte("{"), 0o600)
	its, err := b.List()
	if err != nil || len(its) != 1 || its[0].ID != it.ID {
		t.Fatalf("list %+v %v", its, err)
	}
	file := filepath.Join(dir, "file")
	os.WriteFile(file, nil, 0o600)
	if _, err := (Bin{file}).List(); err == nil {
		t.Fatal("listed a file")
	}
}

func TestListNewestFirst(t *testing.T) {
	dir := t.TempDir()
	b := Bin{filepath.Join(dir, "bin")}
	now := time.Now().UTC()
	for i, n := range []string{"old", "new", "mid"} {
		os.MkdirAll(filepath.Join(b.Dir, n), 0o700)
		writeMeta(filepath.Join(b.Dir, n), Item{Name: n, At: now.Add(time.Duration([]int{-2, 0, -1}[i]) * time.Hour)})
	}
	its, _ := b.List()
	if len(its) != 3 || its[0].Name != "new" || its[1].Name != "mid" || its[2].Name != "old" || its[0].ID != "new" {
		t.Fatalf("order %+v", its)
	}
}

func TestPurge(t *testing.T) {
	dir := t.TempDir()
	b := Bin{filepath.Join(dir, "bin")}
	now := time.Now().UTC()
	for n, age := range map[string]int{"old": 31, "edge": 30, "new": 29} {
		os.MkdirAll(filepath.Join(b.Dir, n), 0o700)
		writeMeta(filepath.Join(b.Dir, n), Item{Name: n, At: now.AddDate(0, 0, -age)})
	}
	if gone, err := b.Purge(0, now); err != nil || gone != nil {
		t.Fatalf("days 0 purged %+v %v", gone, err)
	}
	gone, err := b.Purge(30, now)
	if err != nil || len(gone) != 2 {
		t.Fatalf("purged %+v %v", gone, err)
	}
	its, _ := b.List()
	if len(its) != 1 || its[0].Name != "new" {
		t.Fatalf("left %+v", its)
	}
	if !Expires(its[0], 30).Equal(its[0].At.AddDate(0, 0, 30)) {
		t.Fatal("Expires")
	}
	if !Expires(its[0], math.MaxInt).After(time.Now()) {
		t.Fatal("too many days wrapped around")
	}
}

func TestPurgeFails(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root deletes anything")
	}
	dir := t.TempDir()
	b := Bin{filepath.Join(dir, "bin")}
	d := org(t, dir)
	it, _ := b.Put(KindOrg, "Acme", d)
	data := b.data(it.ID)
	os.Chmod(data, 0o500) // its files can't go
	t.Cleanup(func() { os.Chmod(data, 0o700) })
	gone, err := b.Purge(1, time.Now().AddDate(0, 0, 2))
	if err == nil || len(gone) != 0 {
		t.Fatalf("purged %+v %v", gone, err)
	}
	if its, _ := b.List(); len(its) != 1 {
		t.Fatalf("what is left isn't listed: %+v", its)
	}
}

func TestDefault(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "/data")
	if got := Default().Dir; got != filepath.Join("/data", "desk", "bin") {
		t.Fatal(got)
	}
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", "/home/me")
	t.Setenv("USERPROFILE", "/home/me") // Windows' HOME
	if got := Default().Dir; got != filepath.Join("/home/me", ".local", "share", "desk", "bin") {
		t.Fatal(got)
	}
}

// exdev makes every rename cross file systems until the test ends.
func exdev(t *testing.T) {
	old := Rename
	t.Cleanup(func() { Rename = old })
	Rename = func(a, c string) error { return &os.LinkError{Op: "rename", Old: a, New: c, Err: syscall.EXDEV} }
}

// TestPutAcrossLeft: across file systems, an original that can't all be
// removed keeps its copy in the bin (ErrLeft): nothing is lost. A read-only
// folder copies, its mode kept.
func TestPutAcrossLeft(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root removes anything")
	}
	dir := t.TempDir()
	b := Bin{filepath.Join(dir, "bin")}
	d := org(t, dir)
	ro := filepath.Join(d, "drawings")
	os.WriteFile(filepath.Join(ro, "a.excalidraw"), []byte("{}"), 0o600)
	os.Chmod(ro, 0o500)
	t.Cleanup(func() { os.Chmod(ro, 0o700) })
	exdev(t)
	it, err := b.Put(KindOrg, "Acme", d)
	if !errors.Is(err, ErrLeft) || it.ID == "" {
		t.Fatalf("%+v %v", it, err)
	}
	cp := filepath.Join(b.data(it.ID), "drawings")
	if raw, err := os.ReadFile(filepath.Join(cp, "a.excalidraw")); err != nil || string(raw) != "{}" {
		t.Fatalf("copy %q %v", raw, err)
	}
	if fi, _ := os.Stat(cp); fi.Mode().Perm() != 0o500 {
		t.Fatalf("mode %v", fi.Mode())
	}
	os.Chmod(cp, 0o700)
	if its, _ := b.List(); len(its) != 1 {
		t.Fatalf("not kept: %+v", its)
	}
	if _, err := b.Restore(it.ID); !errors.Is(err, ErrTaken) {
		t.Fatalf("restored over what is left: %v", err)
	}
}

// TestRestoreAcrossLeft: a restore across file systems whose copy in the bin
// can't all go keeps the item.
func TestRestoreAcrossLeft(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root removes anything")
	}
	dir := t.TempDir()
	b := Bin{filepath.Join(dir, "bin")}
	it, _ := b.Put(KindOrg, "Acme", org(t, dir))
	ro := filepath.Join(b.data(it.ID), "drawings")
	os.WriteFile(filepath.Join(ro, "a"), nil, 0o600)
	os.Chmod(ro, 0o500)
	back := filepath.Join(dir, "Acme", ".desk", "drawings") // the copy keeps its mode
	t.Cleanup(func() { os.Chmod(ro, 0o700); os.Chmod(back, 0o700) })
	exdev(t)
	if _, err := b.Restore(it.ID); !errors.Is(err, ErrLeft) {
		t.Fatalf("err %v", err)
	}
	if _, err := b.Get(it.ID); err != nil {
		t.Fatalf("item gone: %v", err)
	}
}
