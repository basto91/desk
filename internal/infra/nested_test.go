package infra

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/lfdominguez/desk/internal/testwait"
)

func TestNestedShell(t *testing.T) {
	for cmd, want := range map[string]bool{
		"sudo -i": true, "sudo -iu www-data": true, "sudo -s": true, "sudo su - www-data": true,
		"sudo -u www-data bash": true, "su -": true, "ssh db1": true, "/bin/bash": true,
		"docker exec -it web sh": true, "doas -s": true,
		"": false, "sudo grep -s x /var/log/syslog": false, "sudo -u www-data ls": false,
		"ls -la": false, "sudo systemctl status nginx": false, "mysql -u root": false,
	} {
		if got := nestedShell(cmd); got != want {
			t.Errorf("%q: %v", cmd, got)
		}
	}
}

// TestNestedInject: a prompt shown while a shell-starting command runs gets
// the integration once and mutes the pane until it comes back marked; any other running command's prompt-like line gets nothing.
func TestNestedInject(t *testing.T) {
	term, r := fakeTermA(t, "web1")
	term.injected, term.c, term.cmd = true, &pos{}, "sudo -i"
	term.emu.Write([]byte("root@web1:~# "))
	term.maybeInject()
	got := readPipeA(r)
	if want := ` printf '\033]6975\007';` + strings.TrimSuffix(shellIntegration, " clear\r") + "\r"; got != want {
		t.Fatalf("typed %q", got)
	}
	if term.mute == nil {
		t.Fatal("not muted")
	}
	term.mute.timer.Stop()
	term.maybeInject()
	if !term.nested {
		t.Error("not marked")
	}
	// another command: a REPL's prompt is left alone
	term, r = fakeTermA(t, "web1")
	term.injected, term.c, term.cmd = true, &pos{}, "mysql -u root"
	term.emu.Write([]byte("mysql> "))
	term.maybeInject()
	r.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	if n, _ := r.Read(make([]byte, 10)); n != 0 || term.nested {
		t.Errorf("typed into mysql: %d", n)
	}
}

// TestNestedMuted: the echo goes, the marks on the way stay, and from the B
// mark on everything shows; the command that started the shell gets no block.
func TestNestedMuted(t *testing.T) {
	term, _ := fakeTermA(t, "web1")
	term.c = &pos{}
	m := &muting{timer: time.AfterFunc(time.Hour, func() {})}
	term.mute = m
	if out := term.muted([]byte(" printf ... long echo")); out != nil {
		t.Errorf("echo shown %q", out)
	}
	if out := term.muted([]byte("\r\n\x1b]6975\x07\x1b]133;D;1\x07\x1b]7;/root\x07root@web1:~# ")); out != nil || term.c != nil {
		t.Errorf("before the B %q, c %v", out, term.c)
	}
	out := term.muted([]byte("\x1b]133;B\x07ls"))
	if want := "\x1b]133;D;1\x07\x1b]7;/root\x07\x1b]133;B\x07ls"; string(out) != want || term.mute != nil {
		t.Errorf("shown %q, still muted %v", out, term.mute != nil)
	}
}

// TestNestedUnmute: a shell that never marks its prompt (dash) shows what it
// printed after nestWait, without the echo when its line ran.
func TestNestedUnmute(t *testing.T) {
	defer func(w time.Duration) { nestWait = w }(nestWait)
	nestWait = time.Millisecond
	for _, ran := range []bool{false, true} {
		term, r := fakeTermA(t, "web1")
		shown := make(chan bool, 1)
		term.notify = func() { shown <- true }
		term.injected, term.c, term.cmd = true, &pos{}, "sudo -u www-data sh"
		term.emu.Write([]byte("$ "))
		term.mu.Lock()
		term.maybeInject()
		readPipeA(r)
		out := "echo"
		if ran {
			out += "\r\n\x1b]6975\x07$ "
		}
		term.muted([]byte(out))
		term.mu.Unlock()
		select {
		case <-shown:
		case <-time.After(testwait.Long):
			t.Fatal("never shown")
		}
		if l := strings.TrimSpace(term.line(0)); ran == strings.Contains(l, "echo") || term.mute != nil {
			t.Errorf("ran %v: %q", ran, l)
		}
	}
	// a stale timer leaves a later muting alone
	term, _ := fakeTermA(t, "web1")
	term.mute = &muting{}
	term.unmute(&muting{})
	if term.mute == nil {
		t.Error("a stale timer unmuted")
	}
}

// TestNestedRealShell: bash started from the pane's bash gets the
// integration in a pane shorter than the typed line, under a prompt of two
// rows; its commands make blocks, the line never shows, what was there stays.
func TestNestedRealShell(t *testing.T) {
	for inner, line := range map[string]string{
		"bash": "env PS1='top\\n\\$ ' bash --norc -i", // a prompt of two rows
		// its own prompt: the default one shows user, host, path and git
		// branch, as wide as the pane on some machines
		"fish": "fish --no-config -C 'function fish_prompt; echo -n \"fish> \"; end' -i",
	} {
		t.Run(inner, func(t *testing.T) { nestedReal(t, inner, line) })
	}
}

func nestedReal(t *testing.T, inner, line string) {
	for _, sh := range []string{"bash", inner} {
		if _, err := exec.LookPath(sh); err != nil {
			t.Skip(sh + " not installed")
		}
	}
	needBash44(t)
	term, err := startCmd("local", exec.Command("bash", "--norc", "-i"), 40, 6, func() {}, paneState{}) // shorter than the typed line
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	wait := func(what string, ok func() bool) {
		for end := time.Now().Add(testwait.Long); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if ok() {
				return
			}
		}
		t.Fatalf("timed out waiting for %s; screen:\n%s", what, term.Screen().Text)
	}
	wait("prompt", term.AtPrompt)
	term.Run("echo before", 10*time.Second)
	wait("prompt", term.AtPrompt)
	outer := term.cursorLine()
	if outer == "" {
		t.Fatal("no outer prompt to tell the nested one from")
	}
	term.Input([]byte(line + "\r"))
	if inner == "bash" { // fish 4 marks its own prompts: nothing to type (fish 3 gets it typed)
		wait("the nested shell's integration", func() bool { term.mu.Lock(); defer term.mu.Unlock(); return term.nested })
	}
	// AtPrompt alone holds from the line's Enter until bash's C mark, and
	// again while the typed integration is muted: wait for a prompt that
	// isn't the outer one (nor the line typed after it), unmuted
	wait("the nested prompt", func() bool {
		term.mu.Lock()
		defer term.mu.Unlock()
		return term.idle() && term.mute == nil && !strings.HasPrefix(term.cursorLineLocked(), outer)
	})
	if r := term.Run("echo inside", 10*time.Second); !strings.Contains(r.Text, "inside") {
		t.Fatalf("run in the nested shell: %q", r.Text)
	}
	if bs := term.Blocks(); bs[len(bs)-1].Cmd != "echo inside" {
		t.Errorf("blocks: %+v", bs)
	}
	if s := term.Unwrapped(); len(term.Find("__desk")) > 0 || len(term.Find("6975")) > 0 || len(term.Find("before")) == 0 || inner == "bash" && !strings.Contains(s, "top\n$ echo inside") {
		t.Errorf("text:\n%s", s)
	}
}

// cursorLine is the text of the row the cursor is on.
func (t *Term) cursorLine() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.cursorLineLocked()
}

func (t *Term) cursorLineLocked() string {
	p := t.emu.CursorPosition()
	return strings.TrimRight(t.line(t.emu.ScrollbackLen()+p.Y), " ")
}
