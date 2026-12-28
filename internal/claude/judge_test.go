package claude

import (
	"slices"
	"testing"
)

// TestVerdict: only a plain "run" lets a command go; anything broken is an error.
func TestVerdict(t *testing.T) {
	for out, run := range map[string]bool{
		`{"structured_output":{"verdict":"run","reason":"Reads a log."}}`:   true,
		`{"structured_output":{"verdict":"ask","reason":"Deletes a pod."}}`: false,
		`{"structured_output":{"reason":"?"}}`:                              false,
	} {
		if v, err := ParseVerdict([]byte(out)); err != nil || v.Run() != run || v.Reason == "" {
			t.Errorf("%s: %+v %v", out, v, err)
		}
	}
	for _, out := range []string{``, `{}`, `{"is_error":true,"result":"limit","structured_output":{"verdict":"run"}}`} {
		if v, err := ParseVerdict([]byte(out)); err == nil || v.Run() {
			t.Errorf("%q: %+v, no error", out, v)
		}
	}
	args := JudgeArgs("df -h", "Server: web1\n")
	if args[len(args)-1] != "Server: web1\n\nThe command:\ndf -h" || !slices.Contains(args, "haiku") || !slices.Contains(args, "--strict-mcp-config") {
		t.Errorf("args %q", args)
	}
}
