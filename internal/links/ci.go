package links

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/orgs"
)

// CI: what a pull or merge request's or a commit's continuous integration
// says. GitHub Actions' workflow runs and their jobs (by the head commit),
// GitLab's pipelines and their jobs.

// Job statuses, the same for both providers.
const (
	CISuccess  = "success"
	CIFailed   = "failed"
	CIRunning  = "running"
	CIPending  = "pending"
	CICanceled = "canceled"
	CISkipped  = "skipped"
)

type Job struct {
	ID                int64
	Name, Status, URL string
	Stage             string // GitLab's
}

type Run struct {
	ID                int64
	Name, Status, URL string
	Jobs              []Job
}

// HasCI is whether l is a kind CI runs for.
func HasCI(l kanban.Link) bool {
	return l.Kind == KindGitHubPR || l.Kind == KindGitHubCommit || l.Kind == KindGitLabMR || l.Kind == KindGitLabCommit
}

// CI is l's latest runs, with their jobs.
func CI(ctx context.Context, l kanban.Link, cfg orgs.Config) ([]Run, error) {
	u, p, err := split(l)
	if err != nil {
		return nil, err
	}
	switch l.Kind {
	case KindGitHubPR, KindGitHubCommit:
		return githubCI(ctx, l, u, p, cfg)
	case KindGitLabMR, KindGitLabCommit:
		return gitlabCI(ctx, l, u, p, cfg)
	}
	return nil, fmt.Errorf("%s has no CI desk reads", l.Ref)
}

// JobLog is the end of job id's log (l's provider), at most max bytes.
func JobLog(ctx context.Context, l kanban.Link, cfg orgs.Config, id int64, max int) (string, error) {
	u, p, err := split(l)
	if err != nil {
		return "", err
	}
	var at string
	var a func(*http.Request)
	switch l.Kind {
	case KindGitHubPR, KindGitHubCommit:
		var repo string
		if repo, a, err = githubRepo(ctx, u, p, cfg); err == nil {
			at = fmt.Sprintf("%s/actions/jobs/%d/logs", repo, id)
		}
	case KindGitLabMR, KindGitLabCommit:
		var g glProject
		if g, err = gitlabProject(ctx, u, p, cfg); err == nil {
			a, at = g.a, fmt.Sprintf("%s/jobs/%d/trace", g.api, id)
			if g.v3 {
				at = fmt.Sprintf("%s/builds/%d/trace", g.api, id)
			}
		}
	default:
		err = fmt.Errorf("%s has no CI desk reads", l.Ref)
	}
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, "GET", at, nil)
	if err != nil {
		return "", err
	}
	a(req) // GitHub redirects to a signed URL; Go drops the token for the other host
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return "", fmt.Errorf("%s: %s", req.URL.Host, res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if len(b) > max {
		b = append([]byte("…"), b[len(b)-max:]...)
	}
	return string(b), err
}

// Summary is runs' worst status, for a link's chip: "" without runs.
func Summary(runs []Run) (state, tone string) {
	st := make([]string, len(runs))
	for i, r := range runs {
		st[i] = r.Status
	}
	switch {
	case len(st) == 0:
		return "", ""
	case slices.Contains(st, CIFailed):
		return "CI failed", ToneBad
	case slices.Contains(st, CIRunning) || slices.Contains(st, CIPending):
		return "CI running", ToneWait
	}
	return "CI passed", ToneGood
}

func split(l kanban.Link) (*url.URL, []string, error) {
	u, err := url.Parse(l.URL)
	if err != nil {
		return nil, nil, err
	}
	p := strings.Split(strings.Trim(u.Path, "/"), "/")
	if isGitLab(l.Kind) {
		p = glDash(p)
	}
	return u, p, nil
}

func githubCI(ctx context.Context, l kanban.Link, u *url.URL, p []string, cfg orgs.Config) ([]Run, error) {
	repo, a, err := githubRepo(ctx, u, p, cfg)
	if err != nil {
		return nil, err
	}
	sha := p[3]
	if l.Kind == KindGitHubPR {
		var v struct{ Head struct{ SHA string } }
		if err := getJSON(ctx, repo+"/pulls/"+p[3], a, &v); err != nil {
			return nil, err
		}
		sha = v.Head.SHA
	}
	var v struct {
		Runs []struct {
			ID                       int64
			Name, Status, Conclusion string
			URL                      string `json:"html_url"`
		} `json:"workflow_runs"`
	}
	if err := getJSON(ctx, repo+"/actions/runs?per_page=20&head_sha="+sha, a, &v); err != nil {
		return nil, err
	}
	var runs []Run
	for _, r := range v.Runs {
		var jv struct {
			Jobs []struct {
				ID                       int64
				Name, Status, Conclusion string
				URL                      string `json:"html_url"`
			}
		}
		if err := getJSON(ctx, fmt.Sprintf("%s/actions/runs/%d/jobs?per_page=100", repo, r.ID), a, &jv); err != nil {
			return nil, err
		}
		run := Run{ID: r.ID, Name: r.Name, Status: githubStatus(r.Status, r.Conclusion), URL: r.URL}
		for _, j := range jv.Jobs {
			run.Jobs = append(run.Jobs, Job{ID: j.ID, Name: j.Name, Status: githubStatus(j.Status, j.Conclusion), URL: j.URL})
		}
		runs = append(runs, run)
	}
	return runs, nil
}

func githubStatus(status, conclusion string) string {
	switch status {
	case "in_progress":
		return CIRunning
	case "completed":
	default:
		return CIPending // queued, waiting, requested, pending
	}
	switch conclusion {
	case "success", "neutral":
		return CISuccess
	case "cancelled":
		return CICanceled
	case "skipped", "stale":
		return CISkipped
	case "action_required":
		return CIPending
	}
	return CIFailed // failure, timed_out, startup_failure
}

func gitlabCI(ctx context.Context, l kanban.Link, u *url.URL, p []string, cfg orgs.Config) ([]Run, error) {
	g, err := gitlabProject(ctx, u, p, cfg)
	if err != nil {
		return nil, err
	}
	if g.v3 {
		return gitlabBuilds(ctx, l, p, g)
	}
	var at string
	if l.Kind == KindGitLabMR {
		at = g.api + "/merge_requests/" + p[slices.Index(p, "merge_requests")+1] + "/pipelines?per_page=1"
	} else {
		at = g.api + "/pipelines?per_page=1&sha=" + p[slices.Index(p, "commit")+1]
	}
	var ps []struct {
		ID     int64
		Status string
		Ref    string
		URL    string `json:"web_url"`
	}
	if err := getJSON(ctx, at, g.a, &ps); err != nil {
		return nil, err
	}
	var runs []Run
	for _, pl := range ps { // the latest: older ones ran on older commits
		var js []struct {
			ID                  int64
			Name, Stage, Status string
			URL                 string `json:"web_url"`
		}
		if err := getJSON(ctx, fmt.Sprintf("%s/pipelines/%d/jobs?per_page=100&include_retried=false", g.api, pl.ID), g.a, &js); err != nil {
			return nil, err
		}
		run := Run{ID: pl.ID, Name: fmt.Sprintf("pipeline #%d", pl.ID), Status: gitlabStatus(pl.Status), URL: pl.URL}
		for _, j := range js {
			run.Jobs = append(run.Jobs, Job{ID: j.ID, Name: j.Name, Stage: j.Stage, Status: gitlabStatus(j.Status), URL: j.URL})
		}
		slices.Reverse(run.Jobs) // GitLab lists them newest first: back to stage order
		runs = append(runs, run)
	}
	return runs, nil
}

// glBuild is a build as GitLab's API v3 lists it.
type glBuild struct {
	ID                  int64
	Name, Stage, Status string
	Pipeline            struct {
		ID     int64
		Status string
	}
}

// gitlabBuilds is gitlabCI on a GitLab of API v3, which lists no pipeline
// by commit nor a merge request's: the builds of the commit (a merge
// request's head) in its latest pipeline, a retried build's last run only.
// ponytail: a GitLab before 8.8 has no pipelines, so its builds come as
// "pipeline #0"; name the run by its commit if one that old turns up.
func gitlabBuilds(ctx context.Context, l kanban.Link, p []string, g glProject) ([]Run, error) {
	var sha string
	if l.Kind == KindGitLabMR {
		at, err := g.mr(ctx, p[slices.Index(p, "merge_requests")+1])
		if err != nil {
			return nil, err
		}
		var mr struct{ SHA string }
		if err := getJSON(ctx, at, g.a, &mr); err != nil {
			return nil, err
		}
		sha = mr.SHA
	} else {
		sha = p[slices.Index(p, "commit")+1]
	}
	var bs []glBuild
	if err := getJSON(ctx, g.api+"/repository/commits/"+url.PathEscape(sha)+"/builds?per_page=100", g.a, &bs); err != nil {
		return nil, err
	}
	if len(bs) == 0 {
		return nil, nil
	}
	slices.SortFunc(bs, func(a, b glBuild) int {
		return cmp.Compare(a.ID, b.ID) // oldest first: stage order, a retry after what it retried
	})
	last := slices.MaxFunc(bs, func(a, b glBuild) int {
		return cmp.Compare(a.Pipeline.ID, b.Pipeline.ID)
	}).Pipeline
	run := Run{ID: last.ID, Name: fmt.Sprintf("pipeline #%d", last.ID), Status: gitlabStatus(last.Status), URL: fmt.Sprintf("%s/pipelines/%d", g.web, last.ID)}
	at := map[string]int{}
	for _, b := range bs {
		if b.Pipeline.ID != last.ID {
			continue
		}
		j := Job{ID: b.ID, Name: b.Name, Stage: b.Stage, Status: gitlabStatus(b.Status), URL: fmt.Sprintf("%s/builds/%d", g.web, b.ID)}
		if i, ok := at[b.Name]; ok {
			run.Jobs[i] = j
			continue
		}
		at[b.Name] = len(run.Jobs)
		run.Jobs = append(run.Jobs, j)
	}
	return []Run{run}, nil
}

func gitlabStatus(s string) string {
	switch s {
	case "success":
		return CISuccess
	case "failed":
		return CIFailed
	case "running":
		return CIRunning
	case "canceled", "canceling":
		return CICanceled
	case "skipped", "manual":
		return CISkipped
	}
	return CIPending // created, waiting_for_resource, preparing, pending, scheduled
}

// gitlabProject is u's project (the path before "-") as the API of its
// GitLab speaks to it, with the auth of the account that answers for it.
func gitlabProject(ctx context.Context, u *url.URL, p []string, cfg orgs.Config) (glProject, error) {
	var g orgs.GitLab
	for _, c := range cfg.GitLab {
		cu, _ := url.Parse(c.URL)
		if (c.URL == "" && u.Hostname() == "gitlab.com") || (cu != nil && cu.Hostname() == u.Hostname()) {
			if len(c.Groups) == 0 || slices.Contains(c.Groups, p[0]) {
				g = c
				break
			}
		}
	}
	tok, err := secret(ctx, cfg, g.Secret)
	if err != nil {
		return glProject{}, err
	}
	if tok == "" {
		return glProject{}, &NoAccountError{"GitLab", p[0]}
	}
	a := func(r *http.Request) { r.Header.Set("PRIVATE-TOKEN", tok) }
	dash := slices.Index(p, "-")
	if dash < 1 {
		return glProject{}, fmt.Errorf("%s is not a GitLab project URL", u)
	}
	base := u.Scheme + "://" + u.Host
	path := strings.Join(p[:dash], "/")
	v3 := glV3(ctx, base, a)
	api := base + "/api/v4/projects/"
	if v3 {
		api = base + "/api/v3/projects/"
	}
	return glProject{api: api + url.PathEscape(path), web: base + "/" + path, a: a, v3: v3}, nil
}
