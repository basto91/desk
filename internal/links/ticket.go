package links

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	adf "github.com/nyactl/go-adf"

	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/orgs"
)

// What the user (or a Claude, with the user's approval) does to a ticket by
// hand: read it, move it to any status it can go to, change its title or
// description, comment. Unlike Push and Transition, these act on any
// ticket the organization's account reaches, whoever it is assigned to,
// and leave sync = false and ignore alone: those are for desk's own moves.

// IsTicket says l is an issue these functions act on: Jira, Linear, a
// GitHub or a GitLab issue.
func IsTicket(l kanban.Link) bool {
	return l.Kind == KindJira || l.Kind == KindLinear || l.Kind == KindGitHubIssue || l.Kind == KindGitLabIssue
}

// Category is the Jira status category ("new", "indeterminate", "done") a
// desk column stands for.
func Category(column string) string { return category(column) }

// Read is ticket l as text for a Claude: Describe's, the statuses it can
// move to, who it is assigned to and its latest comments.
func Read(ctx context.Context, l kanban.Link, cfg orgs.Config) (string, error) {
	d, err := Describe(ctx, l, cfg)
	if err != nil {
		return "", err
	}
	if _, to, err := Moves(ctx, l, cfg); err == nil && len(to) > 0 {
		d += "\nIt can move to: " + strings.Join(to, ", ")
	}
	p, err := people(ctx, l, cfg)
	return d + p, err
}

// Moves is ticket l's status now and the ones it can move to from there:
// a Jira issue's transitions, a Linear team's states, a GitHub or GitLab
// issue's open or closed.
func Moves(ctx context.Context, l kanban.Link, cfg orgs.Config) (now string, to []string, err error) {
	switch l.Kind {
	case KindJira:
		ji, err := jiraOf(ctx, l, cfg)
		if err != nil {
			return "", nil, err
		}
		ts, err := ji.transitions(ctx)
		for _, t := range ts {
			if !slices.Contains(to, t.To.Name) && !strings.EqualFold(t.To.Name, ji.status.Name) {
				to = append(to, t.To.Name)
			}
		}
		return ji.status.Name, to, err
	case KindLinear:
		t, err := linearOf(ctx, l, cfg)
		if err != nil {
			return "", nil, err
		}
		ss, err := t.states(ctx)
		for _, s := range ss {
			if s.ID != t.State.ID {
				to = append(to, s.Name)
			}
		}
		return t.State.Name, to, err
	case KindGitHubIssue, KindGitLabIssue:
		is, err := openIssue(ctx, l, cfg)
		if err != nil {
			return "", nil, err
		}
		if is.state == "closed" {
			return "closed", []string{"open"}, nil
		}
		return "open", []string{"closed"}, nil
	}
	return "", nil, notTicket(l)
}

// Move takes ticket l to status by name and says the status it is in after
// and that status's category ("new", "indeterminate", "done"; "" for an
// open GitHub or GitLab issue, which has none). A status it can't go to is
// an error naming the ones it can.
func Move(ctx context.Context, l kanban.Link, status string, cfg orgs.Config) (now, cat string, err error) {
	status = strings.TrimSpace(status)
	switch l.Kind {
	case KindJira:
		ji, err := jiraOf(ctx, l, cfg)
		if err != nil {
			return "", "", err
		}
		if strings.EqualFold(ji.status.Name, status) {
			return ji.status.Name, ji.status.Category.Key, nil
		}
		t, err := ji.to(ctx, status)
		if err != nil {
			return "", "", err
		}
		return t.To.Name, t.To.Category.Key, ji.move(ctx, t)
	case KindLinear:
		t, err := linearOf(ctx, l, cfg)
		if err != nil {
			return "", "", err
		}
		if strings.EqualFold(t.State.Name, status) {
			return t.State.Name, linearCategory(t.State.Type), nil
		}
		s, err := t.to(ctx, status)
		if err != nil {
			return "", "", err
		}
		return s.Name, linearCategory(s.Type), t.move(ctx, s)
	case KindGitHubIssue, KindGitLabIssue:
		want := strings.ToLower(status)
		if want != "open" && want != "closed" {
			return "", "", fmt.Errorf("%s is open or closed, not %s", l.Ref, status)
		}
		is, err := openIssue(ctx, l, cfg)
		if err != nil {
			return "", "", err
		}
		if want == "closed" {
			cat = "done"
		}
		if is.state == want {
			return want, cat, nil
		}
		if l.Kind == KindGitHubIssue {
			body := map[string]string{"state": want}
			if want == "closed" {
				body["state_reason"] = "completed"
			}
			return want, cat, doJSON(ctx, "PATCH", is.api, is.a, body, nil)
		}
		ev := map[string]string{"open": "reopen", "closed": "close"}[want]
		return want, cat, doJSON(ctx, "PUT", is.api, is.a, map[string]string{"state_event": ev}, nil)
	}
	return "", "", notTicket(l)
}

// Edit changes ticket l's fields that f gives: title, description
// (Markdown, as Jira's document format for Jira), and for Jira and Linear
// its assignee, priority and labels.
func Edit(ctx context.Context, l kanban.Link, f Fields, cfg orgs.Config) error {
	f = f.trim()
	if f.Title == "" && f.Body == "" && !f.people() {
		return fmt.Errorf("nothing to change: give a title, description, assignee, priority or labels")
	}
	switch l.Kind {
	case KindJira:
		return editJira(ctx, l, f, cfg)
	case KindLinear:
		return editLinear(ctx, l, f, cfg)
	case KindGitHubIssue, KindGitLabIssue:
		if f.people() {
			return fmt.Errorf("%s: only Jira and Linear tickets take an assignee, priority or labels here", l.Ref)
		}
		is, err := openIssue(ctx, l, cfg)
		if err != nil {
			return err
		}
		in, method, desc := map[string]string{}, "PATCH", "body"
		if l.Kind == KindGitLabIssue {
			method, desc = "PUT", "description"
		}
		if f.Title != "" {
			in["title"] = f.Title
		}
		if f.Body != "" {
			in[desc] = f.Body
		}
		return doJSON(ctx, method, is.api, is.a, in, nil)
	}
	return notTicket(l)
}

// Comment adds text, Markdown, as a comment on ticket l, or on a pull or
// merge request.
func Comment(ctx context.Context, l kanban.Link, text string, cfg orgs.Config) error {
	if text = strings.TrimSpace(text); text == "" {
		return fmt.Errorf("say what to comment: text")
	}
	switch l.Kind {
	case KindJira:
		ji, err := jiraOf(ctx, l, cfg)
		if err != nil {
			return err
		}
		d, err := adf.FromMarkdown(text)
		if err != nil {
			return fmt.Errorf("comment: %w", err)
		}
		return doJSON(ctx, "POST", ji.issue+"/comment", ji.a, map[string]any{"body": d}, nil)
	case KindLinear:
		t, err := linearOf(ctx, l, cfg)
		if err != nil {
			return err
		}
		return t.comment(ctx, text)
	case KindGitHubIssue, KindGitLabIssue:
		is, err := openIssue(ctx, l, cfg)
		if err != nil {
			return err
		}
		at := is.api + "/comments"
		if l.Kind == KindGitLabIssue {
			at = is.api + "/notes"
		}
		return doJSON(ctx, "POST", at, is.a, map[string]string{"body": text}, nil)
	case KindGitHubPR, KindGitLabMR:
		pr, err := openPR(ctx, l, cfg)
		if err != nil {
			return err
		}
		return doJSON(ctx, "POST", pr.notes, pr.a, map[string]string{"body": text}, nil)
	}
	return notTicket(l)
}

func notTicket(l kanban.Link) error {
	return fmt.Errorf("%s is no ticket: a Jira, Linear, GitHub or GitLab issue", l.URL)
}

// jiraOf opens Jira issue l through its organization's account.
func jiraOf(ctx context.Context, l kanban.Link, cfg orgs.Config) (jiraTicket, error) {
	u, err := url.Parse(l.URL)
	if err != nil {
		return jiraTicket{}, err
	}
	j, ok := jiraFor(cfg, u.Hostname(), l.Ref)
	if !ok {
		return jiraTicket{}, &NoAccountError{"Jira", l.Ref}
	}
	return openJira(ctx, u, l.Ref, j, cfg)
}

// to is the transition to status by name; none is an error naming those there are.
func (ji jiraTicket) to(ctx context.Context, status string) (jiraTransition, error) {
	ts, err := ji.transitions(ctx)
	if err != nil {
		return jiraTransition{}, err
	}
	i := slices.IndexFunc(ts, func(t jiraTransition) bool { return strings.EqualFold(t.To.Name, status) })
	if i < 0 {
		var to []string
		for _, t := range ts {
			to = append(to, t.To.Name)
		}
		return jiraTransition{}, fmt.Errorf("%s can't go from %s to %s; from %s it can go to: %s", ji.key, ji.status.Name, status, ji.status.Name, strings.Join(to, ", "))
	}
	return ts[i], nil
}

// linearOf opens Linear issue l through its organization's account.
func linearOf(ctx context.Context, l kanban.Link, cfg orgs.Config) (linearTicket, error) {
	a, ok := linearAcct(cfg, l)
	if !ok {
		return linearTicket{}, &NoAccountError{"Linear", l.Ref}
	}
	return openLinear(ctx, cfg, a, l.Ref)
}

// to is the team's state named status; none is an error naming those there are.
func (t linearTicket) to(ctx context.Context, status string) (linearState, error) {
	ss, err := t.states(ctx)
	if err != nil {
		return linearState{}, err
	}
	i := slices.IndexFunc(ss, func(s linearState) bool { return strings.EqualFold(s.Name, status) })
	if i < 0 {
		var names []string
		for _, s := range ss {
			names = append(names, s.Name)
		}
		return linearState{}, fmt.Errorf("%s's team has no state %s; it has: %s", t.Identifier, status, strings.Join(names, ", "))
	}
	return ss[i], nil
}

func (t linearTicket) comment(ctx context.Context, body string) error {
	var v struct {
		CommentCreate struct {
			Success bool `json:"success"`
		} `json:"commentCreate"`
	}
	err := gql(ctx, t.a, `mutation($id: String!, $body: String!) { commentCreate(input: {issueId: $id, body: $body}) { success } }`,
		map[string]any{"id": t.ID, "body": body}, &v)
	if err == nil && !v.CommentCreate.Success {
		err = fmt.Errorf("linear: the comment on %s wasn't made", t.Identifier)
	}
	return err
}

// issue is a GitHub or GitLab issue: its API URL, auth and state (open or closed).
type issue struct {
	api   string
	a     func(*http.Request)
	state string
	title string
	body  string
	tags  []string
	who   []string // its assignees
}

// openIssue reads GitHub or GitLab issue l through the organization's account.
func openIssue(ctx context.Context, l kanban.Link, cfg orgs.Config) (issue, error) {
	u, p, err := split(l)
	if err != nil {
		return issue{}, err
	}
	if l.Kind == KindGitHubIssue {
		repo, a, err := githubRepo(ctx, u, p, cfg)
		if err != nil {
			return issue{}, err
		}
		is := issue{api: repo + "/issues/" + p[3], a: a}
		var v struct {
			State, Title, Body string
			Labels             []struct{ Name string }
			Assignees          []struct{ Login string }
		}
		err = getJSON(ctx, is.api, a, &v)
		is.state, is.title, is.body = v.State, v.Title, v.Body
		for _, x := range v.Labels {
			is.tags = append(is.tags, x.Name)
		}
		for _, x := range v.Assignees {
			is.who = append(is.who, x.Login)
		}
		return is, err
	}
	g, err := gitlabProject(ctx, u, p, cfg)
	if err != nil {
		return issue{}, err
	}
	at, err := g.issue(ctx, p[slices.Index(p, "issues")+1])
	if err != nil {
		return issue{}, err
	}
	is := issue{api: at, a: g.a}
	var v struct {
		State, Title, Description string
		Labels                    []string
		Assignees                 []struct{ Username string }
		Assignee                  *struct{ Username string } // API v3's one
	}
	err = getJSON(ctx, is.api, g.a, &v)
	is.state, is.title, is.body, is.tags = v.State, v.Title, v.Description, v.Labels
	for _, x := range v.Assignees {
		is.who = append(is.who, x.Username)
	}
	if len(is.who) == 0 && v.Assignee != nil {
		is.who = []string{v.Assignee.Username}
	}
	if is.state == "opened" || is.state == "reopened" { // reopened: API v3's
		is.state = "open"
	}
	return is, err
}
