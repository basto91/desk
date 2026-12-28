package claude

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"github.com/lfdominguez/desk/internal/nowin"
	"html"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// htmlTitle is a page's <title>.
var htmlTitle = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// fileTitle is what a published file is called: an HTML page's <title>, a
// Markdown file's first heading, else its name without the extension; ""
// without a path.
func fileTitle(path string) string {
	if path == "" {
		return ""
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	f, err := os.Open(path)
	if err != nil {
		return name
	}
	defer f.Close()
	head, _ := io.ReadAll(io.LimitReader(f, 64<<10)) // a title is near the top
	if m := htmlTitle.FindSubmatch(head); m != nil {
		return cmp.Or(strings.Join(strings.Fields(html.UnescapeString(string(m[1]))), " "), name)
	}
	for line := range strings.Lines(string(head)) {
		if h, ok := strings.CutPrefix(line, "# "); ok && strings.TrimSpace(h) != "" {
			return strings.TrimSpace(h)
		}
	}
	return name
}

// titleBrief is what Haiku is asked for: a card's wide name, and the work at
// hand under it.
const titleBrief = `You name a work card on a Kanban board of coding sessions. A session can run for days and do many pieces of work; whoever scans the board must remember what the card is for, not its latest step. Below are the card's current title, the titles it had with the pieces of work under each, what was asked, and the latest of the conversation with the Claude doing the work. Once it has titles, the conversation is only what is new since they were given: the titles stand for all that came before.

Give two things, both in the language the request is written in, without ticket key, quotes, trailing period or "WIP":

- title: the wide one, 2 to 6 words. The area or goal that covers everything the card is for, wide enough that the next steps still fit under it. Never a step, a bug, a file, a function or a command: "Billing exports to S3", not "Fix the retry in writer.go"; "Card titles", not "Clip the title at 80 characters". Not so wide it could be any card of the project ("Improvements", "Bug fixes", the project's name alone).
  Keep the current title exactly as it is when the work still belongs under it: a new step, bug or follow-up is no reason to change it. Change it when it names only one step (widen it so it covers the request and the work so far), or when the work has plainly moved to something else that it can't cover: then name only the new work, never two joined with "and"; the old title stays in the card's history.
- topic: the piece of work at hand, at most 8 words, specific (the thing, the place). When it is still the last piece listed, give that back exactly as it is.`

const titleSchema = `{"type":"object","properties":{"title":{"type":"string"},"topic":{"type":"string"}},"required":["title","topic"],"additionalProperties":false}`

// Naming is what Haiku calls a card: its wide title and the work at hand.
type Naming struct {
	Title string `json:"title"`
	Topic string `json:"topic"`
}

// Title asks Haiku (in dir, under account's login, no tools) for the naming
// of the card about is; env is more environment (ProviderEnv).
func Title(ctx context.Context, home, account, dir, about string, env ...string) (Naming, error) {
	c, err := Command(home, account, "-p", "--model", "haiku", "--output-format", "json", "--json-schema", titleSchema,
		"--no-session-persistence", "--permission-mode", "dontAsk", "--tools", "", "--strict-mcp-config",
		"--system-prompt", titleBrief, about) // in place of Claude Code's own, half of what an ask reads
	if err != nil {
		return Naming{}, err
	}
	cc := nowin.CommandContext(ctx, c.Path, c.Args[1:]...)
	cc.Dir, cc.Env = dir, append(append(c.Env, env...), "CLAUDE_CODE_DISABLE_CLAUDE_MDS=1")
	out, err := cc.Output()
	if t, perr := parseTitle(out); perr == nil {
		return t, nil
	} else if err == nil {
		err = perr
	}
	return Naming{}, err
}

func parseTitle(out []byte) (Naming, error) {
	var r struct {
		IsError bool    `json:"is_error"`
		Result  string  `json:"result"`
		T       *Naming `json:"structured_output"`
	}
	if err := json.Unmarshal(out, &r); err != nil {
		return Naming{}, err
	}
	if r.IsError || r.T == nil || strings.TrimSpace(r.T.Title) == "" {
		return Naming{}, errors.New(cmp.Or(r.Result, "Haiku said nothing"))
	}
	tidy := func(s string) string { return strings.Trim(strings.Join(strings.Fields(s), " "), `"'. `) }
	return Naming{tidy(r.T.Title), tidy(r.T.Topic)}, nil
}
