package infra

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lfdominguez/desk/internal/testwait"
)

// watchRig runs watchServers over orgs with a ticker the test ticks. The
// loop is held between ticks where it reads orgs, before it samples, so a
// write between ticks is seen only by the next one.
type watchRig struct {
	tick    chan time.Time
	at      chan struct{} // the loop reading orgs, about to sample
	changed chan []watchOrg
}

func newWatchRig(t *testing.T, orgs ...watchOrg) *watchRig {
	t.Helper()
	r := &watchRig{tick: make(chan time.Time), at: make(chan struct{}), changed: make(chan []watchOrg, 8)}
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	list := func() []watchOrg {
		select {
		case r.at <- struct{}{}:
		case <-stop:
		}
		return orgs
	}
	go watchServers(list, r.tick, stop, func(o []watchOrg) { r.changed <- o })
	<-r.at                // the start's stamps
	r.tick <- time.Time{} // the first tick, held before it samples
	return r
}

// ticks has n+1 ticks sample and be handled in turn (the held one first),
// and leaves the next one held.
func (r *watchRig) ticks(n int) {
	for range n + 1 {
		<-r.at
		r.tick <- time.Time{} // taken once the one before was handled
	}
}

func (r *watchRig) got(t *testing.T) []string {
	t.Helper()
	var names []string
	for {
		select {
		case o := <-r.changed:
			for _, w := range o {
				names = append(names, w.Name)
			}
		default:
			return names
		}
	}
}

// TestWatchServers: a hand edit is told once it held still for a tick, an
// edit written over several ticks once; desk's own write isn't told.
func TestWatchServers(t *testing.T) {
	org, file := serversOrg(t, someServers)
	r := newWatchRig(t, watchOrg{Name: "Acme", Dir: org})
	r.ticks(3)
	if got := r.got(t); got != nil {
		t.Fatalf("nothing changed: %v", got)
	}
	os.WriteFile(file, []byte(someServers+"Host new1\n"), 0o600)
	r.ticks(0)
	if got := r.got(t); got != nil {
		t.Fatalf("not held still yet: %v", got)
	}
	os.WriteFile(file, []byte(someServers+"Host new1\n    User u\n"), 0o600) // the editor's second write
	r.ticks(0)
	if got := r.got(t); got != nil {
		t.Fatalf("still changing: %v", got)
	}
	r.ticks(1)
	if got := r.got(t); !slices.Equal(got, []string{"Acme"}) {
		t.Fatalf("held still: %v", got)
	}
	r.ticks(3)
	if got := r.got(t); got != nil {
		t.Fatalf("told twice: %v", got)
	}
	if err := writeServers(file, someServers); err != nil {
		t.Fatal(err)
	}
	r.ticks(3)
	if got := r.got(t); got != nil {
		t.Fatalf("desk's own write: %v", got)
	}
}

// TestWatchServersFiles: an Include inside the org folder is watched, a
// hosts-cmd's output isn't (reading the file rewrites it), and a servers
// file made by hand is told.
func TestWatchServersFiles(t *testing.T) {
	org, file := serversOrg(t, "Include extra.conf\nInclude servers-dynamic.conf\n")
	extra := filepath.Join(filepath.Dir(file), "extra.conf")
	dyn := filepath.Join(filepath.Dir(file), "servers-dynamic.conf")
	os.WriteFile(extra, []byte("Host a\n"), 0o600)
	os.WriteFile(dyn, []byte("Host d\n"), 0o600)
	none := filepath.Join(t.TempDir(), "Globex")
	os.MkdirAll(filepath.Join(none, ".desk"), 0o700)
	r := newWatchRig(t, watchOrg{Name: "Acme", Dir: org}, watchOrg{Name: "Globex", Dir: none})
	os.WriteFile(dyn, []byte("Host d\nHost e\n"), 0o600)
	r.ticks(3)
	if got := r.got(t); got != nil {
		t.Fatalf("hosts-cmd's output: %v", got)
	}
	os.WriteFile(extra, []byte("Host a\nHost b\n"), 0o600)
	os.WriteFile(filepath.Join(none, ".desk", "ssh_config"), []byte("Host g\n"), 0o600)
	r.ticks(2)
	if got := r.got(t); !slices.Equal(got, []string{"Acme", "Globex"}) {
		t.Fatalf("include and a new file: %v", got)
	}
}

// TestWatchServersNewOrg: an organization the tree gains is watched from
// then on, not told as a change.
func TestWatchServersNewOrg(t *testing.T) {
	org, file := serversOrg(t, someServers)
	orgs := []watchOrg{}
	tick, changed, stop := make(chan time.Time), make(chan []watchOrg, 8), make(chan struct{})
	defer close(stop)
	list := make(chan []watchOrg, 1)
	list <- orgs
	go watchServers(func() []watchOrg {
		select {
		case orgs = <-list:
		default:
		}
		return orgs
	}, tick, stop, func(o []watchOrg) { changed <- o })
	tick <- time.Time{}
	list <- []watchOrg{{Name: "Acme", Dir: org}}
	for range 4 {
		tick <- time.Time{}
	}
	if len(changed) != 0 {
		t.Fatalf("a new org told: %v", <-changed)
	}
	os.WriteFile(file, []byte(someServers+"Host new1\n"), 0o600)
	for range 3 {
		tick <- time.Time{}
	}
	if len(changed) != 1 {
		t.Fatalf("its edit: %d", len(changed))
	}
}

// TestWorkspaceServersWatch: a hand edit of an org's servers file reloads
// the tree and tells desk, with what's wrong in the file; Close stops it.
func TestWorkspaceServersWatch(t *testing.T) {
	for _, v := range []string{"XDG_STATE_HOME", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(v, t.TempDir())
	}
	tick := make(chan time.Time)
	stopped := make(chan struct{})
	old := serversTicker
	serversTicker = func() (<-chan time.Time, func()) { return tick, func() { close(stopped) } }
	t.Cleanup(func() { serversTicker = old })
	root := t.TempDir()
	file := filepath.Join(root, "Acme", ".desk", serversFile)
	write(t, file, "#@ group g\nHost web1\n")
	write(t, uiPath(), `{"Theme":"`+themeName+`"}`)
	defer func() { dispatch, repaint, guiReplies = nil, nil, false }()
	w := New(root, func() {})
	told := make(chan string, 4)
	w.OnServers(func(org string, err error) {
		e := ""
		if err != nil {
			e = err.Error()
		}
		told <- org + " " + e
	})
	tick <- time.Time{}
	write(t, file, "#@ group g\nHost web1\nHost web2\n    Bogus yes\n")
	for range 3 {
		tick <- time.Time{}
	}
	select {
	case got := <-told:
		if !strings.HasPrefix(got, "Acme ") || !strings.Contains(got, serversFile+" line 4: Bad configuration option: bogus") || strings.Contains(got, root) {
			t.Errorf("told %q", got)
		}
	case <-time.After(testwait.Long):
		t.Fatal("not told")
	}
	for end := time.Now().Add(testwait.Long); time.Now().Before(end) && len(w.Tree()[0].Groups[0].Hosts) != 2; time.Sleep(10 * time.Millisecond) {
	} // told from the loop, before its snapshot
	if hs := w.Tree()[0].Groups[0].Hosts; len(hs) != 2 {
		t.Errorf("tree not reloaded: %+v", hs)
	}
	write(t, file, "#@ group g\nHost web1\n    Port 2222\n")
	for range 3 {
		tick <- time.Time{}
	}
	select {
	case got := <-told:
		if got != "Acme " {
			t.Errorf("a good file told %q", got)
		}
	case <-time.After(testwait.Long):
		t.Fatal("not told again")
	}
	w.Close()
	select {
	case <-stopped:
	case <-time.After(testwait.Long):
		t.Fatal("the watch kept going after Close")
	}
}

// TestServersErrRunsNothing: checking a servers file runs none of its
// Match exec commands.
func TestServersErrRunsNothing(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "ran")
	org, _ := serversOrg(t, "Match exec \"touch "+mark+"\"\n    User x\nHost a\n")
	if err := serversErr(org); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("the check ran Match exec")
	}
	if err := serversErr(filepath.Join(t.TempDir(), "Empty")); err != nil {
		t.Errorf("no servers file: %v", err)
	}
}

// TestWatchServersMine: desk's own write is its alone while no file it
// read before went missing (an Include its write dropped).
func TestWatchServersMine(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	os.WriteFile(a, []byte("Host a\n"), 0o600)
	os.WriteFile(b, []byte("Host b\n"), 0o600)
	was := map[string]stamp{a: stampOf(a), b: stampOf(b)}
	os.WriteFile(a, []byte("Host a\nHost c\n"), 0o600)
	wroteServers(a)
	if !mine(was, map[string]stamp{a: stampOf(a), b: stampOf(b)}) {
		t.Error("desk's own write")
	}
	if !mine(was, map[string]stamp{a: stampOf(a)}) {
		t.Error("an Include desk's write dropped, the file as it was")
	}
	os.Remove(b)
	if mine(was, map[string]stamp{a: stampOf(a)}) {
		t.Error("an Include dropped and its file deleted")
	}
}

// TestWatchServersEachOrg: an organization whose edit held still is told
// while another's file keeps changing.
func TestWatchServersEachOrg(t *testing.T) {
	acme, af := serversOrg(t, someServers)
	globex := filepath.Join(t.TempDir(), "Globex")
	gf := filepath.Join(globex, ".desk", "ssh_config")
	os.MkdirAll(filepath.Dir(gf), 0o700)
	os.WriteFile(gf, []byte("Host g\n"), 0o600)
	r := newWatchRig(t, watchOrg{Name: "Acme", Dir: acme}, watchOrg{Name: "Globex", Dir: globex})
	os.WriteFile(af, []byte(someServers+"Host new1\n"), 0o600)
	for i := range 3 {
		os.WriteFile(gf, []byte("Host g\n"+strings.Repeat("Host x\n", i+1)), 0o600)
		r.ticks(0)
	}
	if got := r.got(t); !slices.Equal(got, []string{"Acme"}) {
		t.Fatalf("Acme held still while Globex changed: %v", got)
	}
}

// TestWatchServersDynamicName: a servers file named like a hosts-cmd's
// output, set in desk.toml, is still watched.
func TestWatchServersDynamicName(t *testing.T) {
	org, _ := serversOrg(t, "")
	file := filepath.Join(org, "infra", "servers-dynamic-manual.conf")
	os.MkdirAll(filepath.Dir(file), 0o700)
	os.WriteFile(file, []byte("Host a\n"), 0o600)
	os.WriteFile(filepath.Join(org, ".desk", "desk.toml"), []byte("[servers]\nfile = \"infra/servers-dynamic-manual.conf\"\n"), 0o600)
	if got := serversFiles(org); !slices.Equal(got, []string{file}) {
		t.Fatalf("watched %v", got)
	}
}
