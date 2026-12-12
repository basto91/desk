package claude

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"

	"github.com/lfdominguez/desk/internal/nowin"
)

// Review is Haiku's read of a command an infra Claude has waited on the user
// for: what it can't run unasked unless the read is sure.
type Review struct {
	Understood bool   `json:"understood"`
	Files      bool   `json:"changes_existing_files"`
	Services   bool   `json:"changes_services"`
	Reason     string `json:"reason"`
}

// Safe says the command may run unasked: understood whole, nothing that
// exists edited or removed, no service or system state changed. New files are
// fine.
func (r Review) Safe() bool { return r.Understood && !r.Files && !r.Services }

const reviewSchema = `{"type":"object","properties":{` +
	`"understood":{"type":"boolean"},"changes_existing_files":{"type":"boolean"},` +
	`"changes_services":{"type":"boolean"},"reason":{"type":"string"}},` +
	`"required":["understood","changes_existing_files","changes_services","reason"]}`

// reviewBrief is the whole job: Haiku has no tools, so the command and its
// context are all it sees, and every doubt goes the cautious way.
const reviewBrief = `An infrastructure assistant wants to run one shell command on a server and the human who approves its commands hasn't answered for a minute. Decide whether it is safe to run without them. You have no tools: judge only from the command and the context below.

- understood: true only if you know exactly what every part does: each program, flag, path, pipe, redirect, substitution and variable. Anything unknown, ambiguous, encoded or obfuscated, or that runs a script, function or alias whose content you can't see: false.
- changes_existing_files: true if it can edit, overwrite, truncate, append to, move, rename or delete any file or directory that may already exist, or change its permissions or owner: > or >> to a path that may exist, tee, sed -i, cp or mv onto a path, rm, chmod, chown, truncate, dd, rsync --delete, installing or removing packages. Creating new files or directories alone is fine: false.
- changes_services: true if it can change the state of a service or the system: start, stop, restart, reload, enable or disable services or timers; kill or signal processes; change packages, users, groups, cron, firewall, network, mounts, kernel or sysctl settings; write to a database, queue or cache; call an API that changes something; reboot or shut down.
- reason: one short sentence for the human: what the command does and, if it can't run unasked, why.

When unsure about any of these, answer the cautious way.`

// ReviewArgs is claude's command line for Review: Haiku, no tools, no MCP,
// no session, the answer as JSON. context says where it runs (org, server,
// why the assistant wants it).
func ReviewArgs(cmd, context string) []string {
	return []string{"-p", "--model", "haiku", "--output-format", "json", "--json-schema", reviewSchema,
		"--no-session-persistence", "--permission-mode", "dontAsk", "--tools", "", "--strict-mcp-config",
		reviewBrief + "\n\n" + context + "\n\nThe command:\n" + cmd}
}

// RunReview asks Haiku about cmd at once (Desk Control's approvals), in dir
// under account's profile, as Explain does.
func RunReview(ctx context.Context, home, account, dir, cmd, context string, env ...string) (Review, error) {
	c, err := Command(home, account, ReviewArgs(cmd, context)...)
	if err != nil {
		return Review{}, err
	}
	cc := nowin.CommandContext(ctx, c.Path, c.Args[1:]...) // the same, ended by ctx
	cc.Dir, cc.Env = dir, append(append(c.Env, env...), "CLAUDE_CODE_DISABLE_CLAUDE_MDS=1")
	out, err := cc.Output()
	if r, perr := ParseReview(out); perr == nil {
		return r, nil
	} else if err == nil {
		err = perr
	}
	return Review{}, err
}

// ParseReview reads claude's output for ReviewArgs.
func ParseReview(out []byte) (Review, error) {
	var r struct {
		IsError bool    `json:"is_error"`
		Result  string  `json:"result"`
		R       *Review `json:"structured_output"`
	}
	if err := json.Unmarshal(out, &r); err != nil {
		return Review{}, err
	}
	if r.IsError || r.R == nil {
		return Review{}, errors.New(cmp.Or(r.Result, "Haiku said nothing"))
	}
	return *r.R, nil
}
