package ui

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/lfdominguez/desk/internal/infra"
	"github.com/lfdominguez/desk/internal/testwait"
)

// emptyHarness shows Acme's servers view with no session open, its servers
// file holding hosts (none: no file at all).
func emptyHarness(t *testing.T, hosts ...string) *harness {
	t.Helper()
	for _, v := range []string{"XDG_STATE_HOME", "XDG_CONFIG_HOME", "XDG_RUNTIME_DIR", "XDG_CACHE_HOME"} {
		t.Setenv(v, t.TempDir()) // never the user's infra session
	}
	h := newHarness(t)
	if len(hosts) > 0 {
		text := "#@ group web\n"
		for _, n := range hosts {
			text += "Host " + n + "\n"
		}
		if err := os.WriteFile(filepath.Join(h.u.root, "Acme", ".desk", "ssh_config"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h.u.infra = infra.New(h.u.root, func() {})
	h.u.infra.OnEmpty(h.u.serversEmpty)
	t.Cleanup(h.u.infra.Close)
	h.u.view = "srv:Acme"
	h.frame()
	h.frame()
	return h
}

// TestServersEmptyList: with nothing open, the servers view is the server
// list, its search with the keyboard; arrows and enter open a server, and
// the list goes, to open anew when it shows again.
func TestServersEmptyList(t *testing.T) {
	h := emptyHarness(t, "web-01", "web-02")
	if h.u.pickInline != "Acme" || h.u.pickNoFile != "" || h.u.pick != "" {
		t.Fatalf("inline %q, no file %q, picker %q", h.u.pickInline, h.u.pickNoFile, h.u.pick)
	}
	if !h.r.Source().Focused(&h.u.pickQ) {
		t.Fatal("the search hasn't the keyboard")
	}
	h.send(press(key.NameDownArrow, 0), press(key.NameDownArrow, 0)) // web-02
	h.send(press(key.NameReturn, 0))
	for end := time.Now().Add(testwait.Long); time.Now().Before(end) && h.u.pickInline != ""; time.Sleep(50 * time.Millisecond) {
		h.frame()
	}
	if h.u.pickInline != "" {
		t.Fatal("the list stayed with a session open")
	}
	if o := h.u.infraOrg("Acme"); o == nil || !o.Groups[0].Hosts[1].Open {
		t.Fatalf("web-02 isn't open: %+v", o)
	}
}

// TestServersEmptyNoFile: an org with no servers file says where New server
// makes it, and Import from Ásbrú opens its settings on Servers; the first
// server saved takes the line away.
func TestServersEmptyNoFile(t *testing.T) {
	h := emptyHarness(t)
	if !strings.HasSuffix(h.u.pickNoFile, filepath.Join("Acme", ".desk", "ssh_config")) {
		t.Fatalf("no file %q", h.u.pickNoFile)
	}
	if rows := h.u.pickRows("Acme", ""); len(rows) != 3 || !rows[2].add { // Claude, this machine, New server
		t.Fatalf("rows %+v", rows)
	}
	h.clickButton("pickAsbru")
	h.frame()
	if h.u.cfg == nil || h.u.cfg.org != "Acme" || h.u.cfg.page() != "servers" {
		t.Fatalf("settings %+v", h.u.cfg)
	}
	h.u.cfg = nil
	h.u.openServerForm("Acme", nil, "db-01", "")
	h.u.srvForm.ed[sfAddr].SetText("192.0.2.20")
	h.u.saveServer()
	if h.u.pickNoFile != "" || h.u.srvForm != nil {
		t.Fatalf("after the first server: no file %q, form %v", h.u.pickNoFile, h.u.srvForm)
	}
}

// TestServersEmptyKeysOnlyFocused: the list's keys wait while its search
// hasn't the keyboard (the Claude panel's composer may have it).
func TestServersEmptyKeysOnlyFocused(t *testing.T) {
	h := emptyHarness(t, "web-01", "web-02")
	h.r.Source().Execute(key.FocusCmd{}) // the keyboard elsewhere
	h.frame()
	h.send(press(key.NameDownArrow, 0))
	if h.u.pickSel != 0 {
		t.Fatalf("an arrow moved it without the keyboard: %d", h.u.pickSel)
	}
}

// TestServersEmptyFormKeys: the form opened from the list in place takes
// esc back to the list, and the board's keys stay off while it is open.
func TestServersEmptyFormKeys(t *testing.T) {
	h := emptyHarness(t, "web-01")
	h.send(press(key.NameDownArrow, 0), press("E", key.ModShortcut))
	if h.u.srvForm == nil {
		t.Fatal("Ctrl+E didn't open web-01")
	}
	h.send(press("N", key.ModShortcut)) // board.new
	if h.u.edit != nil || h.u.srvForm == nil {
		t.Fatalf("a board key over the form: card %v, form %v", h.u.edit != nil, h.u.srvForm != nil)
	}
	h.send(press(key.NameEscape, 0))
	if h.u.srvForm != nil || h.u.pickInline != "Acme" {
		t.Fatalf("esc: form open %v, list %q", h.u.srvForm != nil, h.u.pickInline)
	}
}

// TestServersReloaded: a servers file edited by hand and read again says
// so, or what's wrong in it; the list's no-file note follows the file.
func TestServersReloaded(t *testing.T) {
	h := emptyHarness(t)
	if h.u.pickNoFile == "" {
		t.Fatal("Acme has no servers file yet")
	}
	os.WriteFile(filepath.Join(h.u.root, "Acme", ".desk", "ssh_config"), []byte("Host web1\n"), 0o644)
	h.u.serversReloaded("Acme", nil)
	if h.u.toast != "Reloaded Acme's servers file" || h.u.toastBad || h.u.pickNoFile != "" {
		t.Fatalf("toast %q bad %v, no file %q", h.u.toast, h.u.toastBad, h.u.pickNoFile)
	}
	h.u.serversReloaded("Globex", errors.New("ssh_config line 4: Bad configuration option: bogus"))
	if h.u.toast != "Globex's servers file: ssh_config line 4: Bad configuration option: bogus" || !h.u.toastBad {
		t.Fatalf("toast %q bad %v", h.u.toast, h.u.toastBad)
	}
}

// TestServersOpenFile: Open file in the list opens the servers file in a
// text editor, made first when there's none (the no-file note goes); the
// form's Open file does the same and stays.
func TestServersOpenFile(t *testing.T) {
	h := emptyHarness(t)
	var opened []string
	old := openText
	openText = func(p string) error { opened = append(opened, p); return nil }
	t.Cleanup(func() { openText = old })
	file := filepath.Join(h.u.root, "Acme", ".desk", "ssh_config")
	h.clickButton("pickOpen")
	if len(opened) != 1 || opened[0] != file || h.u.pickNoFile != "" {
		t.Fatalf("opened %v, no file %q", opened, h.u.pickNoFile)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
	h.u.pickQ.SetText("web9")
	h.frame()
	h.send(press(key.NameReturn, 0)) // New server
	if h.u.srvForm == nil {
		t.Fatal("no form")
	}
	h.clickButton("sfOpen")
	if len(opened) != 2 || h.u.srvForm == nil {
		t.Fatalf("form: opened %v, form %v", opened, h.u.srvForm)
	}
}

// TestTextOpener: each desktop's way to open a text file without an
// extension.
func TestTextOpener(t *testing.T) {
	for goos, want := range map[string]string{"darwin": "open -t", "windows": "notepad", "linux": "xdg-open"} {
		if got := strings.Join(textOpener(goos), " "); got != want {
			t.Errorf("%s: %q", goos, got)
		}
	}
}

// TestServersEmptyUnderPicker: with the picker open over it, the list in
// place leaves the rows and their keys to the picker (one step per arrow).
func TestServersEmptyUnderPicker(t *testing.T) {
	h := emptyHarness(t, "web-01", "web-02", "web-03")
	now := time.Now()
	h.u.serversClicked("Acme", now)
	h.u.serversClicked("Acme", now)
	h.frame()
	if h.u.pick != "Acme" || !h.u.pickShown {
		t.Fatalf("picker %q, shown %v", h.u.pick, h.u.pickShown)
	}
	sel := h.u.pickSel
	h.send(press(key.NameDownArrow, 0))
	if h.u.pickSel != sel+1 {
		t.Fatalf("one arrow moved %d → %d", sel, h.u.pickSel)
	}
}

// TestServersOpenFileFails: a servers file that can't be made is a bad
// toast, and nothing opens.
func TestServersOpenFileFails(t *testing.T) {
	h := emptyHarness(t)
	toml := filepath.Join(h.u.root, "Acme", ".desk", "desk.toml")
	if err := os.WriteFile(toml, []byte("[servers]\nfile = \".desk/desk.toml/ssh_config\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var opened []string
	old := openText
	openText = func(p string) error { opened = append(opened, p); return nil }
	t.Cleanup(func() { openText = old })
	h.u.openServersFile("Acme")
	if len(opened) != 0 || !h.u.toastBad || !strings.HasPrefix(h.u.toast, "The servers file: ") {
		t.Fatalf("opened %v, toast %q", opened, h.u.toast)
	}
}

// TestOpenText: openText runs the desktop's opener on the file (here a
// script standing in for it on PATH).
func TestOpenText(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("notepad")
	}
	bin, mark := t.TempDir(), filepath.Join(t.TempDir(), "opened here")
	t.Setenv("DESK_TEST_MARK", mark) // quoted in the script: a temp dir may have spaces
	script := "#!/bin/sh\nfor a; do last=$a; done\necho \"$last\" > \"$DESK_TEST_MARK\"\n"
	for _, n := range []string{"open", "xdg-open"} {
		if err := os.WriteFile(filepath.Join(bin, n), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := openText("/tmp/x/ssh_config"); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(testwait.Long); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if b, _ := os.ReadFile(mark); strings.TrimSpace(string(b)) == "/tmp/x/ssh_config" {
			return
		}
	}
	t.Fatal("not opened")
}

// TestOpenTextFails: an opener that isn't there is said in a toast.
func TestOpenTextFails(t *testing.T) {
	h := emptyHarness(t)
	t.Setenv("PATH", t.TempDir()) // no opener
	h.u.openServersFile("Acme")
	if !h.u.toastBad || !strings.HasPrefix(h.u.toast, "Opening ") {
		t.Fatalf("toast %q", h.u.toast)
	}
}

// TestServersEmptyUnderSettings: Settings over the list in place takes the
// keys and typing; the list's selection and search stay as they were.
func TestServersEmptyUnderSettings(t *testing.T) {
	h := emptyHarness(t, "web-01", "web-02")
	h.u.openConfig("Acme")
	h.frame()
	h.send(press(key.NameDownArrow, 0), key.EditEvent{Text: "w"})
	if h.u.pickSel != 0 || h.u.pickQ.Text() != "" {
		t.Fatalf("under Settings: sel %d, search %q", h.u.pickSel, h.u.pickQ.Text())
	}
}
