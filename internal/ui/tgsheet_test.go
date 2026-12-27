package ui

import (
	"strings"
	"testing"

	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/links"
)

// TestLinkLabel: each link's field says what it is.
func TestLinkLabel(t *testing.T) {
	for kind, want := range map[string]string{links.KindJira: "Ticket", links.KindGitHubIssue: "Ticket", links.KindGitLabMR: "PR",
		links.KindGitLabCommit: "Commit", links.KindGitHubCommit: "Commit", "": "Link"} {
		if got := linkLabel(kanban.Link{Kind: kind}); got != want {
			t.Fatalf("%q: %q, want %q", kind, got, want)
		}
	}
}

// TestSessionWords: nothing before a turn; the context only with a window.
func TestSessionWords(t *testing.T) {
	c := &kanban.Card{}
	if s := sessionWords(c); s != "" {
		t.Fatalf("%q", s)
	}
	c.Session = kanban.Session{Turns: 1, Cost: 0.25}
	if s := sessionWords(c); s != "$0.25 · 1 turns" {
		t.Fatalf("%q", s)
	}
}

// TestTgEsc: a token is masked though escaping would split it.
func TestTgEsc(t *testing.T) {
	if s := tgEsc("use ghp_" + strings.Repeat("a", 36)); strings.Contains(s, "aaaa") || !strings.Contains(s, "redacted") {
		t.Fatalf("%q", s)
	}
}
