package sshtest

import (
	"bufio"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/lfdominguez/desk/internal/testwait"
)

func dial(t *testing.T, s *Server) *ssh.Client {
	t.Helper()
	c, err := ssh.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", s.Port), &ssh.ClientConfig{
		User: "me", Auth: []ssh.AuthMethod{ssh.Password("pw")}, HostKeyCallback: ssh.InsecureIgnoreHostKey()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func session(t *testing.T, c *ssh.Client) *ssh.Session {
	t.Helper()
	s, err := c.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestRepliesFirst: exec, shell and subsystem reply before what they start
// runs, so one that ends at once never closes the channel under its reply.
func TestRepliesFirst(t *testing.T) {
	c := dial(t, New(t, Opts{Password: "pw"}))
	for range 20 {
		if out, err := session(t, c).Output("pty"); err != nil || string(out) != "nopty\n" {
			t.Fatalf("exec: %q %v", out, err)
		}
	}
	s := session(t, c)
	if err := s.RequestPty("xterm", 24, 80, nil); err != nil {
		t.Fatal(err)
	}
	in, _ := s.StdinPipe()
	out, _ := s.StdoutPipe()
	if err := s.Shell(); err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(out)
	if l, _ := r.ReadString('\n'); l != "pty xterm 80x24\n" {
		t.Fatalf("shell: %q", l)
	}
	io.WriteString(in, "exit 3\n")
	if err := s.Wait(); err == nil || err.(*ssh.ExitError).ExitStatus() != 3 {
		t.Fatalf("shell exit: %v", err)
	}
	s = session(t, c)
	out, _ = s.StdoutPipe()
	if err := s.RequestSubsystem("echo"); err != nil {
		t.Fatal(err)
	}
	if l, _ := bufio.NewReader(out).ReadString('\n'); l != "subsystem echo\n" {
		t.Fatalf("echo: %q", l)
	}
	if err := session(t, c).RequestSubsystem("sftp"); err != nil {
		t.Fatal(err)
	}
}

// lines collects what a session prints, for the waits below.
type lines struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *lines) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lines) has(s string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Contains(l.b.String(), s)
}

// TestRealWindowChange: a window-change that comes before the PTY sizes it
// (sshd's way), and one after resizes it; for exec and shell alike.
func TestRealWindowChange(t *testing.T) {
	if _, err := exec.LookPath("stty"); err != nil {
		t.Skip("no stty")
	}
	srv := New(t, Opts{Password: "pw", Real: true, Dir: t.TempDir(), Shell: []string{"sh", "-c", "while read x; do stty size; done"}})
	c := dial(t, srv)
	start := func(shell bool) (*ssh.Session, io.Writer, *lines) {
		s := session(t, c)
		if err := s.RequestPty("xterm", 24, 80, nil); err != nil {
			t.Fatal(err)
		}
		if err := s.WindowChange(30, 100); err != nil { // before the shell: no PTY yet
			t.Fatal(err)
		}
		in, _ := s.StdinPipe()
		out := &lines{}
		s.Stdout = out
		if shell {
			if err := s.Shell(); err != nil {
				t.Fatal(err)
			}
		} else if err := s.Start("stty size"); err != nil {
			t.Fatal(err)
		}
		return s, in, out
	}
	wait := func(what string, out *lines, poke func()) {
		t.Helper()
		for end := time.Now().Add(testwait.Long); !out.has(what); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("no %q", what)
			}
			poke()
		}
	}
	s, _, out := start(false)
	wait("30 100", out, func() {})
	s.Wait()

	s, in, out := start(true)
	wait("30 100", out, func() { io.WriteString(in, "\n") })
	s.WindowChange(40, 120) // with the PTY there
	wait("40 120", out, func() { io.WriteString(in, "\n") })
	s.Close()
}
