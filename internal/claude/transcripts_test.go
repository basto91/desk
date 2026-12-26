package claude

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// writeTranscript puts lines as session id's transcript under base's
// projects, made at mod.
func writeTranscript(t *testing.T, base, id string, mod time.Time, lines ...string) string {
	t.Helper()
	dir := filepath.Join(base, "projects", "-home-me-work")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, id+".jsonl")
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(p, mod, mod)
	return p
}

const (
	tUser  = `{"type":"user","cwd":"/home/me/work","entrypoint":"cli","timestamp":"2026-01-02T10:00:00Z","message":{"role":"user","content":"Fix the login bug\nin the API"}}`
	tReply = `{"type":"assistant","cwd":"/home/me/work","timestamp":"2026-01-02T10:00:05Z","message":{"role":"assistant","content":[{"type":"thinking","thinking":"hm"},{"type":"text","text":"Looking."},{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"go test ./...","description":"Run the tests"}}]}}`
	tTitle = `{"type":"ai-title","aiTitle":"Login bug","sessionId":"s"}`
)

func TestTranscriptsListsNewestFirst(t *testing.T) {
	home := t.TempDir()
	base := filepath.Join(home, ".claude")
	now := time.Now()
	writeTranscript(t, base, "old", now.Add(-time.Hour), tUser)
	writeTranscript(t, base, "new", now, tUser, tReply, tTitle)
	got := Transcripts(home, "")
	if len(got) != 2 || got[0].ID != "new" || got[1].ID != "old" {
		t.Fatalf("got %+v", got)
	}
	if got[0].Dir != "/home/me/work" || got[0].Title != "Login bug" || got[0].Prompt != "Fix the login bug\nin the API" {
		t.Errorf("new = %+v", got[0])
	}
	if got[1].Title != "Fix the login bug" { // no name of Claude Code's: the prompt's first line
		t.Errorf("old's title = %q", got[1].Title)
	}
}

func TestTranscriptsSkipsDeskOwnAndEmpty(t *testing.T) {
	home := t.TempDir()
	base := filepath.Join(home, ".claude")
	writeTranscript(t, base, "sdk", time.Now(), strings.Replace(tUser, `"cli"`, `"sdk-cli"`, 1))
	writeTranscript(t, base, "noprompt", time.Now(), tReply, `{"type":"user","cwd":"/home/me/work","message":{"content":"<command-name>/clear</command-name>"}}`)
	writeTranscript(t, base, "nodir", time.Now(), `{"type":"user","message":{"content":"hi"}}`)
	writeTranscript(t, base, "broken", time.Now(), `{not json`)
	if got := Transcripts(home, ""); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestTranscriptsUnderTheProfile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CLAUDE_PROFILE", "")
	writeTranscript(t, filepath.Join(home, ".claude"), "mine", time.Now(), tUser)
	writeTranscript(t, filepath.Join(home, "Secure", "Claudes", "Acme"), "acme", time.Now(), tUser)
	if got := Transcripts(home, "Acme"); len(got) != 1 || got[0].ID != "acme" {
		t.Errorf("Acme's = %+v", got)
	}
	if got := Transcripts(home, "Globex"); len(got) != 1 || got[0].ID != "mine" { // no profile: the default's
		t.Errorf("Globex's = %+v", got)
	}
	if !SessionExists(home, "Acme", "acme") || SessionExists(home, "Acme", "mine") {
		t.Error("SessionExists doesn't look where Transcripts does")
	}
}

func TestTranscriptsTitleFromTheTail(t *testing.T) {
	home := t.TempDir()
	pad := `{"type":"attachment","cwd":"/home/me/work","pad":"` + strings.Repeat("x", 4096) + `"}`
	lines := []string{tUser, tTitle}
	for range 2 * transcriptPeek / len(pad) {
		lines = append(lines, pad)
	}
	lines = append(lines, `{"type":"ai-title","aiTitle":"Login bug, fixed"}`)
	writeTranscript(t, filepath.Join(home, ".claude"), "long", time.Now(), lines...)
	if got := Transcripts(home, ""); len(got) != 1 || got[0].Title != "Login bug, fixed" {
		t.Errorf("got %+v", got)
	}
}

// TestTranscriptsHugeFirstPrompt: a first prompt past transcriptPeek (a
// pasted image) is read whole, not cut and lost.
func TestTranscriptsHugeFirstPrompt(t *testing.T) {
	home := t.TempDir()
	big := `{"type":"user","cwd":"/home/me/work","message":{"content":[{"type":"text","text":"Look at this"},{"type":"image","source":{"data":"` + strings.Repeat("A", 2*transcriptPeek) + `"}}]}}`
	writeTranscript(t, filepath.Join(home, ".claude"), "img", time.Now(), big, tReply, tTitle)
	if got := Transcripts(home, ""); len(got) != 1 || got[0].Prompt != "Look at this" || got[0].Title != "Login bug" {
		t.Errorf("got %+v", got)
	}
}

func TestUserTextBlocks(t *testing.T) {
	for raw, want := range map[string]string{
		`{"content":[{"type":"text","text":"a"},{"type":"image"},{"type":"text","text":"b"}]}`: "a\nb",
		`{"content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}`:               "",
		`{"content":"  <local-command-stdout>x</local-command-stdout>"}`:                       "",
		`{"content":"[Request interrupted by user for tool use]"}`:                             "",
		`{"content":"<div> is cut short"}`:                                                     "<div> is cut short", // the user's own tags are words
		`{"content":"  hello  "}`:                                                              "hello",
		`nope`:                                                                                 "",
	} {
		if got := userText([]byte(raw)); got != want {
			t.Errorf("userText(%s) = %q, want %q", raw, got, want)
		}
	}
}

func TestConversation(t *testing.T) {
	home := t.TempDir()
	side := strings.Replace(tReply, `"type":"assistant"`, `"type":"assistant","isSidechain":true`, 1)
	meta := `{"type":"user","isMeta":true,"message":{"content":"Caveat: hidden"}}`
	result := `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}}`
	p := writeTranscript(t, filepath.Join(home, ".claude"), "s", time.Now(), tUser, meta, tReply, result, side, tTitle, `{broken`)
	got, err := Conversation(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d entries: %+v", len(got), got)
	}
	if got[0].You != "Fix the login bug\nin the API" || !got[0].At.Equal(time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("first = %+v", got[0])
	}
	if got[1].Kind != KindText || got[1].Text != "Looking." {
		t.Errorf("second = %+v", got[1])
	}
	if got[2].Kind != KindTool || got[2].Cmd != "go test ./..." || got[2].Detail != "Run the tests" {
		t.Errorf("third = %+v", got[2])
	}
	if _, ok := readTranscript(filepath.Join(home, "missing.jsonl")); ok {
		t.Error("a missing transcript listed")
	}
	if _, err := Conversation(filepath.Join(home, "missing.jsonl")); err == nil {
		t.Error("a missing transcript read")
	}
}

// TestConversationCompacted: Claude Code's summary of what it compacted
// isn't the user's words, in the conversation or as the first prompt.
func TestConversationCompacted(t *testing.T) {
	home := t.TempDir()
	sum := `{"type":"user","cwd":"/w","isCompactSummary":true,"message":{"content":"This session is being continued from a previous conversation."}}`
	p := writeTranscript(t, filepath.Join(home, ".claude"), "s", time.Now(), sum, tUser, sum, tReply)
	got, _ := Conversation(p)
	if len(got) != 3 || got[0].You != "Fix the login bug\nin the API" || got[1].Text != "Looking." {
		t.Fatalf("got %+v", got)
	}
	if x, ok := readTranscript(p); !ok || x.Prompt != got[0].You {
		t.Fatalf("listed as %q", x.Prompt)
	}
}

// TestConversationRewound: what the user rewound past, in the file still,
// isn't in the conversation.
func TestConversationRewound(t *testing.T) {
	say := func(parent, text string) string {
		return `{"type":"user","parentUuid":"` + parent + `","message":{"content":"` + text + `"}}`
	}
	p := writeTranscript(t, filepath.Join(t.TempDir(), ".claude"), "s", time.Now(),
		say("", "one"), say("a", "two"), say("b", "three"), say("a", "two again"), say("b", "three after"), say("", "last"))
	got, _ := Conversation(p)
	var you []string
	for _, s := range got {
		you = append(you, s.You)
	}
	if want := []string{"one", "two again", "three after", "last"}; !slices.Equal(you, want) {
		t.Fatalf("got %q", you)
	}
}
