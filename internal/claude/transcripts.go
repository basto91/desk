package claude

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Transcripts are Claude Code's own session files,
// <config>/projects/<cwd>/<id>.jsonl: what `claude --resume` reads. desk
// lists them to import a session started outside it (a terminal, an IDE,
// another app) as a card.

// Transcript is one session Claude Code kept.
type Transcript struct {
	ID     string
	Path   string
	Dir    string // the folder it ran in: --resume finds it only from there
	Title  string // Claude Code's own name for it, else its first prompt's line
	Prompt string // its first prompt, whole
	At     time.Time
}

// projectsDir is where org's account keeps its transcripts: its profile's
// projects, else ~/.claude's (as Command runs it).
func projectsDir(home, org string) string {
	if p := Profile(home, org); p != "" {
		return filepath.Join(home, "Secure", "Claudes", p, "projects")
	}
	return filepath.Join(home, ".claude", "projects")
}

// transcriptPeek bounds what Transcripts reads of each file, from each end:
// they grow to tens of megabytes, and the folder and first prompt come
// first, Claude Code's latest name for it last. The line it is in is read
// whole, up to transcriptLine (a prompt with a pasted image runs to
// megabytes).
const (
	transcriptPeek = 256 << 10
	transcriptLine = 32 << 20
)

// Transcripts lists the sessions org's account (its profile's, "" the
// default's) has, newest first. Those desk's own Claudes wrote (`claude -p`
// says its entrypoint is sdk-cli) are left out, as are those without a
// prompt: nothing to go on with.
func Transcripts(home, org string) []Transcript {
	files, _ := filepath.Glob(filepath.Join(projectsDir(home, org), "*", "*.jsonl"))
	var out []Transcript
	for _, f := range files {
		if t, ok := readTranscript(f); ok {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b Transcript) int { return b.At.Compare(a.At) })
	return out
}

// tline is the part of a transcript line desk reads.
type tline struct {
	Type       string          `json:"type"`
	Cwd        string          `json:"cwd"`
	Entrypoint string          `json:"entrypoint"`
	Sidechain  bool            `json:"isSidechain"`
	Meta       bool            `json:"isMeta"`
	Summary    bool            `json:"isCompactSummary"` // Claude Code's own, of what it compacted, as a user message
	Parent     string          `json:"parentUuid"`       // the entry it follows
	AITitle    string          `json:"aiTitle"`
	Timestamp  time.Time       `json:"timestamp"`
	Message    json.RawMessage `json:"message"`
}

// readTranscript reads file's folder, title and first prompt from its ends.
func readTranscript(file string) (Transcript, bool) {
	f, err := os.Open(file)
	if err != nil {
		return Transcript{}, false
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return Transcript{}, false
	}
	t := Transcript{ID: strings.TrimSuffix(filepath.Base(file), ".jsonl"), Path: file, At: fi.ModTime()}
	r := bufio.NewReader(io.LimitReader(f, transcriptLine))
	var n int64
	for n < transcriptPeek { // the line it stops in is whole all the same
		l, err := r.ReadBytes('\n')
		n += int64(len(l))
		var x tline
		if json.Unmarshal(l, &x) == nil {
			if x.Entrypoint == "sdk-cli" {
				return Transcript{}, false
			}
			if t.Dir == "" && x.Cwd != "" {
				t.Dir = x.Cwd
			}
			if t.Prompt == "" && x.Type == "user" && !x.Sidechain && !x.Meta && !x.Summary {
				t.Prompt = userText(x.Message)
			}
			if x.AITitle != "" {
				t.Title = x.AITitle
			}
		}
		if err != nil {
			break
		}
	}
	if fi.Size() > n { // more than the head held: its end too
		tail := make([]byte, min(transcriptPeek, fi.Size()-n))
		if m, _ := f.ReadAt(tail, fi.Size()-int64(len(tail))); m > 0 {
			for _, l := range bytes.Split(tail[:m], []byte("\n")) {
				var x tline
				if json.Unmarshal(l, &x) == nil && x.AITitle != "" {
					t.Title = x.AITitle
				}
			}
		}
	}
	if t.Dir == "" || t.Prompt == "" {
		return Transcript{}, false
	}
	if t.Title == "" {
		t.Title, _, _ = strings.Cut(t.Prompt, "\n")
	}
	return t, true
}

// userText is what the user typed in a transcript's user message: its
// text, not a tool's result, nor what Claude Code wraps in tags (a slash
// command, its output, a reminder).
func userText(raw json.RawMessage) string {
	var m struct {
		Content json.RawMessage `json:"content"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	var s string
	if json.Unmarshal(m.Content, &s) != nil {
		var blocks []struct{ Type, Text string }
		json.Unmarshal(m.Content, &blocks)
		var parts []string
		for _, b := range blocks {
			if b.Type == "text" {
				parts = append(parts, b.Text)
			}
		}
		s = strings.Join(parts, "\n")
	}
	s = strings.TrimSpace(s)
	if wrapped.MatchString(s) {
		return ""
	}
	return s
}

// wrapped is how the user messages Claude Code makes itself start: a slash
// command, its output, a "!" command, a reminder, a background task's end,
// an interrupted turn's note.
var wrapped = regexp.MustCompile(`^(<(command-|local-command-|bash-|system-reminder|task-notification|user-prompt-submit-hook)|\[Request interrupted by user)`)

// Said is one entry of a transcript's conversation: the user's words
// (You), else what Claude wrote or a tool it used, as Parse tells them.
type Said struct {
	At  time.Time
	You string
	Event
}

// Conversation is the main thread of the transcript at path, in order:
// subagents' lines (sidechains) and what isn't text or a tool use left out.
// The file keeps what the user rewound past too: a prompt after the same
// entry as an earlier one takes its place, and that of all since.
func Conversation(path string) ([]Said, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Said
	after := map[string]int{} // where in out the prompt following each entry is
	r := bufio.NewReader(f)
	for {
		l, err := r.ReadBytes('\n')
		var x tline
		if json.Unmarshal(l, &x) == nil && !x.Sidechain {
			switch x.Type {
			case "user":
				if s := userText(x.Message); s != "" && !x.Meta && !x.Summary {
					if i, ok := after[x.Parent]; ok {
						out = out[:i]
						maps.DeleteFunc(after, func(_ string, at int) bool { return at >= i })
					}
					if x.Parent != "" {
						after[x.Parent] = len(out)
					}
					out = append(out, Said{At: x.Timestamp, You: s})
				}
			case "assistant":
				for _, e := range Parse(l) {
					if e.Kind == KindText || e.Kind == KindTool {
						out = append(out, Said{At: x.Timestamp, Event: e})
					}
				}
			}
		}
		if err != nil {
			break
		}
	}
	return out, nil
}
