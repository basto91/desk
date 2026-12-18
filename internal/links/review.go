package links

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/orgs"
)

// What the user (or a Claude, with the user's approval) does to a pull
// request (GitHub) or merge request (GitLab): read it, comment, review,
// merge. ponytail: no Bitbucket pull requests; add them when one leans on it.

// IsPR says l is a pull or merge request these functions act on.
func IsPR(l kanban.Link) bool { return l.Kind == KindGitHubPR || l.Kind == KindGitLabMR }

// pullReq is a pull or merge request: its API URL, where its comments go, and auth.
type pullReq struct {
	api, notes string
	a          func(*http.Request)
	gitlab     bool
	v3         bool // a GitLab of API v3: no line comments, squash or diffs list
}

func openPR(ctx context.Context, l kanban.Link, cfg orgs.Config) (pullReq, error) {
	u, p, err := split(l)
	if err != nil {
		return pullReq{}, err
	}
	if l.Kind == KindGitLabMR {
		g, err := gitlabProject(ctx, u, p, cfg)
		if err != nil {
			return pullReq{}, err
		}
		api, err := g.mr(ctx, p[slices.Index(p, "merge_requests")+1])
		if err != nil {
			return pullReq{}, err
		}
		return pullReq{api: api, notes: api + "/notes", a: g.a, gitlab: true, v3: g.v3}, nil
	}
	if l.Kind != KindGitHubPR || len(p) < 4 {
		return pullReq{}, fmt.Errorf("%s is no pull or merge request: a GitHub pull request or a GitLab merge request", l.URL)
	}
	repo, a, err := githubRepo(ctx, u, p, cfg)
	if err != nil {
		return pullReq{}, err
	}
	return pullReq{api: repo + "/pulls/" + p[3], notes: repo + "/issues/" + p[3] + "/comments", a: a}, nil // the issues API takes a pull request's comments
}

// ReadPR is pull or merge request l as text for a Claude: title, author,
// branches, size, whether it can merge, its review and CI state now, and
// its description.
func ReadPR(ctx context.Context, l kanban.Link, cfg orgs.Config) (string, error) {
	pr, err := openPR(ctx, l, cfg)
	if err != nil {
		return "", err
	}
	var title, author, head, base, body, merge string
	var size string
	if pr.gitlab {
		var v struct {
			Title, State, Description string
			Source                    string `json:"source_branch"`
			Target                    string `json:"target_branch"`
			Status                    string `json:"detailed_merge_status"`
			Old                       string `json:"merge_status"` // API v3's
			Changes                   string `json:"changes_count"`
			Author                    struct{ Username string }
		}
		if err := getJSON(ctx, pr.api, pr.a, &v); err != nil {
			return "", err
		}
		title, author, head, base, body, merge, size = v.Title, v.Author.Username, v.Source, v.Target, v.Description, cmp.Or(v.Status, v.Old), cmp.Or(v.Changes, "?")+" files"
	} else {
		var v struct {
			Title, Body          string
			Mergeable            *bool
			State                string `json:"mergeable_state"`
			Head, Base           struct{ Ref string }
			User                 struct{ Login string }
			Additions, Deletions int
			Changed              int `json:"changed_files"`
		}
		if err := getJSON(ctx, pr.api, pr.a, &v); err != nil {
			return "", err
		}
		title, author, head, base, body, merge = v.Title, v.User.Login, v.Head.Ref, v.Base.Ref, v.Body, v.State
		size = fmt.Sprintf("%d files +%d −%d", v.Changed, v.Additions, v.Deletions)
	}
	state, _, err := Check(ctx, l, cfg)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s (%s) by %s: %s\n%s → %s, %s, merge: %s\n%s", l.Ref, state, author, title, head, base, size, merge, clip(body)), nil
}

// Review gives pull or merge request l a verdict: "approve", "changes"
// (request changes, with body or notes saying which) or "comment" (body or
// notes), with notes on lines of its change (LineNote, checked against it
// before anything is sent). GitLab approves; with notes, they go as one
// review (draft notes published together, the reviewer state set:
// reviewLines), else its changes and comments go as a comment.
func Review(ctx context.Context, l kanban.Link, verdict, body string, notes []LineNote, cfg orgs.Config) error {
	event := map[string]string{"approve": "APPROVE", "changes": "REQUEST_CHANGES", "comment": "COMMENT"}[strings.ToLower(verdict)]
	body = strings.TrimSpace(body)
	switch {
	case event == "":
		return fmt.Errorf("a review is approve, changes or comment, not %q", verdict)
	case event != "APPROVE" && body == "" && len(notes) == 0:
		return fmt.Errorf("say what in body or comments: a review that asks for changes or comments needs it")
	}
	pr, err := openPR(ctx, l, cfg)
	if err != nil {
		return err
	}
	if !pr.gitlab {
		in := map[string]any{"event": event}
		if body != "" {
			in["body"] = body
		}
		if len(notes) > 0 {
			if in["comments"], err = pr.githubLines(ctx, notes); err != nil {
				return err
			}
		}
		return doJSON(ctx, "POST", pr.api+"/reviews", pr.a, in, nil)
	}
	if len(notes) > 0 && pr.v3 {
		return fmt.Errorf("%s: this GitLab's API (v3) takes no comments on lines: say them in body", l.Ref)
	}
	if len(notes) > 0 { // the comments first: an approval stays off a review that didn't land
		state := "reviewed"
		if event == "REQUEST_CHANGES" {
			state = "requested_changes"
		}
		if err := pr.reviewLines(ctx, notes, body, state); err != nil || event != "APPROVE" {
			return err
		}
		return doJSON(ctx, "POST", pr.api+"/approve", pr.a, map[string]string{}, nil)
	}
	if event == "APPROVE" {
		if err := doJSON(ctx, "POST", pr.api+"/approve", pr.a, map[string]string{}, nil); err != nil || body == "" {
			return err
		}
	}
	return doJSON(ctx, "POST", pr.notes, pr.a, map[string]string{"body": body}, nil)
}

// Merge merges pull or merge request l, by method: "merge" (""), "squash"
// or, on GitHub, "rebase". It says what happened.
func Merge(ctx context.Context, l kanban.Link, method string, cfg orgs.Config) (string, error) {
	method = strings.ToLower(strings.TrimSpace(method))
	if method == "" {
		method = "merge"
	}
	if !slices.Contains([]string{"merge", "squash", "rebase"}, method) {
		return "", fmt.Errorf("merge by merge, squash or rebase, not %q", method)
	}
	pr, err := openPR(ctx, l, cfg)
	if err != nil {
		return "", err
	}
	if pr.gitlab {
		if method == "rebase" {
			return "", fmt.Errorf("GitLab merges or squashes here; rebase is its project's merge method")
		}
		in := map[string]any{"squash": method == "squash"}
		if pr.v3 {
			if method == "squash" {
				return "", fmt.Errorf("this GitLab's API (v3) only merges, it doesn't squash")
			}
			in = map[string]any{}
		}
		var v struct {
			State string
			SHA   string `json:"merge_commit_sha"`
		}
		if err := doJSON(ctx, "PUT", pr.api+"/merge", pr.a, in, &v); err != nil {
			return "", err
		}
		if v.SHA == "" { // API v3 doesn't say it
			return fmt.Sprintf("%s %s", l.Ref, v.State), nil
		}
		return fmt.Sprintf("%s %s (%s)", l.Ref, v.State, short(v.SHA)), nil
	}
	var v struct {
		Merged  bool
		Message string
		SHA     string
	}
	if err := doJSON(ctx, "PUT", pr.api+"/merge", pr.a, map[string]string{"merge_method": method}, &v); err != nil {
		return "", err
	}
	if !v.Merged {
		return "", fmt.Errorf("%s wasn't merged: %s", l.Ref, v.Message)
	}
	return fmt.Sprintf("%s merged (%s)", l.Ref, short(v.SHA)), nil
}
