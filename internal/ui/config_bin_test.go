package ui

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/lfdominguez/desk/internal/bin"
	"github.com/lfdominguez/desk/internal/draw"
	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/orgs"
)

// binSettings is a harness with Settings open on part sub of page o.
func binSettings(t *testing.T, o, sub string) *harness {
	h := newHarness(t)
	h.size = image.Pt(1300, 900)
	h.u.openConfig(o)
	h.u.cfg.set.sub[o] = sub
	h.frame()
	return h
}

// TestRemoveOrg: Remove, pressed twice, moves the organization's .desk to
// the bin, opens the Bin with it listed; Undo puts it back.
func TestRemoveOrg(t *testing.T) {
	h := binSettings(t, "Acme", "remove")
	desk := filepath.Join(h.u.root, "Acme", ".desk")
	os.WriteFile(filepath.Join(desk, "desk.toml"), []byte("org = \"Acme\"\n"), 0o600)
	h.clickButton("cfgRemoveOrg")
	if h.u.cfg.set.binArm != "org:Acme" || !h.has("Click again to remove Acme") {
		t.Fatalf("not armed: %q", h.u.cfg.set.binArm)
	}
	if _, err := os.Stat(desk); err != nil {
		t.Fatal("removed on the first press")
	}
	h.clickButton("cfgRemoveOrg")
	if slices.Contains(h.u.orgList, "Acme") {
		t.Fatalf("still an organization: %v", h.u.orgList)
	}
	if _, err := os.Stat(desk); !os.IsNotExist(err) {
		t.Fatalf(".desk stayed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(h.u.root, "Acme", "api")); err != nil {
		t.Fatal("its folder's own files went")
	}
	if h.u.cfg.org != cfgFolders || h.u.cfg.page() != "bin" || len(h.u.cfg.set.bin) != 1 || h.u.cfg.set.bin[0].Name != "Acme" {
		t.Fatalf("page %s/%s, bin %+v", h.u.cfg.org, h.u.cfg.page(), h.u.cfg.set.bin)
	}
	h.frame()
	if !h.has("Organization Acme") || !strings.Contains(h.u.toast, "moved to the bin") {
		t.Fatalf("toast %q", h.u.toast)
	}
	h.u.runUndo()
	if !slices.Contains(h.u.orgList, "Acme") || h.u.cfg.org != "Acme" {
		t.Fatalf("undo: %v, page %s", h.u.orgList, h.u.cfg.org)
	}
	if raw, _ := os.ReadFile(filepath.Join(desk, "desk.toml")); string(raw) != "org = \"Acme\"\n" {
		t.Fatalf("desk.toml %q", raw)
	}
	if its, _ := desksBin().List(); len(its) != 0 {
		t.Fatalf("left in the bin: %+v", its)
	}
}

// TestRemoveOrgWithCards: an organization with cards, archived ones too,
// can't be removed: the button is off and says why.
func TestRemoveOrgWithCards(t *testing.T) {
	h := binSettings(t, "Acme", "remove")
	h.u.b.Archive = append(h.u.b.Archive, kanban.Card{ID: "a", Org: "Acme"})
	h.u.b.Columns[0].Cards = append(h.u.b.Columns[0].Cards, kanban.Card{ID: "b", Org: "Acme"}, kanban.Card{ID: "c", Org: "Globex"})
	h.u.save() // board changes go through save: the count follows gen
	h.frame()
	if !h.has("Acme has 2 cards on the board or in the archive: delete them first. Its cards need its folder.") {
		t.Fatal("no reason shown")
	}
	if h.hasButton("cfgRemoveOrg") {
		t.Fatal("the button takes presses")
	}
	if _, err := h.u.removeOrg("Acme"); err == nil || !strings.Contains(err.Error(), "2 cards") {
		t.Fatalf("err %v", err)
	}
	if !slices.Contains(orgs.List(h.u.root), "Acme") {
		t.Fatal("removed")
	}
}

// TestRemoveOrgUnsaved: with unsaved changes, Remove is off until they are
// saved or discarded.
func TestRemoveOrgUnsaved(t *testing.T) {
	h := binSettings(t, cfgFolders, "bin")
	h.u.cfg.langs.ed("bin_days").SetText("5")
	h.u.cfgPage("Acme")
	h.u.cfg.set.sub["Acme"] = "remove"
	h.frame()
	if !h.has("Save or discard your changes first.") {
		t.Fatal("no reason shown")
	}
	// a removal made elsewhere (its undo, the Desk agent) keeps the edits
	if h.u.cfgReopen(cfgFolders, "bin", "Acme removed") || h.u.cfg.org != "Acme" || !strings.Contains(h.u.toast, "save or discard") {
		t.Fatalf("page %s, toast %q", h.u.cfg.org, h.u.toast)
	}
}

// TestRemoveOrgEverySubfolder: under a search folder that takes every
// subfolder the organization would stay one: refused, its .desk back.
func TestRemoveOrgEverySubfolder(t *testing.T) {
	h := newHarness(t)
	orgs.SaveFolders([]orgs.Folder{{Path: h.u.root, Depth: 2, All: true}})
	h.u.orgList = orgs.List(h.u.root)
	if _, err := h.u.removeOrg("Acme"); err == nil || !strings.Contains(err.Error(), "every subfolder") {
		t.Fatalf("err %v", err)
	}
	if _, err := os.Stat(filepath.Join(h.u.root, "Acme", ".desk")); err != nil {
		t.Fatal(".desk not back")
	}
	if its, _ := desksBin().List(); len(its) != 0 {
		t.Fatalf("left in the bin: %+v", its)
	}
}

// TestRemoveOrgRefused: a bin that can't take it is a red toast, and
// nothing moves.
func TestRemoveOrgRefused(t *testing.T) {
	h := binSettings(t, "Acme", "remove")
	file := filepath.Join(t.TempDir(), "file")
	os.WriteFile(file, nil, 0o600)
	desksBin = func() bin.Bin { return bin.Bin{Dir: file} }
	h.clickButton("cfgRemoveOrg")
	h.clickButton("cfgRemoveOrg")
	if !h.u.toastBad || h.u.cfg.set.binArm != "" || !slices.Contains(h.u.orgList, "Acme") {
		t.Fatalf("toast %q, armed %q", h.u.toast, h.u.cfg.set.binArm)
	}
}

// TestBinRestore: the Bin's Restore makes a removed organization one again;
// with a new .desk there it says so and keeps the item.
func TestBinRestore(t *testing.T) {
	h := newHarness(t)
	it, err := h.u.removeOrg("Globex")
	if err != nil {
		t.Fatal(err)
	}
	h.size = image.Pt(1300, 900)
	h.u.openConfig(cfgFolders)
	h.u.cfg.set.sub[cfgFolders] = "bin"
	h.frame()
	desk := filepath.Join(h.u.root, "Globex", ".desk")
	os.MkdirAll(desk, 0o755)
	h.clickButton("binRestore" + it.ID)
	if !h.u.toastBad || !strings.Contains(h.u.toast, "has a new .desk") {
		t.Fatalf("toast %q", h.u.toast)
	}
	os.Remove(desk)
	h.clickButton("binRestore" + it.ID)
	if !slices.Contains(h.u.orgList, "Globex") || len(h.u.cfg.set.bin) != 0 || h.u.cfg.page() != "bin" {
		t.Fatalf("orgs %v, bin %+v", h.u.orgList, h.u.cfg.set.bin)
	}
	if !slices.Contains(h.navTitles(), "Globex") || h.u.toast != "Globex restored" {
		t.Fatalf("nav %v, toast %q", h.navTitles(), h.u.toast)
	}
}

// TestBinDelete: Delete arms, Delete for good deletes; the bin empty says so.
func TestBinDelete(t *testing.T) {
	h := newHarness(t)
	src := filepath.Join(t.TempDir(), "notes")
	os.WriteFile(src, []byte("x"), 0o600)
	it, err := desksBin().Put("note", "Notes", src)
	if err != nil {
		t.Fatal(err)
	}
	h.size = image.Pt(1300, 900)
	h.u.openConfig(cfgFolders)
	h.u.cfg.set.sub[cfgFolders] = "bin"
	h.frame()
	if !h.has("note Notes") {
		t.Fatal("item not listed")
	}
	h.clickButton("binDelete" + it.ID)
	if !h.has("Delete for good") {
		t.Fatal("not armed")
	}
	h.clickButton("binDelete" + it.ID)
	if len(h.u.cfg.set.bin) != 0 || !h.has("The bin is empty.") {
		t.Fatalf("bin %+v", h.u.cfg.set.bin)
	}
	if its, _ := desksBin().List(); len(its) != 0 {
		t.Fatalf("on disk %+v", its)
	}
	// a non-organization restores without looking for organizations again
	it, _ = desksBin().Put("note", "Notes", filepath.Join(t.TempDir()))
	if _, err := h.u.restoreBin(it.ID); err != nil {
		t.Fatal(err)
	}
}

// TestBinDeleteFails: a delete refused is a red toast.
func TestBinDeleteFails(t *testing.T) {
	h := binSettings(t, cfgFolders, "bin")
	h.u.cfg.set.binArm = "../x"
	h.u.binDelete("../x")
	if !h.u.toastBad {
		t.Fatalf("toast %q", h.u.toast)
	}
}

// TestBinDays: the Bin's days are saved with Save; a word, or below 0,
// is refused on the Bin; 0 keeps things until deleted.
func TestBinDays(t *testing.T) {
	h := binSettings(t, cfgFolders, "bin")
	if !h.has("Keep removed things for") || h.u.cfg.langs.ed("bin_days").Text() != "30" {
		t.Fatalf("days %q", h.u.cfg.langs.ed("bin_days").Text())
	}
	for _, bad := range []string{"soon", "-1"} {
		h.u.cfg.langs.ed("bin_days").SetText(bad)
		h.u.saveConfig()
		if !strings.Contains(h.u.cfg.err, "whole number of days") || h.u.cfg.page() != "bin" {
			t.Fatalf("%s: err %q", bad, h.u.cfg.err)
		}
		h.u.cfg.err = ""
	}
	h.u.cfg.langs.ed("bin_days").SetText("0")
	h.u.saveConfig()
	if orgs.BinDays() != 0 {
		t.Fatalf("saved %d", orgs.BinDays())
	}
	h.u.openConfig("Acme")
	h.u.cfg.set.sub["Acme"] = "remove"
	h.frame()
	if !h.has("Settings → Bin keeps it until you delete it there") {
		t.Fatal("Remove doesn't say it's kept")
	}
}

// TestPurgeBin: what has been in the bin longer than its days goes, the rest
// stays, and the Bin lists when each will go.
func TestPurgeBin(t *testing.T) {
	h := newHarness(t)
	old, _ := h.u.removeOrg("Globex")
	meta := filepath.Join(desksBin().Dir, old.ID, "item.json")
	old.At = old.At.AddDate(0, 0, -31)
	raw, _ := json.Marshal(old)
	os.WriteFile(meta, raw, 0o600)
	src := filepath.Join(t.TempDir(), "notes")
	os.WriteFile(src, nil, 0o600)
	keep, _ := desksBin().Put("note", "Notes", src)
	stop := make(chan struct{})
	close(stop)
	purgeBin(stop)
	its, _ := desksBin().List()
	if len(its) != 1 || its[0].ID != keep.ID {
		t.Fatalf("left %+v", its)
	}
	h.size = image.Pt(1300, 900)
	h.u.openConfig(cfgFolders)
	h.u.cfg.set.sub[cfgFolders] = "bin"
	h.frame()
	if !h.has(" · deleted for good " + bin.Expires(keep, 30).Local().Format("2 Jan 2006")) {
		t.Fatal("no date")
	}
	if binWhat(bin.KindOrg) != "Organization" || binWhat("note") != "note" {
		t.Fatal("binWhat")
	}
}

// TestRemoveOrgUndoTaken: an Undo that finds a new .desk there says so and
// keeps the item in the bin.
func TestRemoveOrgUndoTaken(t *testing.T) {
	h := binSettings(t, "Globex", "remove")
	h.clickButton("cfgRemoveOrg")
	h.clickButton("cfgRemoveOrg")
	os.MkdirAll(filepath.Join(h.u.root, "Globex", ".desk"), 0o755)
	h.u.runUndo()
	if !h.u.toastBad || !strings.Contains(h.u.toast, "has a new .desk") {
		t.Fatalf("toast %q", h.u.toast)
	}
	if its, _ := desksBin().List(); len(its) != 1 {
		t.Fatalf("bin %+v", its)
	}
}

// TestPurgeBinBrokenSettings: with a settings.toml that doesn't read, the
// purge waits rather than going by 30 days.
func TestPurgeBinBrokenSettings(t *testing.T) {
	h := newHarness(t)
	it, _ := h.u.removeOrg("Globex")
	it.At = it.At.AddDate(0, 0, -400)
	raw, _ := json.Marshal(it)
	os.WriteFile(filepath.Join(desksBin().Dir, it.ID, "item.json"), raw, 0o600)
	os.MkdirAll(filepath.Dir(orgs.SettingsFile()), 0o755)
	os.WriteFile(orgs.SettingsFile(), []byte("[bin\ndays = 0\n"), 0o600)
	stop := make(chan struct{})
	close(stop)
	purgeBin(stop)
	if its, _ := desksBin().List(); len(its) != 1 {
		t.Fatalf("purged on a guess: %+v", its)
	}
}

// TestRemoveOrgLeft: a .desk copied to the bin but not all removed stays in
// the bin, to restore, and says so.
func TestRemoveOrgLeft(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root removes anything")
	}
	h := binSettings(t, "Globex", "remove")
	ro := filepath.Join(h.u.root, "Globex", ".desk", "drawings")
	os.MkdirAll(ro, 0o755)
	os.WriteFile(filepath.Join(ro, "a"), nil, 0o600)
	os.Chmod(ro, 0o500)
	t.Cleanup(func() {
		os.Chmod(ro, 0o700)
		if its, _ := desksBin().List(); len(its) == 1 {
			os.Chmod(filepath.Join(desksBin().Dir, its[0].ID, "data", "drawings"), 0o700)
		}
	})
	old := bin.Rename
	t.Cleanup(func() { bin.Rename = old })
	bin.Rename = func(a, c string) error { return &os.LinkError{Op: "rename", Old: a, New: c, Err: syscall.EXDEV} }
	h.clickButton("cfgRemoveOrg")
	h.clickButton("cfgRemoveOrg")
	if !h.u.toastBad || !strings.Contains(h.u.toast, "some of its .desk is left") {
		t.Fatalf("toast %q", h.u.toast)
	}
	if h.u.cfg.page() != "bin" || len(h.u.cfg.set.bin) != 1 {
		t.Fatalf("page %s, bin %+v", h.u.cfg.page(), h.u.cfg.set.bin)
	}
}

// TestBinRestoreUnsaved: a Restore with unsaved edits lists the bin again
// and says once that the nav waits for them.
func TestBinRestoreUnsaved(t *testing.T) {
	h := newHarness(t)
	it, _ := h.u.removeOrg("Globex")
	h.size = image.Pt(1300, 900)
	h.u.openConfig(cfgFolders)
	h.u.cfg.set.sub[cfgFolders] = "bin"
	h.u.cfg.langs.ed("bin_days").SetText("9")
	h.frame()
	h.clickButton("binRestore" + it.ID)
	if len(h.u.cfg.set.bin) != 0 || h.u.toast != "Globex restored: save or discard your changes to see it in the nav" {
		t.Fatalf("bin %+v, toast %q", h.u.cfg.set.bin, h.u.toast)
	}
	if h.u.cfg.langs.ed("bin_days").Text() != "9" {
		t.Fatal("the edit went")
	}
}

// TestRemoveHead: an organization's header has Remove organization, which
// shows its Remove part; desk's pages and the Remove part don't.
func TestRemoveHead(t *testing.T) {
	h := binSettings(t, "Acme", "accounts")
	h.clickButton("cfgRemoveHead")
	if h.u.cfg.org != "Acme" || h.u.cfg.page() != "remove" {
		t.Fatalf("page %s/%s", h.u.cfg.org, h.u.cfg.page())
	}
	h.frame()
	if h.has("Remove organization") {
		t.Fatal("shown on the Remove part")
	}
	h.u.cfgPage(cfgFolders)
	h.frame()
	if h.has("Remove organization") {
		t.Fatal("shown on desk's pages")
	}
}

// TestRemoveOrgOldToml: with an old desk.toml in its folder, which would
// make it an organization again, nothing moves.
func TestRemoveOrgOldToml(t *testing.T) {
	h := newHarness(t)
	desk := filepath.Join(h.u.root, "Acme", ".desk", "desk.toml")
	os.WriteFile(desk, []byte("# new\n"), 0o600)
	os.WriteFile(filepath.Join(h.u.root, "Acme", "desk.toml"), []byte("# old\n"), 0o600)
	if _, err := h.u.removeOrg("Acme"); err == nil || !strings.Contains(err.Error(), "old desk.toml") {
		t.Fatalf("err %v", err)
	}
	if raw, _ := os.ReadFile(desk); string(raw) != "# new\n" {
		t.Fatalf("desk.toml %q", raw)
	}
	if its, _ := desksBin().List(); len(its) != 0 {
		t.Fatalf("in the bin: %+v", its)
	}
}

// TestRemoveOrgTwice: another folder with an organization of its name: its
// .desk goes back, and when it can't, the user hears it is in the bin.
func TestRemoveOrgTwice(t *testing.T) {
	h := newHarness(t)
	other := t.TempDir()
	os.MkdirAll(filepath.Join(other, "Acme", ".desk"), 0o755)
	orgs.SaveFolders([]orgs.Folder{{Path: h.u.root, Depth: 2}, {Path: other, Depth: 1}})
	h.u.orgList = orgs.List(h.u.root)
	desk := filepath.Join(h.u.root, "Acme", ".desk")
	if _, err := h.u.removeOrg("Acme"); err == nil || !strings.Contains(err.Error(), "rename one") {
		t.Fatalf("err %v", err)
	}
	if _, err := os.Stat(desk); err != nil {
		t.Fatal(".desk not back")
	}
	orgs.List(h.u.root)
	old := bin.Rename
	t.Cleanup(func() { bin.Rename = old })
	bin.Rename = func(a, c string) error {
		if c == desk {
			return os.ErrPermission
		}
		return old(a, c)
	}
	if _, err := h.u.removeOrg("Acme"); err == nil || !strings.Contains(err.Error(), "still in the bin") {
		t.Fatalf("err %v", err)
	}
	if its, _ := desksBin().List(); len(its) != 1 {
		t.Fatalf("bin %+v", its)
	}
}

// TestRemoveOrgDrawing: an open drawing goes to the bin with what was drawn
// last, and is closed, so nothing makes .desk again; one that can't be saved
// stops the removal.
func TestRemoveOrgDrawing(t *testing.T) {
	h := newHarness(t)
	h.u.newDrawing(drawPlace{org: "Globex"})
	keep := h.u.drawOpen()
	h.u.newDrawing(drawPlace{org: "Acme"})
	st := h.u.drawOpen()
	st.ed.Scene.Elements = append(st.ed.Scene.Elements, draw.New("rectangle"))
	st.ed.Gen++
	dir := filepath.Dir(st.path)
	tmp := st.path + ".tmp"
	os.Mkdir(tmp, 0o755) // Save's temp file can't be written
	if _, err := h.u.removeOrg("Acme"); err == nil || !strings.Contains(err.Error(), "isn't saved") || h.u.draws[st.path] == nil {
		t.Fatalf("err %v", err)
	}
	os.Remove(tmp)
	it, err := h.u.removeOrg("Acme")
	if err != nil {
		t.Fatal(err)
	}
	if h.u.draws[st.path] != nil || h.u.draws[keep.path] == nil {
		t.Fatalf("open: %v", h.u.draws)
	}
	h.frame()
	if _, err := os.Stat(dir); err == nil {
		t.Fatal(".desk made again")
	}
	if _, err := h.u.restoreBin(it.ID); err != nil {
		t.Fatal(err)
	}
	if s, err := draw.Load(st.path); err != nil || len(s.Elements) != 1 {
		t.Fatalf("the last change went: %+v %v", s, err)
	}
}

// TestRemoveOrgBroken: an organization whose desk.toml doesn't read can
// still be removed.
func TestRemoveOrgBroken(t *testing.T) {
	h := newHarness(t)
	os.WriteFile(filepath.Join(h.u.root, "Acme", ".desk", "desk.toml"), []byte("[broken\n"), 0o600)
	h.size = image.Pt(1300, 900)
	h.u.openConfig("Acme")
	h.u.cfg.set.sub["Acme"] = "remove"
	h.frame()
	h.clickButton("cfgRemoveOrg")
	h.clickButton("cfgRemoveOrg")
	if slices.Contains(h.u.orgList, "Acme") {
		t.Fatalf("still there: toast %q", h.u.toast)
	}
}

// TestBinUnreadable: a bin that doesn't read says so, not that it's empty.
func TestBinUnreadable(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	os.WriteFile(file, nil, 0o600)
	h := newHarness(t)
	desksBin = func() bin.Bin { return bin.Bin{Dir: file} }
	h.size = image.Pt(1300, 900)
	h.u.openConfig(cfgFolders)
	h.u.cfg.set.sub[cfgFolders] = "bin"
	h.frame()
	if h.has("The bin is empty.") || h.u.cfg.set.binErr == nil {
		t.Fatalf("err %v", h.u.cfg.set.binErr)
	}
}
