package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"
)

// acmeServers is the picker harness's servers file.
func (h *harness) acmeServers() string {
	b, _ := os.ReadFile(filepath.Join(h.u.root, "Acme", ".desk", "ssh_config"))
	return string(b)
}

// TestPickerNewServer: the picker's last row is New server, named by the
// search; enter in a field saves it to the servers file, back to the picker.
func TestPickerNewServer(t *testing.T) {
	h := pickerHarness(t, 3)
	if rows := h.u.pickRows("Acme", ""); len(rows) != 6 || rows[4].host.Name != "local" || !rows[5].add { // the org's Claude, 3 hosts, this machine, New server
		t.Fatalf("rows %+v", rows)
	}
	h.u.pickQ.SetText("db1")
	h.frame()
	if rows := h.u.pickRows("Acme", "db1"); len(rows) != 1 || !rows[0].add {
		t.Fatalf("no match: %+v", rows)
	}
	h.send(press(key.NameReturn, 0))
	f := h.u.srvForm
	if f == nil || f.was != nil || f.ed[sfName].Text() != "db1" || h.u.pick != "Acme" {
		t.Fatalf("form %+v, picker %q", f, h.u.pick)
	}
	f.ed[sfAddr].SetText("192.0.2.20")
	f.ed[sfGroup].SetText("db")
	f.ed[sfPass].SetText("item")
	h.frame()
	h.send(press(key.NameReturn, 0)) // in the address, focused as the form opened
	if h.u.srvForm != nil || h.u.pick != "Acme" || !strings.Contains(h.u.toast, "Added db1") {
		t.Fatalf("form %v, picker %q, toast %q", h.u.srvForm, h.u.pick, h.u.toast)
	}
	if !strings.Contains(h.acmeServers(), "#@ group db\nHost db1\n    HostName 192.0.2.20\n") || !strings.Contains(h.acmeServers(), "    #@ password item\n") {
		t.Fatalf("file:\n%s", h.acmeServers())
	}
}

// TestPickerNewServerTwoWords: a search of several words names nothing.
func TestPickerNewServerTwoWords(t *testing.T) {
	h := pickerHarness(t, 1)
	h.u.pickQ.SetText("no such")
	h.frame()
	h.send(press(key.NameReturn, 0))
	if f := h.u.srvForm; f == nil || f.ed[sfName].Text() != "" {
		t.Fatalf("form %+v", f)
	}
}

// TestPickerEdit: Ctrl+E on a host opens its lines; Save writes only what
// changed. On the Claude or New server row it does nothing.
func TestPickerEdit(t *testing.T) {
	h := pickerHarness(t, 3)
	h.send(press("E", key.ModShortcut))
	if h.u.srvForm != nil {
		t.Fatal("the org's Claude has nothing to edit")
	}
	h.send(press(key.NameDownArrow, 0), press(key.NameDownArrow, 0))
	h.send(press("E", key.ModShortcut))
	f := h.u.srvForm
	if f == nil || f.was == nil || f.was.Name != "h01" || !f.ed[sfName].ReadOnly || f.ed[sfGroup].Text() != "web" {
		t.Fatalf("form %+v", f)
	}
	f.ed[sfUser].SetText("root")
	f.ed[sfPort].SetText("2222")
	h.clickButton("sfSave")
	if h.u.srvForm != nil || !strings.Contains(h.u.toast, "Saved h01") {
		t.Fatalf("form %v, toast %q", h.u.srvForm, h.u.toast)
	}
	if !strings.Contains(h.acmeServers(), "Host h01\n    User root\n    Port 2222\nHost h02") {
		t.Fatalf("file:\n%s", h.acmeServers())
	}
	h.send(press("E", key.ModShortcut))
	if f := h.u.srvForm; f == nil || f.ed[sfPort].Text() != "2222" {
		t.Fatalf("reopened: %+v", f)
	}
	h.u.srvForm = nil
	h.u.pickSel = 4 // New server
	h.frame()
	h.send(press("E", key.ModShortcut))
	if h.u.srvForm != nil {
		t.Fatal("New server has nothing to edit")
	}
}

// TestPickerEditButton: the selected host's Edit button opens the form;
// saving it unchanged writes nothing; Cancel and esc go back to the picker.
func TestPickerEditButton(t *testing.T) {
	h := pickerHarness(t, 2)
	h.send(press(key.NameDownArrow, 0))
	h.clickButton("pickEdit")
	if f := h.u.srvForm; f == nil || f.was == nil || f.was.Name != "h00" {
		t.Fatalf("form %+v", f)
	}
	before := h.acmeServers()
	h.clickButton("sfSave")
	if h.u.srvForm != nil || h.acmeServers() != before {
		t.Fatalf("unchanged: form %v, file:\n%s", h.u.srvForm, h.acmeServers())
	}
	h.send(press("E", key.ModShortcut))
	h.clickButton("sfCancel")
	if h.u.srvForm != nil || h.u.pick != "Acme" {
		t.Fatalf("cancel: form %v, picker %q", h.u.srvForm, h.u.pick)
	}
	h.send(press("E", key.ModShortcut))
	h.send(press(key.NameEscape, 0))
	if h.u.srvForm != nil || h.u.pick != "Acme" {
		t.Fatalf("esc: form %v, picker %q", h.u.srvForm, h.u.pick)
	}
}

// TestPickerUngroup: emptying the form's group takes the server out of
// every group, before the file's first section.
func TestPickerUngroup(t *testing.T) {
	h := pickerHarness(t, 2)
	h.send(press(key.NameDownArrow, 0), press(key.NameDownArrow, 0))
	h.send(press("E", key.ModShortcut))
	f := h.u.srvForm
	if f == nil || f.was == nil || f.was.Name != "h01" {
		t.Fatalf("form %+v", f)
	}
	f.ed[sfGroup].SetText("")
	h.clickButton("sfSave")
	if h.u.srvForm != nil || !strings.Contains(h.u.toast, "Saved h01") {
		t.Fatalf("form %v, toast %q", h.u.srvForm, h.u.toast)
	}
	if got := h.acmeServers(); !strings.HasPrefix(got, "Host h01\n\n#@ group web\nHost h00\n") {
		t.Fatalf("file:\n%s", got)
	}
}

// TestServerFormErrors: what's wrong shows under the fields and the form
// stays; typing again clears it. A server the file can't give opens nothing.
func TestServerFormErrors(t *testing.T) {
	h := pickerHarness(t, 1)
	h.u.openServerForm("Acme", nil, "", "")
	h.frame()
	f := h.u.srvForm
	for _, c := range []struct{ name, port, want string }{
		{"", "", "name:"},
		{"x", "ssh", "port:"},
		{"x", "70000", "port 70000"},
		{"h00", "", "already a server"},
		{"bad name", "", "letters, digits"},
	} {
		f.ed[sfName].SetText(c.name)
		f.ed[sfPort].SetText(c.port)
		h.u.saveServer()
		if h.u.srvForm != f || !strings.Contains(f.err, c.want) {
			t.Errorf("%q %q: err %q", c.name, c.port, f.err)
		}
	}
	h.frame() // the SetTexts' changes clear it
	h.u.saveServer()
	h.frame() // drawn under the fields
	if f.err == "" {
		t.Fatal("a frame cleared the error")
	}
	h.send(key.EditEvent{Text: "a"})
	if f.err != "" {
		t.Errorf("typing keeps %q", f.err)
	}
	h.u.srvForm = nil
	h.u.editServer("Acme", "gone")
	if h.u.srvForm != nil || !h.u.toastBad {
		t.Fatalf("a missing server: form %v, toast %q", h.u.srvForm, h.u.toast)
	}
}

// TestServerRemove: Remove asks a second press before it takes the server
// out of the file; the toast's undo puts it back. A change to a field
// disarms it.
func TestServerRemove(t *testing.T) {
	h := pickerHarness(t, 3)
	h.send(press(key.NameDownArrow, 0), press(key.NameDownArrow, 0), press("E", key.ModShortcut)) // h01
	if h.u.srvForm == nil {
		t.Fatal("no form")
	}
	h.clickButton("sfRemove")
	if !h.u.srvForm.armed || !strings.Contains(h.acmeServers(), "Host h01") {
		t.Fatalf("first press: armed %v\n%s", h.u.srvForm.armed, h.acmeServers())
	}
	h.u.srvForm.ed[sfDesc].SetText("x")
	h.frame()
	if h.u.srvForm.armed {
		t.Fatal("a change kept it armed")
	}
	h.clickButton("sfRemove")
	h.clickButton("sfRemove")
	if h.u.srvForm != nil || strings.Contains(h.acmeServers(), "Host h01") || !strings.Contains(h.u.toast, "Removed h01") {
		t.Fatalf("second press: form %v, toast %q\n%s", h.u.srvForm != nil, h.u.toast, h.acmeServers())
	}
	h.u.runUndo()
	if !strings.Contains(h.acmeServers(), "Host h01") || !strings.Contains(h.u.toast, "Put h01 back") {
		t.Fatalf("undo: toast %q\n%s", h.u.toast, h.acmeServers())
	}
}

// TestServerRemoveFails: a server gone from the file by the second press
// says so in the form; an undo over a later edit says why it can't.
func TestServerRemoveFails(t *testing.T) {
	h := pickerHarness(t, 3)
	file := filepath.Join(h.u.root, "Acme", ".desk", "ssh_config")
	h.send(press(key.NameDownArrow, 0), press(key.NameDownArrow, 0), press("E", key.ModShortcut)) // h01
	h.clickButton("sfRemove")
	os.WriteFile(file, []byte(strings.Replace(h.acmeServers(), "Host h01\n", "", 1)), 0o644) // removed by hand meanwhile
	h.clickButton("sfRemove")
	if f := h.u.srvForm; f == nil || f.err == "" || f.armed {
		t.Fatalf("form %+v", f)
	}
	h.send(press(key.NameEscape, 0))
	h.send(press(key.NameDownArrow, 0), press("E", key.ModShortcut)) // h02
	if h.u.srvForm == nil || h.u.srvForm.was.Name != "h02" {
		t.Fatalf("no form for h02: %+v", h.u.srvForm)
	}
	h.clickButton("sfRemove")
	h.clickButton("sfRemove")
	os.WriteFile(file, []byte(h.acmeServers()+"Host late\n"), 0o644)
	h.u.runUndo()
	if !h.u.toastBad || !strings.Contains(h.u.toast, "changed since") || strings.Contains(h.acmeServers(), "Host h02") {
		t.Fatalf("undo over an edit: toast %q\n%s", h.u.toast, h.acmeServers())
	}
}
