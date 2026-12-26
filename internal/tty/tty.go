// Package tty runs a program in a pseudo-terminal: a Unix PTY (creack/pty)
// or, on Windows, a ConPTY. What desk's local terminals (internal/term, the
// infra panes) and sshtest's real shells start their programs in.
package tty

import "sync"

// Queue is what was typed to a program and is still on its way, in order.
// A program that isn't reading (macOS's PTYs hold 1 KB, Linux's 4) blocks a
// write, and one that is itself blocked on its output waits for whoever
// reads that: a reader that types too, or that needs a lock held while
// typing, would wait forever.
type Queue struct {
	mu   sync.Mutex
	buf  []byte
	busy bool // a goroutine is sending buf
}

// Write queues b for send and returns at once; what a failed send leaves is
// dropped (the program is gone).
func (q *Queue) Write(b []byte, send func([]byte) (int, error)) (int, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.buf = append(q.buf, b...)
	if !q.busy {
		q.busy = true
		go q.run(send)
	}
	return len(b), nil
}

func (q *Queue) run(send func([]byte) (int, error)) {
	for {
		q.mu.Lock()
		b := q.buf
		q.buf = nil
		q.busy = len(b) > 0
		q.mu.Unlock()
		if len(b) == 0 {
			return
		}
		send(b)
	}
}

// Write types b to the program, without waiting for it to read.
func (p *PTY) Write(b []byte) (int, error) { return p.q.Write(b, p.write) }

// Wait blocks until the program ended and is its exit code, -1 when it was
// signaled or the status is unknown (a nil ProcessState says -1).
func (p *PTY) Wait() int {
	st, _ := p.wait()
	return st.ExitCode()
}

// Pid is the program's process.
func (p *PTY) Pid() int { return p.p.Pid }
