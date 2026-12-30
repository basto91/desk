package infra

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// serverswatch.go: an organization's servers file read again when it
// changes on disk (an editor, git, a script), so a hand edit shows without
// Reload. A stat per file per tick; no fsnotify for one poll.

// serversPoll is how often the servers files are looked at.
const serversPoll = 3 * time.Second

// serversTicker is the watch's clock and its stop; tests tick their own.
var serversTicker = func() (<-chan time.Time, func()) {
	t := time.NewTicker(serversPoll)
	return t.C, t.Stop
}

// watchOrg is an organization the watch looks at: its name and folder.
type watchOrg struct{ Name, Dir string }

// stamp is what a stat says of a file; ok false when it isn't there.
type stamp struct {
	mod, size int64
	ok        bool
}

func stampOf(path string) stamp {
	fi, err := os.Stat(path)
	if err != nil {
		return stamp{}
	}
	return stamp{fi.ModTime().UnixNano(), fi.Size(), true}
}

// ownWrites is each servers file as desk last wrote it, so the watch tells
// a hand edit from desk's own (which reloads by itself).
var ownWrites = struct {
	sync.Mutex
	m map[string]stamp
}{m: map[string]stamp{}}

// wroteServers notes that desk just wrote path.
func wroteServers(path string) {
	s := stampOf(path)
	ownWrites.Lock()
	ownWrites.m[path] = s
	ownWrites.Unlock()
}

// serversFiles is what org folder's servers come from: its servers file
// (where it goes, while there is none) and the Includes it reads inside the
// org folder. Not a hosts-cmd's output (dynamicFile's names in the org's
// .desk), which reading the file rewrites; the servers file itself always,
// whatever its name.
func serversFiles(org string) []string {
	f := serversTarget(org)
	if !fileExists(f) {
		return []string{f}
	}
	p := newServerParse(org, false)
	p.read(f, "", 0)
	var out []string
	for _, r := range p.files {
		if r == f || !isDynamic(org, r) {
			out = append(out, r)
		}
	}
	return out
}

// isDynamic is whether path is one of org's hosts-cmd outputs (dynamicFile).
func isDynamic(org, path string) bool {
	base := filepath.Base(path)
	return filepath.Dir(path) == filepath.Dir(dynamicFile(org, "")) &&
		strings.HasPrefix(base, "servers-dynamic") && strings.HasSuffix(base, ".conf")
}

func stamps(orgs []watchOrg) map[watchOrg]map[string]stamp {
	out := map[watchOrg]map[string]stamp{}
	for _, o := range orgs {
		m := map[string]stamp{}
		for _, f := range serversFiles(o.Dir) {
			m[f] = stampOf(f)
		}
		out[o] = m
	}
	return out
}

// mine is whether every file that differs between was and now is as desk
// last wrote it. A file no longer read (desk's write dropped its Include)
// is desk's too while it is on disk as it was.
func mine(was, now map[string]stamp) bool {
	ownWrites.Lock()
	defer ownWrites.Unlock()
	for f, s := range now {
		if s != was[f] && (!s.ok || ownWrites.m[f] != s) {
			return false
		}
	}
	for f, s := range was {
		if _, ok := now[f]; !ok && stampOf(f) != s {
			return false
		}
	}
	return true
}

// watchServers looks at orgs' servers files on each tick until stop closes,
// and calls changed with those edited by hand once the change held still
// for a tick (an editor writes more than once), each organization on its
// own: one that keeps changing doesn't hold another's back. An organization
// new to orgs is only noted.
func watchServers(orgs func() []watchOrg, tick <-chan time.Time, stop <-chan struct{}, changed func([]watchOrg)) {
	last := stamps(orgs())
	pend := map[watchOrg]map[string]stamp{}
	for {
		select {
		case <-stop:
			return
		case <-tick:
		}
		now := stamps(orgs())
		var out []watchOrg
		for o, files := range now {
			was, known := last[o]
			p, pending := pend[o]
			switch {
			case !known:
				last[o] = files
			case pending && maps.Equal(files, p):
				if !maps.Equal(was, files) && !mine(was, files) {
					out = append(out, o)
				}
				last[o] = files
				delete(pend, o)
			case maps.Equal(files, was):
				delete(pend, o)
			default:
				pend[o] = files
			}
		}
		for o := range last {
			if _, ok := now[o]; !ok {
				delete(last, o)
				delete(pend, o)
			}
		}
		slices.SortFunc(out, func(a, b watchOrg) int { return strings.Compare(a.Name, b.Name) })
		if len(out) > 0 {
			changed(out)
		}
	}
}
