package links

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/orgs"
)

// v3proj is the fake project's API path on a GitLab of API v3.
const v3proj = "/api/v3/projects/grp%2Fapp"

// fakeV3 is a GitLab older than 9.0: no /api/v4, /api/v3 answers the
// user. routes take "path?query" before routed's keys; sent records each
// call but the version probes as "METHOD path?query body".
func fakeV3(t *testing.T, routes map[string]string) (*httptest.Server, orgs.Config, *[]string) {
	routes["/api/v3/user"] = `{"id":7}`
	var mu sync.Mutex
	var sent []string
	h := routed(routes)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		at := r.URL.EscapedPath()
		if r.URL.RawQuery != "" {
			at += "?" + r.URL.RawQuery
		}
		if !strings.HasSuffix(at, "/user") {
			b, _ := io.ReadAll(r.Body)
			mu.Lock()
			sent = append(sent, strings.TrimSpace(r.Method+" "+at+" "+string(b)))
			mu.Unlock()
		}
		if body, ok := routes[at]; ok && r.Method == "GET" {
			io.WriteString(w, body)
			return
		}
		h.ServeHTTP(w, r)
	}))
	glVersions.Delete(srv.URL) // an earlier fake on this port, a v4, left its answer
	t.Cleanup(func() { srv.Close(); glVersions.Delete(srv.URL) })
	return srv, orgs.Config{GitLab: []orgs.GitLab{{URL: srv.URL, Secret: tokT}}}, &sent
}

// TestGLV3Probe: /api/v4 missing and /api/v3 there (or refusing the token)
// is v3, kept for the host; a v4, or neither, is v4; a probe that fails
// isn't kept.
func TestGLV3Probe(t *testing.T) {
	a := func(*http.Request) {}
	for name, c := range map[string]struct {
		routes map[string]string
		v3     bool
	}{
		"v4":            {map[string]string{"/api/v4/user": `{}`}, false},
		"v4 refusing":   {map[string]string{"/api/v4/user": "!401"}, false},
		"v3":            {map[string]string{"/api/v3/user": `{}`}, true},
		"v3 refusing":   {map[string]string{"/api/v3/user": "!401"}, true},
		"v3 forbidding": {map[string]string{"/api/v3/user": "!403"}, true},
		"neither":       {map[string]string{}, false},
	} {
		srv := fake(t, c.routes)
		glVersions.Delete(srv.URL)
		t.Cleanup(func() { glVersions.Delete(srv.URL) })
		if got := glV3(ctx, srv.URL, a); got != c.v3 {
			t.Errorf("%s: v3 %v", name, got)
		}
		if v, ok := glVersions.Load(srv.URL); !ok || v.(bool) != c.v3 {
			t.Errorf("%s: kept %v %v", name, v, ok)
		}
	}
	for name, routes := range map[string]map[string]string{
		"v4 broken":  {"/api/v4/user": "!502"},
		"v4 limited": {"/api/v4/user": "!429"},
		"v3 broken":  {"/api/v3/user": "!500"},
		"v3 limited": {"/api/v3/user": "!429"},
	} {
		srv := fake(t, routes)
		glVersions.Delete(srv.URL)
		if glV3(ctx, srv.URL, a) {
			t.Errorf("%s: v3", name)
		}
		if _, ok := glVersions.Load(srv.URL); ok {
			t.Errorf("%s: kept, not asked again", name)
		}
	}
	if glV3(ctx, "https://gitlab.com", func(*http.Request) { t.Error("gitlab.com asked") }) {
		t.Error("gitlab.com: v3")
	}
	gone := dead()
	if glV3(ctx, gone, a) {
		t.Error("nothing answering: v3")
	}
	if _, ok := glVersions.Load(gone); ok {
		t.Error("a failed probe kept")
	}
	if glV3(ctx, "http://bad host", a) {
		t.Error("a bad URL: v3")
	}
}

// TestGLV3ProbeV3Fails: /api/v4 missing, then /api/v3 not answering is
// not kept either.
func TestGLV3ProbeV3Fails(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v3") {
			srv.CloseClientConnections() // drops this very request
			return
		}
		w.WriteHeader(404)
	}))
	defer srv.Close()
	if glV3(ctx, srv.URL, func(*http.Request) {}) {
		t.Error("v3 unanswered: v3")
	}
	if _, ok := glVersions.Load(srv.URL); ok {
		t.Error("a failed probe kept")
	}
}

// TestGLDash: an older GitLab's URL gets the "-" a newer one has; one with
// it, or no project before the word, stays.
func TestGLDash(t *testing.T) {
	for in, want := range map[string]string{
		"grp/app/merge_requests/3":      "grp/app/-/merge_requests/3",
		"grp/sub/app/issues/5":          "grp/sub/app/-/issues/5",
		"grp/app/commit/abc":            "grp/app/-/commit/abc",
		"grp/app/-/issues/5":            "grp/app/-/issues/5",
		"app/issues/5":                  "app/issues/5",
		"grp/app/issues":                "grp/app/issues",
		"grp/app/tree/main":             "grp/app/tree/main",
		"grp/issues/app/merge_requests": "grp/issues/app/merge_requests",
		"grp/issues/app/issues/3":       "grp/issues/app/-/issues/3",
	} {
		if got := strings.Join(glDash(strings.Split(in, "/")), "/"); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
	if glWeb("https://git.example.com/grp/app/issues/5") != "grp/app" || glWeb("https://git.example.com/grp/app/-/issues/5") != "grp/app" {
		t.Error("an issue's project")
	}
	if glWeb("https://git.example.com/grp") != "" || glWeb("%zz") != "" {
		t.Error("no project: one given")
	}
}

// TestParseGitLabOld: an older GitLab's links, without "-", read as its
// merge requests, issues and commits; on a host no account names they
// stay plain links.
func TestParseGitLabOld(t *testing.T) {
	cfg := orgs.Config{GitLab: []orgs.GitLab{{URL: "https://git.example.com"}}}
	for in, want := range map[string][2]string{
		"https://git.example.com/grp/app/merge_requests/3":  {KindGitLabMR, "MR !3"},
		"https://git.example.com/grp/app/issues/5":          {KindGitLabIssue, "#5"},
		"https://git.example.com/grp/app/commit/0123abcdef": {KindGitLabCommit, "commit 0123abc"},
		"https://other.example.com/grp/app/issues/5":        {KindURL, "other.example.com/grp/app/issues/5"},
	} {
		if l, ok := Parse(in, cfg); !ok || l.Kind != want[0] || l.Ref != want[1] || l.URL != in {
			t.Errorf("%s: %+v", in, l)
		}
	}
}

// TestGitLabV3MR: a merge request on API v3 is found by its iid, read
// (merge_status, no changes count), checked (work_in_progress a draft),
// commented, approved, merged without squash, its diff from /changes;
// line comments and squash are refused.
func TestGitLabV3MR(t *testing.T) {
	srv, cfg, sent := fakeV3(t, map[string]string{
		v3proj + "/merge_requests?iid=3": `[{"id":103}]`,
		v3proj + "/merge_requests?iid=4": `[{"id":104}]`,
		v3proj + "/merge_requests?iid=9": `[]`,
		v3proj + "/merge_requests/103": `{"title":"Fix login","state":"opened","source_branch":"fix","target_branch":"main",` +
			`"merge_status":"can_be_merged","author":{"username":"ana"},"description":"Body"}`,
		v3proj + "/merge_requests/104":                   `{"state":"opened","work_in_progress":true}`,
		v3proj + "/merge_requests/103/changes":           `{"changes":[{"old_path":"a.go","new_path":"a.go","diff":"@@ -1 +1 @@\n-x\n+y\n"}]}`,
		"POST " + v3proj + "/merge_requests/103/notes":   `{}`,
		"POST " + v3proj + "/merge_requests/103/approve": `{}`,
		"PUT " + v3proj + "/merge_requests/103/merge":    `{"state":"merged"}`,
	})
	mr, _ := Parse(srv.URL+"/grp/app/merge_requests/3", cfg)
	if mr.Kind != KindGitLabMR {
		t.Fatalf("parsed %+v", mr)
	}
	got, err := ReadPR(ctx, mr, cfg)
	if err != nil || !strings.Contains(got, "fix → main, ? files, merge: can_be_merged") || !strings.Contains(got, "by ana: Fix login") {
		t.Errorf("read %q %v", got, err)
	}
	draft, _ := Parse(srv.URL+"/grp/app/merge_requests/4", cfg)
	if state, _, err := Check(ctx, draft, cfg); state != "draft" || err != nil {
		t.Errorf("work in progress: %q %v", state, err)
	}
	if d, err := Diff(ctx, mr, "", cfg); err != nil || !strings.Contains(d, "a.go") {
		t.Errorf("diff %q %v", d, err)
	}
	if err := Comment(ctx, mr, "Looks fine", cfg); err != nil {
		t.Error(err)
	}
	if err := Review(ctx, mr, "approve", "", nil, cfg); err != nil {
		t.Error(err)
	}
	if err := Review(ctx, mr, "comment", "", []LineNote{{Path: "a.go", Line: 1, Body: "y?"}}, cfg); err == nil || !strings.Contains(err.Error(), "no comments on lines") {
		t.Errorf("line notes: %v", err)
	}
	if _, err := Merge(ctx, mr, "squash", cfg); err == nil || !strings.Contains(err.Error(), "doesn't squash") {
		t.Errorf("squash: %v", err)
	}
	if said, err := Merge(ctx, mr, "", cfg); said != "MR !3 merged" || err != nil {
		t.Errorf("merge %q %v", said, err)
	}
	gone, _ := Parse(srv.URL+"/grp/app/merge_requests/9", cfg)
	if _, err := ReadPR(ctx, gone, cfg); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("a missing MR: %v", err)
	}
	for _, want := range []string{
		`POST ` + v3proj + `/merge_requests/103/notes {"body":"Looks fine"}`,
		`PUT ` + v3proj + `/merge_requests/103/merge {}`,
	} {
		if !slices.Contains(*sent, want) {
			t.Errorf("not sent: %s\n%s", want, strings.Join(*sent, "\n"))
		}
	}
}

// TestGitLabV3MRFails: the iid lookup failing fails each use.
func TestGitLabV3MRFails(t *testing.T) {
	srv, cfg, _ := fakeV3(t, map[string]string{})
	mr, _ := Parse(srv.URL+"/grp/app/merge_requests/3", cfg)
	if _, _, err := Check(ctx, mr, cfg); err == nil {
		t.Error("check: no error")
	}
	if _, err := ReadPR(ctx, mr, cfg); err == nil {
		t.Error("read: no error")
	}
	if _, err := CI(ctx, mr, cfg); err == nil {
		t.Error("ci: no error")
	}
}

// TestGitLabV3Diff: /changes failing fails the diff.
func TestGitLabV3Diff(t *testing.T) {
	srv, cfg, _ := fakeV3(t, map[string]string{v3proj + "/merge_requests?iid=3": `[{"id":103}]`})
	mr, _ := Parse(srv.URL+"/grp/app/merge_requests/3", cfg)
	if _, err := Diff(ctx, mr, "", cfg); err == nil {
		t.Error("no changes: no error")
	}
}

// TestGitLabV3OpenPR: the new merge request's link from its iid when API
// v3 gives no web_url, as the older URL.
func TestGitLabV3OpenPR(t *testing.T) {
	srv, cfg, _ := fakeV3(t, map[string]string{"POST " + v3proj + "/merge_requests": `{"iid":12}`})
	l, err := OpenPR(ctx, cfg, srv.URL+"/grp/app.git", "fix", "main", "Fix", "Body")
	if err != nil || l.Kind != KindGitLabMR || l.Ref != "MR !12" || l.URL != srv.URL+"/grp/app/merge_requests/12" {
		t.Errorf("%+v %v", l, err)
	}
}

// TestGitLabV3Issue: an issue on API v3 by its iid: reopened is open, its
// one assignee, moved, edited, commented.
func TestGitLabV3Issue(t *testing.T) {
	srv, cfg, sent := fakeV3(t, map[string]string{
		v3proj + "/issues?iid=5":               `[{"id":205}]`,
		v3proj + "/issues/205":                 `{"state":"reopened","title":"Crash","description":"Steps","labels":["bug"],"assignee":{"username":"ana"}}`,
		"PUT " + v3proj + "/issues/205":        `{}`,
		v3proj + "/issues/205/notes":           `[{"author":{"username":"bo"},"body":"Seen it","created_at":"2026-12-01T10:00:00Z"}]`,
		"POST " + v3proj + "/issues/205/notes": `{}`,
	})
	is, _ := Parse(srv.URL+"/grp/app/issues/5", cfg)
	if state, _, err := Check(ctx, is, cfg); state != "open" || err != nil {
		t.Errorf("check %q %v", state, err)
	}
	if got, err := Read(ctx, is, cfg); err != nil || !strings.Contains(got, "Assigned to: ana") || !strings.Contains(got, "bo, 2026-12-01: Seen it") {
		t.Errorf("read %q %v", got, err)
	}
	if got, err := Describe(ctx, is, cfg); err != nil || !strings.Contains(got, "grp/app #5 (open, labels bug): Crash") {
		t.Errorf("describe %q %v", got, err)
	}
	if now, _, err := Move(ctx, is, "closed", cfg); now != "closed" || err != nil {
		t.Errorf("move %q %v", now, err)
	}
	if err := Edit(ctx, is, Fields{Title: "Crash on start"}, cfg); err != nil {
		t.Error(err)
	}
	if err := Comment(ctx, is, "On it", cfg); err != nil {
		t.Error(err)
	}
	for _, want := range []string{
		`PUT ` + v3proj + `/issues/205 {"state_event":"close"}`,
		`PUT ` + v3proj + `/issues/205 {"title":"Crash on start"}`,
		`POST ` + v3proj + `/issues/205/notes {"body":"On it"}`,
	} {
		if !slices.Contains(*sent, want) {
			t.Errorf("not sent: %s\n%s", want, strings.Join(*sent, "\n"))
		}
	}
	gone, _ := Parse(srv.URL+"/grp/app/issues/6", cfg)
	if _, _, err := Check(ctx, gone, cfg); err == nil {
		t.Error("a missing issue: no error")
	}
}

// TestGitLabV3CI: a merge request's CI on API v3 is its head commit's
// builds in their latest pipeline, oldest first, a retried build's last
// run in its place; a commit's the same; the log is the build's trace.
func TestGitLabV3CI(t *testing.T) {
	builds := `[` +
		`{"id":703,"name":"test","stage":"test","status":"failed","pipeline":{"id":70,"status":"failed"}},` +
		`{"id":701,"name":"build","stage":"build","status":"success","pipeline":{"id":70,"status":"failed"}},` +
		`{"id":702,"name":"test","stage":"test","status":"failed","pipeline":{"id":70,"status":"failed"}},` +
		`{"id":601,"name":"build","stage":"build","status":"failed","pipeline":{"id":60,"status":"failed"}}]`
	srv, cfg, _ := fakeV3(t, map[string]string{
		v3proj + "/merge_requests?iid=3":                           `[{"id":103}]`,
		v3proj + "/merge_requests/103":                             `{"sha":"abc123"}`,
		v3proj + "/repository/commits/abc123/builds?per_page=100":  builds,
		v3proj + "/repository/commits/0123abc/builds?per_page=100": `[]`,
		v3proj + "/builds/703/trace":                               "FAIL TestLogin",
	})
	mr, _ := Parse(srv.URL+"/grp/app/merge_requests/3", cfg)
	runs, err := CI(ctx, mr, cfg)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs %+v %v", runs, err)
	}
	r := runs[0]
	if r.ID != 70 || r.Status != CIFailed || r.URL != srv.URL+"/grp/app/pipelines/70" || len(r.Jobs) != 2 {
		t.Fatalf("run %+v", r)
	}
	if j := r.Jobs[1]; j.ID != 703 || j.Name != "test" || j.URL != srv.URL+"/grp/app/builds/703" || r.Jobs[0].Name != "build" {
		t.Errorf("jobs %+v", r.Jobs)
	}
	if log, err := JobLog(ctx, mr, cfg, 703, 100); log != "FAIL TestLogin" || err != nil {
		t.Errorf("log %q %v", log, err)
	}
	commit := kanban.Link{URL: srv.URL + "/grp/app/commit/0123abc", Kind: KindGitLabCommit}
	if runs, err := CI(ctx, commit, cfg); len(runs) != 0 || err != nil {
		t.Errorf("no builds: %+v %v", runs, err)
	}
	other := kanban.Link{URL: srv.URL + "/grp/app/commit/fff", Kind: KindGitLabCommit}
	if _, err := CI(ctx, other, cfg); err == nil {
		t.Error("builds failing: no error")
	}
}

// TestGitLabV3CIMRFails: the merge request itself failing fails its CI.
func TestGitLabV3CIMRFails(t *testing.T) {
	srv, cfg, _ := fakeV3(t, map[string]string{v3proj + "/merge_requests?iid=3": `[{"id":103}]`})
	mr, _ := Parse(srv.URL+"/grp/app/merge_requests/3", cfg)
	if _, err := CI(ctx, mr, cfg); err == nil {
		t.Error("no error")
	}
}

// TestGitLabV3Assigned: API v3's assigned issues: the groups' open issues,
// else the user's projects', the user's alone.
func TestGitLabV3Assigned(t *testing.T) {
	_, cfg, _ := fakeV3(t, map[string]string{
		"/api/v3/groups/grp/issues?state=opened&per_page=100": `[` +
			`{"iid":1,"title":"Mine","web_url":"https://git.example.com/grp/app/issues/1","assignee":{"id":7}},` +
			`{"iid":2,"title":"Theirs","web_url":"https://git.example.com/grp/app/issues/2","assignee":{"id":8}},` +
			`{"iid":3,"title":"Nobody's","web_url":"https://git.example.com/grp/app/issues/3"}]`,
		"/api/v3/projects?per_page=100":                        `[{"id":11}]`,
		"/api/v3/projects/11/issues?state=opened&per_page=100": `[{"iid":4,"title":"Also mine","web_url":"https://git.example.com/ops/infra/issues/4","assignee":{"id":7}}]`,
	})
	g := cfg.GitLab[0]
	g.Groups = []string{"grp"}
	got, err := gitlabAssigned(ctx, g, cfg)
	if err != nil || len(got) != 1 || got[0].Title != "Mine" || got[0].Key != "#1" || got[0].Project != "grp/app" {
		t.Errorf("groups %+v %v", got, err)
	}
	got, err = gitlabAssigned(ctx, cfg.GitLab[0], cfg)
	if err != nil || len(got) != 1 || got[0].Title != "Also mine" {
		t.Errorf("projects %+v %v", got, err)
	}
	g.Groups = []string{"gone"}
	if _, err := gitlabAssigned(ctx, g, cfg); err == nil {
		t.Error("a group failing: no error")
	}
}

// TestGitLabV3AssignedFails: the user or the projects not read is an error.
func TestGitLabV3AssignedFails(t *testing.T) {
	for name, routes := range map[string]map[string]string{
		"user":     {"GET /api/v3/user": "!500"},
		"projects": {},
	} {
		srv, cfg, _ := fakeV3(t, routes)
		if name == "user" { // the probe sees v3 (kept for this fake alone); then the user fails
			glVersions.Store(srv.URL, true)
			delete(routes, "/api/v3/user")
		}
		if _, err := gitlabAssigned(ctx, cfg.GitLab[0], cfg); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
