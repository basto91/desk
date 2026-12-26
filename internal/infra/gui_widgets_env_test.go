package infra

// gui_widgets_test.go's helpers that build on every OS: notes_test.go uses
// them too.

import "testing"

// wEnv points every state, config and runtime dir at a temp dir.
func wEnv(t *testing.T) {
	t.Helper()
	for _, v := range []string{"XDG_STATE_HOME", "XDG_CONFIG_HOME", "XDG_RUNTIME_DIR"} {
		t.Setenv(v, t.TempDir())
	}
}

// wUI is a window with a driver nobody runs: its actions queue in d.in.
func wUI(t *testing.T) *ui {
	t.Helper()
	wEnv(t)
	u := newUI(&driver{in: make(chan any, 256)}, guiLayout{}, func() {})
	u.org = "Acme"
	return u
}
