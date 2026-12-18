package links

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
)

// glProject is a GitLab project as its API speaks to it: api is
// .../api/v4/projects/<path> (or v3's), web its page, a the account's auth.
// v3 is a GitLab older than 9.0, whose API is only v3: merge requests and
// issues by their id, not the iid their URLs show, and builds, not jobs.
type glProject struct {
	api, web string
	a        func(*http.Request)
	v3       bool
}

// glVersions holds each GitLab's (scheme://host) answer to glV3, asked once
// a run.
var glVersions sync.Map

// glV3 says whether the GitLab at base speaks only API v3: /api/v4 isn't
// there (404) and /api/v3 is. A v4 that answers, refusing the token too, is
// v4, and so is one where neither is there. Only those answers are kept: a
// probe that fails or meets a 5xx or 429 (a proxy, a restart) is v4 for now
// and asked again next time. gitlab.com is never asked.
func glV3(ctx context.Context, base string, a func(*http.Request)) bool {
	if u, err := url.Parse(base); err == nil && u.Hostname() == "gitlab.com" {
		return false
	}
	if v, ok := glVersions.Load(base); ok {
		return v.(bool)
	}
	v4, err := glStatus(ctx, base+"/api/v4/user", a)
	switch {
	case err != nil:
		return false
	case glAnswers(v4):
		glVersions.Store(base, false)
		return false
	case v4 != http.StatusNotFound:
		return false
	}
	v3, err := glStatus(ctx, base+"/api/v3/user", a)
	switch {
	case err != nil:
		return false
	case glAnswers(v3):
		glVersions.Store(base, true)
		return true
	case v3 == http.StatusNotFound:
		glVersions.Store(base, false)
	}
	return false
}

// glAnswers is whether status says the API is there: it answered, or
// refused the token.
func glAnswers(status int) bool {
	return status/100 == 2 || status == http.StatusUnauthorized || status == http.StatusForbidden
}

// glStatus is the status a GET of u answers.
func glStatus(ctx context.Context, u string, a func(*http.Request)) (int, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return 0, err
	}
	a(req)
	res, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	res.Body.Close()
	return res.StatusCode, nil
}

// glOne is what id of kind ("merge_requests", "issues") is called in the
// API: its iid on v4, on v3 the id the project's list finds for that iid.
func (g glProject) glOne(ctx context.Context, kind, iid string) (string, error) {
	if !g.v3 {
		return g.api + "/" + kind + "/" + iid, nil
	}
	var v []struct{ ID int64 }
	if err := getJSON(ctx, g.api+"/"+kind+"?iid="+url.QueryEscape(iid), g.a, &v); err != nil {
		return "", err
	}
	if len(v) == 0 {
		return "", fmt.Errorf("%s/%s/%s: not found", g.web, kind, iid)
	}
	return fmt.Sprintf("%s/%s/%d", g.api, kind, v[0].ID), nil
}

// mr is merge request iid's API URL. ponytail: on v3 each use asks the
// list again (a check every poll); keep the ids per link if that weighs.
func (g glProject) mr(ctx context.Context, iid string) (string, error) {
	return g.glOne(ctx, "merge_requests", iid)
}

// issue is issue iid's API URL.
func (g glProject) issue(ctx context.Context, iid string) (string, error) {
	return g.glOne(ctx, "issues", iid)
}

// glDash gives a GitLab URL's path parts the "-" GitLab 9.x and later put
// before a project's merge_requests, issues and commit: older ones' URLs,
// group/app/merge_requests/3, read as group/app/-/merge_requests/3. The
// last such word with something after it is taken, so a group named issues
// stays in the project; a project is two parts at least, so not before the
// third.
func glDash(p []string) []string {
	if slices.Contains(p, "-") {
		return p
	}
	for i := len(p) - 2; i >= 2; i-- {
		if p[i] == "merge_requests" || p[i] == "issues" || p[i] == "commit" {
			return slices.Concat(p[:i], []string{"-"}, p[i:])
		}
	}
	return p
}

// isGitLab is whether kind is one of GitLab's.
func isGitLab(kind string) bool {
	return kind == KindGitLabMR || kind == KindGitLabIssue || kind == KindGitLabCommit
}

// glWeb is a GitLab web URL's project path: what comes before "/-/" or,
// on an older GitLab, before /issues/ or /merge_requests/.
func glWeb(web string) string {
	u, err := url.Parse(web)
	if err != nil {
		return ""
	}
	p := glDash(strings.Split(strings.Trim(u.Path, "/"), "/"))
	if i := slices.Index(p, "-"); i > 0 {
		return strings.Join(p[:i], "/")
	}
	return ""
}
