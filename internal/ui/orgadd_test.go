package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/kanban"
)

// TestAddOrgSidebar: the + beside Organizations opens the palette on the
// folders that aren't organizations; picking one makes it one (its
// desk.toml) and opens its settings.
func TestAddOrgSidebar(t *testing.T) {
	h := newHarness(t)
	os.MkdirAll(filepath.Join(h.u.root, "Initech"), 0o755)
	h.clickButton("sideOrgAdd")
	if h.u.pal == nil || !h.u.pal.adding {
		t.Fatal("+ didn't open Add organization")
	}
	if o := h.palOrder(); !slices.Equal(o, []string{"add:" + filepath.Join(h.u.root, "Initech")}) {
		t.Fatalf("lists %v", o)
	}
	h.palGo("init", "add:"+filepath.Join(h.u.root, "Initech"))
	if !slices.Contains(h.u.orgList, "Initech") || h.u.cfg == nil || h.u.cfg.org != "Initech" {
		t.Fatalf("orgs %v, settings %v", h.u.orgList, h.u.cfg)
	}
	if _, err := os.Stat(filepath.Join(h.u.root, "Initech", ".desk", "desk.toml")); err != nil {
		t.Fatal(err)
	}
}

// TestAddOrgPalette: the palette's Add organization lists the folders; a
// name no folder has is a new organization, its folder made.
func TestAddOrgPalette(t *testing.T) {
	h := newHarness(t)
	h.send(ctrlK)
	h.u.pal.q.SetText("add organization")
	h.frame()
	if o := h.palOrder(); len(o) == 0 || o[0] != "act:orgadd" {
		t.Fatalf("lists %v", o)
	}
	h.send(press(key.NameReturn, 0)) // the palette closes, its Add organization one opens
	h.frame()
	if h.u.pal == nil || !h.u.pal.adding {
		t.Fatal("Add organization didn't open its palette")
	}
	h.palGo("Umbrella", "add:new")
	if !slices.Contains(h.u.orgList, "Umbrella") {
		t.Fatalf("orgs %v", h.u.orgList)
	}
	if _, err := os.Stat(filepath.Join(h.u.root, "Umbrella", ".desk", "desk.toml")); err != nil {
		t.Fatal(err)
	}
	h.u.cfg = nil
	h.u.openAddOrg()
	h.u.pal.q.SetText("Acme") // an organization already: no new one offered
	if o := h.palOrder(); len(o) != 0 {
		t.Fatalf("offers %v", o)
	}
}

// TestAddOrgRefused: a folder outside the search folders is refused with
// a toast, nothing made.
func TestAddOrgRefused(t *testing.T) {
	h := newHarness(t)
	out := filepath.Join(t.TempDir(), "Elsewhere")
	if n := h.u.addOrg(out); n != "" || !h.u.toastBad || !strings.Contains(h.u.toast, "not inside a search folder") {
		t.Fatalf("%q, toast %q", n, h.u.toast)
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatal("made the folder")
	}
}

// TestAdoptOnStart: an organization the board has cards of keeps showing
// after the .desk rule came in: desk gives its folder a .desk at start.
func TestAdoptOnStart(t *testing.T) {
	h := newHarness(t)
	os.MkdirAll(filepath.Join(h.u.root, "Initech"), 0o755)
	os.MkdirAll(filepath.Join(h.u.root, "Umbrella"), 0o755)
	b := kanban.Default()
	b.Add(0, kanban.Card{Title: "old work", Org: "Initech"})
	u := newUI(b, filepath.Join(t.TempDir(), "board.json"))
	if !slices.Contains(u.orgList, "Initech") || slices.Contains(u.orgList, "Umbrella") {
		t.Fatalf("orgs %v", u.orgList)
	}
	if _, err := os.Stat(filepath.Join(h.u.root, "Initech", ".desk")); err != nil {
		t.Fatal(err)
	}
}

// TestDeskOrgAdd: the Desk agent's org_add takes a skipped folder by name
// and refuses one outside the search folders.
func TestDeskOrgAdd(t *testing.T) {
	h := newHarness(t)
	os.MkdirAll(filepath.Join(h.u.root, "Initech"), 0o755)
	if s, err := h.u.deskAddOrg("initech"); err != nil || !strings.HasPrefix(s, "Initech is an organization now") || !slices.Contains(h.u.orgList, "Initech") {
		t.Fatalf("%q %v", s, err)
	}
	if _, err := h.u.deskAddOrg(t.TempDir()); err == nil {
		t.Fatal("added a folder outside")
	}
}

// TestDeskToolsSetup: the Desk agent's wizard lists the wizards, its
// org_add makes a named folder no search folder has yet, and asks first.
func TestDeskToolsSetup(t *testing.T) {
	h := newHarness(t)
	if s, ok := h.tool("desk:", "wizard", `{}`); !ok || !strings.Contains(s, "- ") {
		t.Fatalf("wizards %v %q", ok, s)
	}
	if s, ok := h.tool("desk:", "org_add", `{"path":"Soylent"}`); !ok || !strings.HasPrefix(s, "Soylent is an organization now") {
		t.Fatalf("org_add %v %q", ok, s)
	}
	if _, err := os.Stat(filepath.Join(h.u.root, "Soylent", ".desk", "desk.toml")); err != nil {
		t.Fatal(err)
	}
	if s := h.u.deskAsk(&claude.Request{Tool: "mcp__desk__org_add", Input: json.RawMessage(`{"path":"Vandelay"}`)}); s != "Add the organization Vandelay" {
		t.Fatalf("permission line %q", s)
	}
}
