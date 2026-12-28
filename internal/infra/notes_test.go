package infra

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestTermShell: OSC 6976 names the shell at the prompt, the latest report
// wins, and the pane list Claude gets says it.
func TestTermShell(t *testing.T) {
	term, _ := fakeTermA(t, "web1")
	term.emu.RegisterOscHandler(6976, term.oscShell)
	if term.Shell() != "" || shellSaid(term) != "" {
		t.Fatal("a shell before any report")
	}
	term.emu.WriteString("\x1b]6976;fish\x07")
	if term.Shell() != "fish" {
		t.Fatalf("shell %q", term.Shell())
	}
	term.emu.WriteString("\x1b]6976;bash\x07\x1b]6976\x07") // sudo -i into bash; an empty report changes nothing
	tab := &Tab{org: "Acme"}
	tab.panes = []*Pane{{id: 1, term: term, name: "web1"}}
	tab.term = term
	r := tab.callTool(toolCall{Name: "screen", Args: json.RawMessage(`{"pane":9}`)})
	if !strings.Contains(r.Text, "pane 1 on web1: idle prompt, shell bash, the user's focus") {
		t.Errorf("panes: %q", r.Text)
	}
	for _, s := range []string{"6976;bash", "6976;zsh", "6976;fish"} {
		if !strings.Contains(shellIntegration, s) {
			t.Errorf("shellIntegration lacks %q", s)
		}
	}
	if !strings.Contains(psIntegration, "6976;powershell") {
		t.Error("psIntegration names no shell")
	}
}

// TestNotesPinnedNeverCut: pinned lines always go whole, the dated log
// fills the rest with its newest lines.
func TestNotesPinnedNeverCut(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	long := "- 2026-01-01 oldest\n" + strings.Repeat("- 2026-01-02 old note\n", maxNotes/20) + "- 2026-01-03 newest\n"
	write(t, notesPath("Acme", "web-01"), "## Pinned\n- Login shell is fish\n\n"+long)
	got := (&Tab{org: "Acme"}).notesFor("web-01")
	if !strings.HasPrefix(got, "<notes server=\"web-01\">\n## Pinned\n- Login shell is fish\n\n…\n- 2026-01-02") ||
		!strings.HasSuffix(got, "- 2026-01-03 newest\n</notes>\n") || strings.Contains(got, "oldest") || len(got) > maxNotes+60 {
		t.Errorf("notes: %d %q…", len(got), got[:min(120, len(got))])
	}
}

// TestNotesPinnedCap: pinned lines past maxPinned are cut, keeping the first.
func TestNotesPinnedCap(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	write(t, notesPath("Acme", "web-01"), "## Pinned\n- first\n"+strings.Repeat("- pinned filler\n", maxPinned/10)+"- 2026-01-03 dated\n")
	got := (&Tab{org: "Acme"}).notesFor("web-01")
	if !strings.Contains(got, "## Pinned\n- first\n") || !strings.Contains(got, "…\n\n- 2026-01-03 dated\n") || len(got) > maxPinned+100 {
		t.Errorf("notes: %d %q", len(got), got)
	}
	if (&Tab{org: "Acme"}).notesFor("web-02") != "" {
		t.Error("notes for a server without any")
	}
	write(t, notesPath("Acme", "web-03"), "## Pinned\n")
	if (&Tab{org: "Acme"}).notesFor("web-03") != "" {
		t.Error("notes for a file with only the heading")
	}
}

// TestEditNotes: add, pin, replace (dated today, pinned stays pinned),
// remove, and old matching none or several lines.
func TestEditNotes(t *testing.T) {
	p := filepath.Join(t.TempDir(), "servers", "web-01.md")
	today := time.Now().Format("2006-01-02")
	step := func(old, text string, pin bool, did, want string) {
		t.Helper()
		got, err := editNotes(p, old, text, pin)
		b, _ := os.ReadFile(p)
		if err != nil || got != did || string(b) != want {
			t.Fatalf("%q %q %v: %q %v\n%s", old, text, pin, got, err, b)
		}
	}
	step("", "nginx  in\n/srv/nginx", false, "noted", "- "+today+" nginx in /srv/nginx\n")
	step("", "Login shell is fish", true, "pinned", "## Pinned\n- Login shell is fish\n\n- "+today+" nginx in /srv/nginx\n")
	step("", "Debian 12", true, "pinned", "## Pinned\n- Login shell is fish\n- Debian 12\n\n- "+today+" nginx in /srv/nginx\n")
	step("shell is", "Login shell is fish 3", false, "replaced", "## Pinned\n- Login shell is fish 3\n- Debian 12\n\n- "+today+" nginx in /srv/nginx\n")
	step("/srv/nginx", "nginx in /etc/nginx", false, "replaced", "## Pinned\n- Login shell is fish 3\n- Debian 12\n\n- "+today+" nginx in /etc/nginx\n")
	step("Debian", "", false, "removed", "## Pinned\n- Login shell is fish 3\n\n- "+today+" nginx in /etc/nginx\n")
	step("/etc/nginx", "nginx lives in /etc/nginx", true, "replaced", "## Pinned\n- Login shell is fish 3\n- nginx lives in /etc/nginx\n\n")
	if _, err := editNotes(p, "absent", "x", false); err == nil || !strings.Contains(err.Error(), "no note contains") {
		t.Errorf("no match: %v", err)
	}
	if _, err := editNotes(p, "- ", "x", false); err == nil || !strings.Contains(err.Error(), "2 notes contain") {
		t.Errorf("two matches: %v", err)
	}
	if _, err := editNotes(p, "", " ", false); err == nil || err.Error() != "empty note" {
		t.Errorf("empty: %v", err)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
	if es, _ := os.ReadDir(filepath.Dir(p)); len(es) != 1 {
		t.Errorf("temp files left: %v", es)
	}
}

// TestNotesFileMoves: an org's notes live in its .desk/servers, an older
// state-dir file moves there once and never over one already there; a tab
// without an infra dir keeps the old place.
func TestNotesFileMoves(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	org := filepath.Join(t.TempDir(), "Acme")
	dir := filepath.Join(org, infraDir)
	write(t, notesPath(org, "web-01"), "- 2026-01-01 old fact\n")
	p := notesFile(org, dir, "web-01")
	if b, _ := os.ReadFile(p); p != filepath.Join(org, ".desk", "servers", "web-01.md") || string(b) != "- 2026-01-01 old fact\n" {
		t.Fatalf("moved to %s: %q", p, b)
	}
	if _, err := os.Stat(notesPath(org, "web-01")); err == nil {
		t.Error("the old file stayed")
	}
	write(t, notesPath(org, "web-01"), "- 2026-01-02 stale copy\n")
	notesFile(org, dir, "web-01")
	if b, _ := os.ReadFile(p); string(b) != "- 2026-01-01 old fact\n" {
		t.Errorf("overwritten: %q", b)
	}
	if got := notesFile("Acme", "", "web-01"); got != notesPath("Acme", "web-01") {
		t.Errorf("no infra dir: %s", got)
	}
	tab := &Tab{org: org, dir: dir, panes: []*Pane{{id: 1, name: "web-02"}}}
	tab.panes[0].term, _ = fakeTermA(t, "web-02")
	if r := tab.callTool(toolCall{Name: "note", Args: json.RawMessage(`{"text":"Login shell is fish","pin":true}`)}); r.Text != "pinned for web-02" {
		t.Fatalf("note: %+v", r)
	}
	if b, _ := os.ReadFile(filepath.Join(org, ".desk", "servers", "web-02.md")); string(b) != "## Pinned\n- Login shell is fish\n\n" {
		t.Errorf("pinned: %q", b)
	}
}
