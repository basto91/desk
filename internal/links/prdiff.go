package links

import (
	"cmp"
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/orgs"
)

// A pull or merge request's change, line by line, and the review comments
// a Claude puts on its lines: Diff shows the lines numbered as the comments
// name them, Review places them.

// LineNote is a review comment on one line of a pull or merge request's
// change: Line of Path, on the side after the change ("new", "" too) or
// before it ("old", a removed line).
type LineNote struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Side string `json:"side,omitempty"`
	Body string `json:"body"`
}

// prFile is one changed file: its path before and after, and its patch
// (unified diff hunks, no header).
type prFile struct{ old, new, patch string }

// diffLine is a line of a patch: ' ', '+' or '-', its numbers before and
// after (0 on the side it isn't on), and its text.
type diffLine struct {
	kind     byte
	old, new int
	text     string
}

// diffMax is how much of a change Diff gives at once: past it, the files
// left are named, to ask for one by one.
const diffMax = 60_000

// lines numbers patch's lines from its hunk headers.
func lines(patch string) []diffLine {
	var out []diffLine
	o, n := 0, 0
	for l := range strings.Lines(patch) {
		l = strings.TrimSuffix(l, "\n")
		switch {
		case strings.HasPrefix(l, "@@"): // @@ -o,c +n,c @@
			f := strings.Fields(l)
			if len(f) < 3 {
				continue
			}
			o, _ = strconv.Atoi(strings.Split(strings.TrimPrefix(f[1], "-"), ",")[0])
			n, _ = strconv.Atoi(strings.Split(strings.TrimPrefix(f[2], "+"), ",")[0])
		case l == "" || l[0] == '\\': // "\ No newline at end of file"
		case l[0] == '+':
			out = append(out, diffLine{'+', 0, n, l[1:]})
			n++
		case l[0] == '-':
			out = append(out, diffLine{'-', o, 0, l[1:]})
			o++
		default:
			out = append(out, diffLine{' ', o, n, l[1:]})
			o, n = o+1, n+1
		}
	}
	return out
}

// files are pr's changed files.
func (pr pullReq) files(ctx context.Context) ([]prFile, error) {
	var out []prFile
	for page := 1; page <= 30; page++ { // ponytail: 3000 files at most; past that a review by line is moot
		var got int
		if pr.v3 { // all in one: API v3 has no diffs list
			var v struct {
				Changes []struct {
					Old  string `json:"old_path"`
					New  string `json:"new_path"`
					Diff string
				}
			}
			if err := getJSON(ctx, pr.api+"/changes", pr.a, &v); err != nil {
				return nil, err
			}
			for _, f := range v.Changes {
				out = append(out, prFile{f.Old, f.New, f.Diff})
			}
			return out, nil
		}
		if pr.gitlab {
			var v []struct {
				Old  string `json:"old_path"`
				New  string `json:"new_path"`
				Diff string
			}
			if err := getJSON(ctx, fmt.Sprintf("%s/diffs?per_page=100&page=%d", pr.api, page), pr.a, &v); err != nil {
				return nil, err
			}
			for _, f := range v {
				out = append(out, prFile{f.Old, f.New, f.Diff})
			}
			got = len(v)
		} else {
			var v []struct {
				Name  string `json:"filename"`
				Prev  string `json:"previous_filename"`
				Patch string
			}
			if err := getJSON(ctx, fmt.Sprintf("%s/files?per_page=100&page=%d", pr.api, page), pr.a, &v); err != nil {
				return nil, err
			}
			for _, f := range v {
				out = append(out, prFile{cmp.Or(f.Prev, f.Name), f.Name, f.Patch})
			}
			got = len(v)
		}
		if got < 100 {
			break
		}
	}
	return out, nil
}

// Diff is pull or merge request l's change as text for a Claude: each file
// with its lines numbered before and after, so review comments can name
// them; only path's when path isn't "". Past diffMax, the files left are
// named.
func Diff(ctx context.Context, l kanban.Link, path string, cfg orgs.Config) (string, error) {
	pr, err := openPR(ctx, l, cfg)
	if err != nil {
		return "", err
	}
	fs, err := pr.files(ctx)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	var left []string
	for _, f := range fs {
		if path != "" && f.new != path && f.old != path {
			continue
		}
		if b.Len() > diffMax {
			left = append(left, f.new)
			continue
		}
		name := f.new
		if f.old != f.new {
			name = f.old + " → " + f.new
		}
		b.WriteString("=== " + name + "\n")
		ls := lines(f.patch)
		if len(ls) == 0 {
			b.WriteString("(no text change shown: binary, too large, or a rename)\n")
		}
		for _, d := range ls {
			fmt.Fprintf(&b, "%c %5s %5s | %s\n", d.kind, lineNum(d.old), lineNum(d.new), d.text)
		}
	}
	if b.Len() == 0 {
		if path != "" {
			return "", fmt.Errorf("%s doesn't change %s", l.Ref, path)
		}
		return l.Ref + " changes nothing.", nil
	}
	if len(left) > 0 {
		b.WriteString("\nNot shown, too long together (ask for each by path): " + strings.Join(left, ", ") + "\n")
	}
	return "Columns: +/-/space, line before, line after. A comment on a + or space line names its after line (side new), on a - line its before line (side old).\n\n" + b.String(), nil
}

// lineNum is a diff line's number, blank on the side it isn't on.
func lineNum(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// place finds note n's line among fs: the file and the line, or why not.
func place(fs []prFile, n LineNote) (prFile, diffLine, error) {
	old := strings.EqualFold(n.Side, "old")
	if !old && n.Side != "" && !strings.EqualFold(n.Side, "new") {
		return prFile{}, diffLine{}, fmt.Errorf("%s:%d: side is new or old, not %q", n.Path, n.Line, n.Side)
	}
	if strings.TrimSpace(n.Body) == "" {
		return prFile{}, diffLine{}, fmt.Errorf("%s:%d: a comment needs a body", n.Path, n.Line)
	}
	for _, f := range fs {
		if f.new != n.Path && f.old != n.Path {
			continue
		}
		for _, d := range lines(f.patch) {
			if old && d.old == n.Line && d.kind != '+' || !old && d.new == n.Line && d.kind != '-' {
				return f, d, nil
			}
		}
		return prFile{}, diffLine{}, fmt.Errorf("%s:%d (%s) isn't in the change: comment on a line pr_diff shows", n.Path, n.Line, cmp.Or(n.Side, "new"))
	}
	return prFile{}, diffLine{}, fmt.Errorf("%s isn't among the files changed", n.Path)
}

// reviewLines puts notes on GitLab merge request pr as one review: each a
// draft note on its line, then all published together with body as the
// summary and state as the reviewer state. Drafts of the user's own already
// pending there would go out with them, so then it refuses; a draft that
// fails takes the ones made with it.
func (pr pullReq) reviewLines(ctx context.Context, notes []LineNote, body, state string) error {
	var mr struct {
		Refs struct {
			Base  string `json:"base_sha"`
			Start string `json:"start_sha"`
			Head  string `json:"head_sha"`
		} `json:"diff_refs"`
	}
	if err := getJSON(ctx, pr.api, pr.a, &mr); err != nil {
		return err
	}
	var pending []struct{ ID int }
	if err := getJSON(ctx, pr.api+"/draft_notes", pr.a, &pending); err != nil {
		return err
	}
	if len(pending) > 0 {
		return fmt.Errorf("the account has %d unpublished draft comments on this merge request in GitLab, which would go out with this review: publish or delete them there first", len(pending))
	}
	fs, err := pr.files(ctx)
	if err != nil {
		return err
	}
	type spot struct {
		f prFile
		d diffLine
	}
	var at []spot
	for _, n := range notes { // every line found before anything is sent
		f, d, err := place(fs, n)
		if err != nil {
			return err
		}
		at = append(at, spot{f, d})
	}
	var made []int
	for i, n := range notes {
		pos := map[string]any{"position_type": "text", "base_sha": mr.Refs.Base, "start_sha": mr.Refs.Start, "head_sha": mr.Refs.Head,
			"old_path": at[i].f.old, "new_path": at[i].f.new}
		if d := at[i].d; d.kind != '+' {
			pos["old_line"] = d.old
		}
		if d := at[i].d; d.kind != '-' {
			pos["new_line"] = d.new
		}
		var v struct{ ID int }
		if err := doJSON(ctx, "POST", pr.api+"/draft_notes", pr.a, map[string]any{"note": n.Body, "position": pos}, &v); err != nil {
			for _, id := range made {
				doJSON(ctx, "DELETE", fmt.Sprintf("%s/draft_notes/%d", pr.api, id), pr.a, nil, nil)
			}
			return fmt.Errorf("%s:%d: %w", n.Path, n.Line, err)
		}
		made = append(made, v.ID)
	}
	in := map[string]string{"reviewer_state": state}
	if body != "" {
		in["note"] = body
	}
	return doJSON(ctx, "POST", pr.api+"/draft_notes/bulk_publish", pr.a, in, nil)
}

// githubLines are notes as a GitHub review's comments, each checked
// against the change first.
func (pr pullReq) githubLines(ctx context.Context, notes []LineNote) ([]map[string]any, error) {
	fs, err := pr.files(ctx)
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for _, n := range notes {
		f, d, err := place(fs, n)
		if err != nil {
			return nil, err
		}
		c := map[string]any{"path": f.new, "line": d.new, "side": "RIGHT", "body": n.Body}
		if d.kind == '-' {
			c["path"], c["line"], c["side"] = f.old, d.old, "LEFT"
		}
		out = append(out, c)
	}
	return out, nil
}
