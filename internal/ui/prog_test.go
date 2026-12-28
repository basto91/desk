package ui

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/testtmp"
	"github.com/lfdominguez/desk/internal/tgbot"
)

// TestMain doubles as the programs tests run in terminals (prog), so they
// need no shell, on any OS.
func TestMain(m *testing.M) {
	if steps := os.Getenv("DESK_UI_PROG"); steps != "" {
		var s []string
		json.Unmarshal([]byte(steps), &s)
		os.Exit(runProg(s))
	}
	if s, ok := os.LookupEnv("DESK_UI_FAKE_" + strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")); ok {
		os.Exit(fakeScript(s, os.Args[1:])) // fakeBin's program, on Windows
	}
	fakeDir, _ = testtmp.Dir("desk-ui-fakes")
	// Never the user's folders, even for a write after a test's own t.Setenv
	// is undone: the infra workspace's last session save, past Close's wait,
	// once replaced the real session.json with a test's tabs.
	state, _ := testtmp.Dir("desk-ui-state")
	for _, v := range []string{"XDG_STATE_HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME"} {
		os.Setenv(v, state)
	}
	tgbot.Gap = func(int64) time.Duration { return 0 } // the fake Telegram takes everything at once
	tgbot.All = 0
	nameCard = func(context.Context, string, string, string, string, ...string) (claude.Naming, error) { return claude.Naming{}, nil } // never a real Haiku
	titleIdle = 0                                                                                                  // a card rests at once
	infraReview = func(context.Context, string, string, string, string, string, ...string) (claude.Review, error) {
		return claude.Review{}, errors.New("no Haiku in tests")
	}
	// A -cover test binary run without GOCOVERDIR (qa mutate's runs) would
	// end each prog with a warning on its terminal.
	var cover string
	if os.Getenv("GOCOVERDIR") == "" {
		cover, _ = testtmp.Dir("desk-ui-cover")
		os.Setenv("GOCOVERDIR", cover)
	}
	code := m.Run()
	os.RemoveAll(fakeDir)
	os.RemoveAll(state)
	if cover != "" {
		os.RemoveAll(cover)
	}
	os.Exit(code)
}

// prog is the test binary running steps, in order: "out:text" prints
// text, "read" waits for a line, "cat" copies its input to its output,
// "raw" does too in raw mode (no echo, no line editing: what a TUI sees),
// "exit:n" ends with n, "code:x" reads a line and ends with 0 when it's x,
// else says the login failed and ends with 1.
func prog(steps ...string) *exec.Cmd {
	j, _ := json.Marshal(steps)
	c := exec.Command(os.Args[0])
	c.Env = append(os.Environ(), "DESK_UI_PROG="+string(j))
	return c
}

func runProg(steps []string) int {
	in := bufio.NewReader(os.Stdin)
	for _, st := range steps {
		what, arg, _ := strings.Cut(st, ":")
		switch what {
		case "out":
			fmt.Print(arg)
		case "read":
			in.ReadString('\n')
		case "cat":
			io.Copy(os.Stdout, in)
		case "raw": // what a TUI does: keys as they come, shown by the program (ESC as ^[)
			term.MakeRaw(os.Stdin.Fd())
			buf := make([]byte, 64)
			for {
				n, err := os.Stdin.Read(buf)
				if err != nil {
					return 0
				}
				os.Stdout.WriteString(strings.ReplaceAll(string(buf[:n]), "\x1b", "^["))
			}
		case "exit":
			n, _ := strconv.Atoi(arg)
			return n
		case "code":
			if l, _ := in.ReadString('\n'); strings.TrimSpace(l) == arg {
				return 0
			}
			fmt.Println("Login failed: That code wasn't accepted.")
			return 1
		}
	}
	return 0
}
