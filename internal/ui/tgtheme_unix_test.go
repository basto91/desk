//go:build unix

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestTgReadRegular: a FIFO or a link to a device is refused before it's
// read: one would block, the other never end.
func TestTgReadRegular(t *testing.T) {
	dir := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe.tmpl"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/dev/zero", filepath.Join(dir, "zero.tmpl")); err != nil {
		t.Fatal(err)
	}
	_, errs := tgLoadThemes(dir)
	for _, name := range []string{"pipe", "zero"} {
		if !strings.Contains(errs[name], "not a regular file") {
			t.Errorf("%s: %q", name, errs[name])
		}
	}
}
