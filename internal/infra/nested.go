package infra

import (
	"bytes"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// shells are the programs whose prompt nestedShell looks for.
var shells = []string{"su", "bash", "zsh", "fish", "sh", "ash", "dash", "ksh"}

// nestedShell says cmd starts another interactive shell (sudo -i, su -,
// sudo -u www-data bash, ssh host, docker exec -it c sh), which comes up
// without the integration the pane's own shell got.
func nestedShell(cmd string) bool {
	f := strings.Fields(cmd)
	if len(f) == 0 {
		return false
	}
	if f[0] == "ssh" {
		return true
	}
	flags := f[0] == "sudo" || f[0] == "doas"
	for _, w := range f[1:] {
		if slices.Contains(shells, path.Base(w)) {
			return true
		}
		if !strings.HasPrefix(w, "-") {
			flags = false // past sudo's own options: the command's are its business
		} else if flags && !strings.HasPrefix(w, "--") && strings.ContainsAny(w, "is") {
			return true // sudo -i, -s, -iu
		}
	}
	return slices.Contains(shells, path.Base(f[0]))
}

// nestMark is what the nested line prints first: its echo ends there.
var nestMark = []byte("\x1b]6975\x07")

// bMark is the integration's prompt mark (bash, zsh and fish alike).
var bMark = []byte("\x1b]133;B\x07")

// oscSeq is one OSC sequence, BEL or ST ended.
var oscSeq = regexp.MustCompile("\x1b\\][^\x07\x1b]*(?:\x07|\x1b\\\\)")

// nestWait is how long a nested shell has to come back marked before what
// it printed is shown as it is (a shell the integration doesn't know: dash).
var nestWait = 3 * time.Second

// muting holds a nested shell's output from the integration typed into it
// to its first marked prompt.
type muting struct {
	buf    []byte
	marked bool // nestMark seen: buf is what came after it
	timer  *time.Timer
}

// promptLine is the row the cursor is at, or the one above when that is
// empty and the one above full: a prompt as wide as the pane (fish cuts its
// own to fit) leaves the cursor on the next line. n is its absolute line.
// Caller holds mu.
func (t *Term) promptLine() (l string, n int) {
	p := t.emu.CursorPosition()
	n = t.emu.ScrollbackLen() + p.Y
	l = strings.TrimRight(t.line(n), " ")
	if l == "" && p.Y > 0 {
		if up := strings.TrimRight(t.line(n-1), " "); ansi.StringWidth(up) >= t.emu.Width()-1 {
			return up, n - 1
		}
	}
	return l, n
}

// maybeNested types the integration into a shell a running command started,
// once its prompt shows, so its commands become blocks too. Nothing it
// prints reaches the screen until its new prompt's B mark (muted): the echo
// of the line and the prompt drawn again are dropped, their marks kept, so
// the B lands at the end of the prompt already there, however many rows the
// prompt or the line take. Caller holds mu.
func (t *Term) maybeNested() {
	if t.c == nil || t.nested || t.emu.IsAltScreen() || !nestedShell(t.cmd) {
		return
	}
	l, _ := t.promptLine()
	if strings.HasPrefix(l, "PS ") || !slices.ContainsFunc(promptEnd, func(e string) bool { return strings.HasSuffix(l, e) }) {
		return
	}
	t.nested = true
	m := &muting{}
	m.timer = time.AfterFunc(nestWait, func() { t.unmute(m) })
	t.mute = m
	io.WriteString(t.pty, ` printf '\033]6975\007';`+strings.TrimSuffix(shellIntegration, " clear\r")+"\r")
}

// muted takes the program's output while a nested shell is muted and
// returns what reaches the screen: nothing until the B mark, then the marks
// that came on the way and everything from the B on. Caller holds mu.
func (t *Term) muted(data []byte) []byte {
	m := t.mute
	m.buf = append(m.buf, data...)
	if !m.marked {
		i := bytes.Index(m.buf, nestMark)
		if i < 0 {
			return nil
		}
		m.buf, m.marked = m.buf[i+len(nestMark):], true
		t.c = nil // the command that started the shell has no end to show: no block
	}
	i := bytes.Index(m.buf, bMark)
	if i < 0 {
		return nil
	}
	m.timer.Stop()
	t.mute = nil
	return append(bytes.Join(oscSeq.FindAll(m.buf[:i], -1), nil), m.buf[i:]...)
}

// unmute shows what a nested shell printed when its mark never came.
func (t *Term) unmute(m *muting) {
	t.mu.Lock()
	if t.mute != m {
		t.mu.Unlock()
		return
	}
	t.mute = nil
	t.emu.Write(m.buf)
	t.ver.Add(1)
	t.mu.Unlock()
	if t.notify != nil {
		t.notify()
	}
}
