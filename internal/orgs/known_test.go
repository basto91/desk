package orgs

import (
	"reflect"
	"testing"
)

// TestKnown: desk.toml's and settings.toml's keys, through lists, maps and
// embedded tables; anything else isn't one.
func TestKnown(t *testing.T) {
	for _, x := range []struct {
		settings bool
		key      string
		want     bool
	}{
		{false, "git.worktrees", true},
		{false, "jira.0.url", true},
		{false, "jira.0.token_env", true}, // the embedded Secret
		{false, "jira.0.status.Done", true},
		{false, "jira.0.projects.1", true},
		{false, "vault.0.password.token", true},
		{false, "servers.file", true},
		{false, "jira.x.url", false},
		{false, "git.worktree", false},
		{false, "git.worktrees.on", false},
		{true, "folder.0.path", true},
		{true, "telegram.token", true},
		{true, "telegram.chat_id", true}, // Phone, embedded with its Secret
		{true, "telegram.api_hash", true},
		{true, "telegram.orgs.Acme.mirror", true},
		{true, "ide.zed", true},
		{true, "git.worktrees", false},
	} {
		if got := Known(x.settings, x.key); got != x.want {
			t.Errorf("Known(%v, %q) = %v", x.settings, x.key, got)
		}
	}
	if p := reflect.TypeFor[*Config](); !known(p, []string{"git", "worktrees"}) || known(p, []string{"x"}) {
		t.Error("through a pointer")
	}
}
