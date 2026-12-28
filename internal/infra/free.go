package infra

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/lfdominguez/desk/internal/claude"
)

// freeRein says the organization's [approvals] free_rein is on: commands run
// unasked unless Haiku reads one as removing something or changing how the
// remote side behaves (freeWhy).
func (o *orgConfig) freeRein() bool { return o != nil && o.Approvals.FreeRein }

// judgeWait is how long a command waits for Haiku before the user is asked.
const judgeWait = 45 * time.Second

// ranTold is how many of a pane's last commands Haiku hears of.
const ranTold = 8

// judgeCmd asks Haiku about cmd under free rein, from dir under its account (a
// var tests replace).
var judgeCmd = func(ctx context.Context, dir, cmd, context string) (claude.Verdict, error) {
	out, err := askHaiku(ctx, dir, claude.JudgeArgs(cmd, context))
	if v, perr := claude.ParseVerdict(out); perr == nil {
		return v, nil
	} else if err == nil {
		err = perr
	}
	return claude.Verdict{}, err
}

// freeWhy has Haiku read a, stopped by desk's word lists, Claude's own label
// or Claude Code's classifier: "" when it removes nothing and changes nothing
// that was there, else why the user is asked. No answer asks the user. It
// blocks: never on the model's goroutine.
func (t *Tab) freeWhy(a *approval) string {
	ctx, cancel := context.WithTimeout(context.Background(), judgeWait)
	defer cancel()
	v, err := judgeCmd(ctx, t.dir, a.cmd, t.reviewContext(a)+t.ranContext())
	switch {
	case err != nil:
		return "Haiku couldn't check it: " + firstLine(err.Error(), 200)
	case !v.Run():
		a.review = cmp.Or(v.Reason, "it may remove or change something") // read once: [approvals] review leaves it to the user
		return "Haiku: " + a.review
	}
	audit(auditEntry{Org: t.org, Group: t.group, Host: t.paneName(a.pane), Event: "approval", By: "haiku", Cmd: a.cmd, Verdict: "approved"})
	return ""
}

// ranContext is the last commands Claude ran in t's panes, so Haiku can tell
// the assistant's own debug pod or temp file from what was there before.
func (t *Tab) ranContext() string {
	t.mu.Lock()
	panes := slices.Clone(t.panes)
	t.mu.Unlock()
	var b strings.Builder
	for _, p := range panes {
		if p.term == nil {
			continue
		}
		var ran []string
		for _, bl := range p.term.Blocks() {
			if bl.ByClaude {
				ran = append(ran, fmt.Sprintf("- on %s (exit %d): %s\n", p.name, bl.Exit, firstLine(bl.Cmd, 300)))
			}
		}
		b.WriteString(strings.Join(ran[max(0, len(ran)-ranTold):], ""))
	}
	if b.Len() == 0 {
		return ""
	}
	return "Already run by the assistant, oldest first:\n" + b.String()
}

// judgedMsg is Haiku's read of a command Claude Code's classifier blocked in
// an organization with free rein (why, "" = run it).
type judgedMsg struct {
	tab *Tab
	a   *approval
	why string
}

// judged runs a blocked command Haiku let go, as if the user had approved it;
// any other waits for the user. Model goroutine.
func (m *model) judged(msg judgedMsg) tea.Cmd {
	t, a := msg.tab, msg.a
	if !slices.Contains(m.tabs, t) {
		return nil // closed meanwhile
	}
	t.await(a)
	if msg.why == "" {
		n := len(t.pending) - 1
		t.pending = append([]*approval{a}, t.pending[:n]...) // answer takes the first
		return m.answerAs(t, keyOf("y"), "free rein")
	}
	a.why = msg.why
	if m.elsewhere(t) {
		desktopNotify("Approval needed · "+t.name, a.cmd)
	}
	return nil
}

// destructive spots commands that remove, destroy or stop something, or touch
// what keeps a machine reachable. ponytail: a word list, not a shell parser;
// it errs towards asking (a "grep halt" asks too).
var destructive = regexp.MustCompile(`(?i)\b(rm|rmdir|unlink|shred|wipefs|mkfs\S*|fdisk|sfdisk|parted|dd|truncate|userdel|groupdel|deluser|delgroup|reboot|shutdown|poweroff|halt|kill|pkill|killall)\b` +
	`|\bsystemctl\s+(?:--\S+\s+)*(stop|restart|disable|mask|kill|reboot|poweroff|halt|isolate)\b|\bservice\s+\S+\s+(stop|restart)\b` +
	`|\b(apt|apt-get|yum|dnf|zypper|apk|pacman|snap|pip3?|npm|gem|brew)\s+(?:-\S+\s+)*(remove|purge|autoremove|uninstall|erase|del|-R\S*)\b` +
	`|\bdocker\s+(?:compose\s+)?(?:\S+\s+)?(rm|rmi|kill|stop|down|prune)\b|\bkubectl\s+(?:\S+\s+)*?(delete|drain|cordon|replace\s+--force)\b` +
	`|\bhelm\s+(uninstall|delete|rollback)\b|\b(terraform|tofu)\s+(?:-\S+\s+)*(destroy|apply|import|state\s+rm)\b|\bpulumi\s+(destroy|up)\b` +
	`|\b(aws|gcloud|az|doctl)\b.*\b(delete|terminate|remove|rm|purge|destroy)\b` +
	`|\bgit\s+(reset\s+--hard|clean|push\b.*(\s-f\b|--force))|\bcrontab\s+-r\b|\bfind\b.*\s-delete\b` +
	`|\biptables\s+(?:-t\s+\S+\s+)?-[FXD]|\bnft\s+(flush|delete)\b|\bufw\s+(delete|reset|disable)\b` +
	`|\b(drop|truncate)\s+(table|database|schema|index|user|role)\b|\bdelete\s+from\b|\bflushall\b|\bflushdb\b`)

// overwrite is a redirection that replaces a file (> but not >>), /dev/null aside.
var overwrite = regexp.MustCompile(`(?:^|[^0-9&>])>\s*([^&\s>][^\s;|&]*)`)

// critical says why a command that calls itself a read isn't taken at its
// word ("" = it is): it names what removes or stops something, or overwrites a
// file.
func critical(cmd string) string {
	if m := destructive.FindString(cmd); m != "" {
		return "may remove or stop something: " + strings.TrimSpace(m)
	}
	for _, m := range overwrite.FindAllStringSubmatch(cmd, -1) {
		if m[1] != "/dev/null" {
			return "overwrites " + m[1]
		}
	}
	return ""
}

// runWhy is why the run tool doesn't run cmd at once ("" = it does). Under
// free rein gate then has Haiku read it (freeWhy) before the user is asked.
func runWhy(o *orgConfig, effect, cmd string) string {
	why := needsApproval(effect, cmd)
	if why == "" && o.freeRein() {
		return critical(cmd)
	}
	return why
}

// keysWhy is why send_keys asks: anything not read, or under free rein only
// what Claude marks critical.
func keysWhy(o *orgConfig, effect string) string {
	switch {
	case effect == "critical":
		return "Claude marked these keys as critical"
	case effect != "read" && !o.freeRein():
		return "Claude marked these keys as a write"
	}
	return ""
}

// freeReinPrompt tells the infra Claude how free rein changes its approvals;
// "" when off.
func freeReinPrompt(o *orgConfig) string {
	if !o.freeRein() {
		return ""
	}
	return "\n\nFREE REIN is on for this organization: your run calls go through without the user's approval as long as they " +
		"remove nothing and change nothing in how the remote side behaves. A small model reads each one that isn't plainly a read, " +
		"and the user is asked only when it removes something or changes what was there (configs, services, workloads, data, access). " +
		"Investigate freely: debug pods, port-forwards, temp files and long pipelines don't ask, and neither does cleaning up what you made. " +
		"Keep a change apart from the reading around it, so only the change waits. send_keys goes unasked unless effect is \"critical\": " +
		"mark it so when the keys remove something, kill a process or confirm a drop. Label effects honestly, look before you change, " +
		"keep backups of what you edit, and say what you did. File edits and secrets still ask."
}
