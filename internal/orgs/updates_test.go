package orgs

import (
	"os"
	"strings"
	"testing"
)

// TestUpdateCheck: on with no settings.toml or no [updates]; off saved as
// check = false and read back; the other settings keep it; on again leaves
// it out; config_set knows the key.
func TestUpdateCheck(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if !UpdateCheck() {
		t.Fatal("no settings: off")
	}
	if err := SaveUpdateCheck(false); err != nil || UpdateCheck() {
		t.Fatalf("saved off: %v %v", err, UpdateCheck())
	}
	if b, _ := os.ReadFile(SettingsFile()); !strings.Contains(string(b), "[updates]") || !strings.Contains(string(b), "check = false") {
		t.Fatalf("file:\n%s", b)
	}
	if err := SaveUserMCP(true); err != nil || UpdateCheck() {
		t.Fatalf("SaveUserMCP lost it: %v", err)
	}
	if err := SaveUpdateCheck(true); err != nil || !UpdateCheck() {
		t.Fatalf("saved on: %v", err)
	}
	if b, _ := os.ReadFile(SettingsFile()); strings.Contains(string(b), "check") {
		t.Fatalf("on is the default, written anyway:\n%s", b)
	}
	if !Known(true, "updates.check") {
		t.Fatal("config_set doesn't know updates.check")
	}
}
