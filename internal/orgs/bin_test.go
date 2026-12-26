package orgs

import (
	"os"
	"strings"
	"testing"
)

// TestBinDays: 30 until set, 0 (never) kept as set, below 0 as 0, the rest
// of the settings untouched.
func TestBinDays(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("DESK_ROOT", t.TempDir())
	if BinDays() != 30 {
		t.Fatalf("default %d", BinDays())
	}
	SaveUserMCP(true)
	if err := SaveBinDays(7); err != nil || BinDays() != 7 {
		t.Fatalf("saved: %v %d", err, BinDays())
	}
	if !UserMCP() {
		t.Fatal("the rest went")
	}
	if SaveBinDays(-3); BinDays() != 0 {
		t.Fatalf("below 0: %d", BinDays())
	}
	if raw, _ := os.ReadFile(SettingsFile()); !strings.Contains(string(raw), "[bin]\n  days = 0") {
		t.Fatalf("file:\n%s", raw)
	}
	os.WriteFile(SettingsFile(), []byte("[bin]\ndays = -2\n"), 0o600)
	if BinDays() != 0 {
		t.Fatalf("by hand below 0: %d", BinDays())
	}
	if !Known(true, "bin.days") {
		t.Fatal("bin.days unknown to config_set")
	}
}

// TestBinDaysRead: a settings.toml that doesn't read is an error, not 30.
func TestBinDaysRead(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("DESK_ROOT", t.TempDir())
	if n, err := BinDaysRead(); err != nil || n != 30 {
		t.Fatalf("no file: %d %v", n, err)
	}
	SaveBinDays(0)
	if n, err := BinDaysRead(); err != nil || n != 0 {
		t.Fatalf("set: %d %v", n, err)
	}
	os.WriteFile(SettingsFile(), []byte("[bin\ndays = 0\n"), 0o600)
	if _, err := BinDaysRead(); err == nil {
		t.Fatal("a broken file read")
	}
	if BinDays() != 30 {
		t.Fatal("BinDays")
	}
}
