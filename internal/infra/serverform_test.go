package infra

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestServerFields: a server's own lines, the first of each keyword as ssh
// reads them, its group, desc and vault password; not the file's defaults.
func TestServerFields(t *testing.T) {
	org, _ := serversOrg(t, someServers+"\nHost pw\n    Port 2222\n    #@ password \"pw root\" secret\n    #@ desc \"a b\"\n")
	a, err := ServerFields(org, "web1")
	want := ServerArgs{Name: "web1", HostName: "192.0.2.10", User: "deploy", IdentityFile: "~/.ssh/old", Group: "eu/web", Desc: "the proxy"}
	if err != nil || !reflect.DeepEqual(a, want) {
		t.Errorf("web1: %+v %v", a, err)
	}
	a, err = ServerFields(org, "pw")
	if err != nil || a.Port != 2222 || a.Desc != "a b" || a.Options["#@ password"] != `"pw root" secret` || a.Group != "db" {
		t.Errorf("pw: %+v %v", a, err)
	}
	if _, err := ServerFields(org, "nope"); err == nil {
		t.Error("a server that isn't there")
	}
	if _, err := ServerFields(filepath.Join(t.TempDir(), "Empty"), "web1"); err == nil {
		t.Error("an org without a servers file")
	}
}

// TestServerFieldsRefused: a hosts-cmd's server and one named by a pattern
// have no block the form can change.
func TestServerFieldsRefused(t *testing.T) {
	org, file := serversOrg(t, "Host web-*\n    User x\n")
	os.WriteFile(filepath.Join(filepath.Dir(file), "servers-dynamic.conf"), []byte("Host dyn\n    HostName 192.0.2.9\n"), 0o600)
	os.WriteFile(file, []byte("Include servers-dynamic.conf\nHost web-*\n    User x\nHost a\n"), 0o600)
	if _, err := ServerFields(org, "dyn"); err == nil || !strings.Contains(err.Error(), "hosts-cmd") {
		t.Errorf("dynamic: %v", err)
	}
	os.WriteFile(file, []byte("#@ group g\nHost *.example.com web\n    User x\n"), 0o600)
	if a, err := ServerFields(org, "web"); err != nil || a.User != "x" {
		t.Errorf("a name beside a pattern: %+v %v", a, err)
	}
	os.WriteFile(file, []byte("Host \"q\"\n    User x\n"), 0o600)
	if _, err := ServerFields(org, "q"); err == nil || !strings.Contains(err.Error(), "by hand") {
		t.Errorf("a quoted Host line: %v", err)
	}
}

// TestServerDiff: only what changed goes to edit_server; an emptied field
// removes its keyword; the same form changes nothing.
func TestServerDiff(t *testing.T) {
	was := ServerArgs{Name: "web1", HostName: "192.0.2.10", User: "deploy", Port: 22, IdentityFile: "k", Group: "eu/web", Desc: "d",
		Options: map[string]string{"#@ password": "item"}}
	if d := ServerDiff(was, was); !reflect.DeepEqual(d, ServerArgs{Name: "web1"}) {
		t.Errorf("same: %+v", d)
	}
	now := ServerArgs{Name: "web1", HostName: "192.0.2.11", Port: 2222, IdentityFile: "k", Group: "db", Desc: "d"}
	want := ServerArgs{Name: "web1", HostName: "192.0.2.11", Port: 2222, Group: "db", Options: map[string]string{"User": "", "#@ password": ""}}
	if d := ServerDiff(was, now); !reflect.DeepEqual(d, want) {
		t.Errorf("changed: %+v", d)
	}
	now = ServerArgs{Name: "web1", HostName: "192.0.2.10", User: "deploy", Group: "eu/web", Options: map[string]string{"#@ password": "other"}}
	want = ServerArgs{Name: "web1", User: "", IdentityFile: "", Options: map[string]string{"Port": "", "IdentityFile": "", "#@ desc": "", "#@ password": "other"}}
	if d := ServerDiff(was, now); !reflect.DeepEqual(d, want) {
		t.Errorf("emptied: %+v", d)
	}
	if d := ServerDiff(ServerArgs{Name: "a"}, ServerArgs{Name: "a", User: "u", Desc: "x"}); d.User != "u" || d.Desc != "x" || d.Options != nil {
		t.Errorf("set: %+v", d)
	}
	if d := ServerDiff(ServerArgs{Name: "a"}, ServerArgs{Name: "a", Options: map[string]string{"#@ password": "item"}}); !reflect.DeepEqual(d.Options, map[string]string{"#@ password": "item"}) {
		t.Errorf("a password alone: %+v", d)
	}
	if d := ServerDiff(was, ServerArgs{Name: "web1", HostName: "192.0.2.10", User: "deploy", Port: 22, IdentityFile: "k", Desc: "d",
		Options: map[string]string{"#@ password": "item"}}); !reflect.DeepEqual(d, ServerArgs{Name: "web1", Ungroup: true}) {
		t.Errorf("out of its group: %+v", d)
	}
}

// TestServerSave: the form's add and edit write the file, the edit only
// what changed (its second key stays).
func TestServerSave(t *testing.T) {
	org, file := serversOrg(t, someServers)
	if _, err := ServerSave(org, "add_server", ServerArgs{Name: "db2", HostName: "192.0.2.21", Group: "db"}); err != nil {
		t.Fatal(err)
	}
	was, _ := ServerFields(org, "web1")
	now := was
	now.User, now.Desc = "root", ""
	if _, err := ServerSave(org, "edit_server", ServerDiff(was, now)); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(file)
	for _, s := range []string{"Host web1\n    HostName 192.0.2.10\n    User root\n    IdentityFile ~/.ssh/old\n    IdentityFile ~/.ssh/older\n\nHost web2",
		"Host db1\n    HostName 192.0.2.20\n\nHost db2\n    HostName 192.0.2.21\n"} {
		if !strings.Contains(string(b), s) {
			t.Errorf("want %q in:\n%s", s, b)
		}
	}
	if _, err := ServerSave(org, "add_server", ServerArgs{Name: "db2"}); err == nil {
		t.Error("added twice")
	}
}

// TestServerRemove: Remove takes the server's block out; Undo writes the
// file back as it was, unless it changed since, then it says so.
func TestServerRemove(t *testing.T) {
	org, file := serversOrg(t, someServers)
	before, _ := os.ReadFile(file)
	r, err := ServerRemove(org, "web1")
	if err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(file)
	if strings.Contains(string(after), "Host web1") || r.Path != file || r.Old != string(before) || r.Next != string(after) {
		t.Fatalf("removed: %v\n%s", r.Path, after)
	}
	if err := r.Undo(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file); string(b) != string(before) {
		t.Fatalf("undone:\n%s", b)
	}
	r, _ = ServerRemove(org, "web1")
	os.WriteFile(file, []byte(r.Next+"\nHost late\n"), 0o600) // edited meanwhile
	if err := r.Undo(); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("undo over an edit: %v", err)
	}
	if b, _ := os.ReadFile(file); !strings.Contains(string(b), "Host late") {
		t.Fatal("the edit was lost")
	}
	if _, err := ServerRemove(org, "nope"); err == nil {
		t.Fatal("a server that isn't there")
	}
}

// TestServersOpen: a servers file there is given as it is; none is made
// first (0600, a comment saying what it is), as desk's own write.
func TestServersOpen(t *testing.T) {
	org, file := serversOrg(t, someServers)
	if p, err := ServersOpen(org); err != nil || p != file || readFile(t, file) != someServers {
		t.Fatalf("there: %q %v", p, err)
	}
	org, file = serversOrg(t, "")
	p, err := ServersOpen(org)
	if err != nil || p != file || !strings.HasPrefix(readFile(t, file), "# ") {
		t.Fatalf("made: %q %v %q", p, err, readFile(t, file))
	}
	if fi, _ := os.Stat(file); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
	ownWrites.Lock()
	s := ownWrites.m[file]
	ownWrites.Unlock()
	if s != stampOf(file) {
		t.Error("not noted as desk's own write")
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, _ := os.ReadFile(p)
	return string(b)
}

// TestServerRemoveFails: a servers file desk can't write keeps the server
// and says why; an undo with the file gone says so.
func TestServerRemoveFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes a read-only file")
	}
	org, file := serversOrg(t, someServers)
	os.Chmod(file, 0o400)
	if _, err := ServerRemove(org, "web1"); err == nil || !strings.Contains(readFile(t, file), "Host web1") {
		t.Fatalf("a read-only file: %v", err)
	}
	os.Chmod(file, 0o600)
	r, err := ServerRemove(org, "web1")
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(file)
	if err := r.Undo(); err == nil {
		t.Fatal("undo with no file")
	}
}
