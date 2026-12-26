package infra

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/lfdominguez/desk/internal/testwait"
)

// TestBigPaste: a paste past what the kernel holds, into a program that
// answers as it reads, goes through whole: typing never waits with the lock
// the output needs.
func TestBigPaste(t *testing.T) {
	needSh(t)
	term, err := startCmd("local", exec.Command("sh", "-c", "stty raw -echo; printf ready; cat"), 80, 24, func() {}, paneState{})
	if err != nil {
		t.Fatal(err)
	}
	has := func(s string) {
		t.Helper()
		done := make(chan bool)
		go func() { // the lock itself may be what's stuck
			for end := time.Now().Add(testwait.Long); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
				if len(term.Find(s)) > 0 {
					done <- true
					return
				}
			}
			done <- false
		}()
		select {
		case ok := <-done:
			if !ok {
				t.Fatalf("no %q", s)
			}
		case <-time.After(testwait.Long + 5*time.Second):
			t.Fatalf("stuck before %q", s)
		}
	}
	has("ready")
	go term.Paste(strings.Repeat("0123456789abcdef", 1<<14) + "the-end")
	has("the-end")
	term.Close()
}
