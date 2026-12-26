package ui

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/docs"
	"github.com/lfdominguez/desk/internal/links"
	"github.com/lfdominguez/desk/internal/orgs"
	"github.com/lfdominguez/desk/internal/testwait"
)

// TestWizards: wizard() lists every script, one line each; each script's
// config_set and secret_ask keys are ones desk reads, its secret_ask
// targets ones secret_ask takes, and its docs links resolve.
func TestWizards(t *testing.T) {
	files, _ := fs.Glob(wizardFS, "wizards/*.md")
	if len(files) != len(wizardNames) {
		t.Fatalf("%d files for %d wizards", len(files), len(wizardNames))
	}
	list, err := wizardText("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wizardText("nonesuch"); err == nil || !strings.Contains(err.Error(), "quick_start") {
		t.Errorf("no such wizard: %v", err)
	}
	set := regexp.MustCompile(`config_set\((org, )?"([^"]+)"`)
	ask := regexp.MustCompile(`secret_ask\((org, )?"([^"]+)"`)
	ref := regexp.MustCompile(`Docs: (\S+)`)
	key := func(k string) string { // the scripts' placeholders as a real key
		segs := strings.Split(k, ".")
		for i, s := range segs {
			if s == "N" {
				segs[i] = "0"
			}
		}
		return strings.ReplaceAll(strings.Join(segs, "."), "<Org>", "Acme")
	}
	for _, n := range wizardNames {
		if !strings.Contains(list, "- "+n+": ") {
			t.Errorf("%s not listed", n)
		}
		s, err := wizardText(strings.ToUpper(n))
		if err != nil || !strings.Contains(s, "AskUserQuestion") {
			t.Fatalf("%s: %v", n, err)
		}
		for _, m := range set.FindAllStringSubmatch(s, -1) {
			if !orgs.Known(m[1] == "", key(m[2])) {
				t.Errorf("%s: config_set %s isn't a key desk reads", n, m[2])
			}
		}
		for _, m := range ask.FindAllStringSubmatch(s, -1) {
			org := map[bool]string{true: "Acme"}[m[1] != ""]
			if err := secretTarget(org, key(m[2])); err != nil || !orgs.Known(org == "", key(m[2])+".token") {
				t.Errorf("%s: secret_ask %s: %v", n, m[2], err)
			}
		}
		refs := ref.FindAllStringSubmatch(s, -1)
		if len(refs) == 0 {
			t.Errorf("%s cites no docs", n)
		}
		for _, m := range refs {
			if _, err := docs.Page(m[1]); err != nil {
				t.Errorf("%s: docs %s: %v", n, m[1], err)
			}
		}
	}
}

// TestSetupStatus: setup_status says what is set up and what is missing,
// never a token.
func TestSetupStatus(t *testing.T) {
	h := newHarness(t)
	h.orgToml("Acme", "[[github]]\nowners = [\"globex-org\"]\ntoken = \"s3cret\"\n[[jira]]\nurl = \"https://globex.atlassian.net\"\n[git]\nworktrees = true\n")
	s, ok := h.tool("desk:", "setup_status", `{}`)
	for _, want := range []string{"Claude login: not checked yet", "Search folders (desk's default: none set): ", "(depth 2)", "Organizations: Acme, Globex",
		"- Acme (", "GitHub globex-org (token), Jira https://globex.atlassian.net (no token)", "servers: this machine only", "worktrees on", "workflow off",
		"Telegram: no bot token; your account for setup: no app api_id", "IDE: Zed and ACP editors off", "Cards on the board: 0"} {
		if !ok || !strings.Contains(s, want) {
			t.Errorf("no %q in\n%s", want, s)
		}
	}
	if strings.Contains(s, "s3cret") {
		t.Fatal("a token in the status")
	}
	h.u.cl.profiles = map[string]clProfile{"": {}, "acme": {"Acme", claude.NotLoggedIn}}
	orgs.SaveSettingsRaw(map[string]any{"telegram": map[string]any{"token_env": "X", "chat_id": 5, "api_id": 7, "orgs": map[string]any{"Acme": map[string]any{"mirror": "full"}}}})
	h.orgToml("Globex", "not toml =")
	s, _ = h.tool("desk:", "setup_status", `{}`)
	for _, want := range []string{"Claude login: default account: signed in; Acme's profile: not logged in.", "bot token set, paired", "not logged in; mirrored: Acme full", "its desk.toml doesn't read"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in\n%s", want, s)
		}
	}
}

// secretCall runs secret_ask off the UI goroutine, pumping frames until its
// box opens; the result comes on the channel.
func secretCall(h *harness, args string) chan string {
	h.t.Helper()
	out := make(chan string, 1)
	go func() { s, _ := h.u.cardTool("desk:", "secret_ask", []byte(args)); out <- s }()
	h.pumpUntil("the secret box", func() bool { return h.u.secret != nil })
	h.frame()
	return out
}

// secretResult waits for a secret_ask's answer, pumping frames.
func secretResult(h *harness, out chan string) string {
	h.t.Helper()
	var s string
	h.pumpUntil("secret_ask's answer", func() bool {
		select {
		case s = <-out:
			return true
		default:
			return false
		}
	})
	return s
}

// TestSecretAsk: secret_ask opens a masked box in the Desk agent's floating
// card; Save writes the token in the account's own table, its other source
// gone, and Claude hears only that it was saved; Cancel saves nothing;
// targets that aren't a secret's, a second box and the phone are refused.
func TestSecretAsk(t *testing.T) {
	h := newHarness(t)
	h.orgToml("Acme", "[[github]]\nowners = [\"globex-org\"]\ntoken_env = \"OLD\"\n")
	out := secretCall(h, `{"org":"acme","key":"github.0","label":"Acme's GitHub token"}`)
	if !h.u.float.open || !h.has("Acme's GitHub token") || !h.hasButton("float:secPage") || h.hasButton("float:secOAuth") {
		t.Fatal("no box in the floating card")
	}
	if s, ok := h.tool("desk:", "secret_ask", `{"org":"Acme","key":"jira.0","label":"x"}`); ok || !strings.Contains(s, "open already") {
		t.Errorf("a second box: %s", s)
	}
	if h.u.secret.ed.Mask != '•' {
		t.Error("not masked")
	}
	h.u.secret.ed.SetText("ghp_typed")
	h.clickButton("float:secSave")
	if s := secretResult(h, out); !strings.HasPrefix(s, "Saved") || strings.Contains(s, "ghp_typed") {
		t.Fatalf("told Claude %q", s)
	}
	c, _ := orgs.Load(h.u.root, "Acme")
	if h.u.secret != nil || len(c.GitHub) != 1 || c.GitHub[0].Token != "ghp_typed" || c.GitHub[0].TokenEnv != "" || c.GitHub[0].Owners[0] != "globex-org" {
		t.Fatalf("saved %+v", c.GitHub)
	}

	out = secretCall(h, `{"key":"telegram","label":"The bot's token"}`) // settings.toml's, by Enter
	h.u.secret.ed.SetText("123:abc")
	h.u.secret.focus = true
	h.frame()
	h.send(press(key.NameReturn, 0))
	if s := secretResult(h, out); !strings.HasPrefix(s, "Saved") || orgs.PhoneSettings().Token != "123:abc" {
		t.Fatalf("telegram: %q %+v", s, orgs.PhoneSettings())
	}

	out = secretCall(h, `{"org":"Acme","key":"jira.0","label":"Jira"}`) // a new entry, cancelled
	h.u.secret.ed.SetText("never")
	h.clickButton("float:secCancel")
	if s := secretResult(h, out); !strings.HasPrefix(s, "Cancelled") {
		t.Fatalf("cancel: %q", s)
	}
	if c, _ := orgs.Load(h.u.root, "Acme"); len(c.Jira) != 0 {
		t.Fatalf("saved on cancel %+v", c.Jira)
	}

	out = secretCall(h, `{"org":"Acme","key":"jira.0","label":"Jira"}`) // Esc in its field cancels too
	h.u.secret.focus = true
	h.frame()
	h.send(press(key.NameEscape, 0))
	if s := secretResult(h, out); !strings.HasPrefix(s, "Cancelled") {
		t.Fatalf("esc: %q", s)
	}
	out = secretCall(h, `{"org":"Acme","key":"jira.0","label":"Jira"}`) // and Start fresh
	h.u.deskForget()
	if s := secretResult(h, out); !strings.HasPrefix(s, "Cancelled") {
		t.Fatalf("forget: %q", s)
	}
	for _, args := range []string{`{"org":"Acme","key":"github.0.token","label":"x"}`, `{"key":"sentry","label":"x"}`, `{"org":"Nowhere","key":"github.0","label":"x"}`, `{"org":"Acme","key":"vault.x.password","label":"x"}`} {
		if s, ok := h.tool("desk:", "secret_ask", args); ok || s == "" {
			t.Errorf("%s: %v %s", args, ok, s)
		}
	}
	h.u.phone = &phoneState{gnAsked: true}
	if s, ok := h.tool("desk:", "secret_ask", `{"org":"Acme","key":"github.0","label":"x"}`); ok || !strings.Contains(s, "desk's window only") {
		t.Errorf("from the phone: %s", s)
	}
	h.u.phone = nil
	if s := h.u.deskAsk(&claude.Request{Tool: "mcp__desk__secret_ask", Input: json.RawMessage(`{"org":"Acme","key":"github.0","label":"Acme's GitHub token"}`)}); s != "Ask you for Acme's GitHub token (saved as github.0 in Acme's desk.toml, never shown to Claude)" {
		t.Errorf("permission line %q", s)
	}
	if s := h.u.deskAsk(&claude.Request{Tool: "mcp__desk__secret_ask", Input: json.RawMessage(`{"key":"telegram"}`)}); !strings.Contains(s, "a secret (saved as telegram in desk's settings.toml") {
		t.Errorf("permission line %q", s)
	}
}

// TestSecretAskWaits: a box nobody answers closes after secretWait, saving
// nothing.
func TestSecretAskWaits(t *testing.T) {
	h := newHarness(t)
	replace(t, &secretWait, time.Millisecond)
	if s, ok := h.tool("desk:", "secret_ask", `{"org":"Acme","key":"github.0","label":"x"}`); !ok || !strings.HasPrefix(s, "No answer") || h.u.secret != nil {
		t.Fatalf("%v %s", ok, s)
	}
}

// TestSecretSignIn: where a build can sign in, the box's Sign in runs the
// device flow and saves the token it gives.
func TestSecretSignIn(t *testing.T) {
	h := newHarness(t)
	replace(t, &githubClientID, "client")
	replace(t, &oauthStart, func(context.Context, links.OAuth) (links.Device, error) {
		return links.Device{User: "ABCD-1234", URL: "https://github.com/login/device"}, nil
	})
	got := make(chan string)
	replace(t, &oauthWait, func(ctx context.Context, _ links.OAuth, _ links.Device) (string, error) {
		select {
		case tok := <-got:
			return tok, nil
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(testwait.Long):
			return "", context.DeadlineExceeded
		}
	})
	out := secretCall(h, `{"org":"Acme","key":"github.0","label":"GitHub"}`)
	h.clickButton("float:secOAuth")
	h.pumpUntil("the code", func() bool { return h.has("ABCD-1234") })
	got <- "gho_signed"
	if s := secretResult(h, out); !strings.HasPrefix(s, "Saved: the user signed in") || strings.Contains(s, "gho_signed") {
		t.Fatalf("told %q", s)
	}
	if c, _ := orgs.Load(h.u.root, "Acme"); len(c.GitHub) != 1 || c.GitHub[0].Token != "gho_signed" {
		t.Fatalf("saved %+v", c.GitHub)
	}
}

// TestSetupDesk: the palette's Set up desk and the Desk agent's empty
// session's button open its floating card and ask for the quick start.
func TestSetupDesk(t *testing.T) {
	h := newHarness(t)
	var fakes []*fakeClaude
	replace(t, &startClaude, func(o claude.Options, on func(claude.Event)) (session, error) {
		fk := &fakeClaude{opts: o, on: on}
		fakes = append(fakes, fk)
		return fk, nil
	})
	h.u.openPalette()
	items := h.u.palItems()
	i := slices.IndexFunc(items, func(p *palItem) bool { return p.id == "act:setup" })
	if i < 0 {
		t.Fatal("not in the palette")
	}
	h.u.pal = nil
	items[i].run()
	if !h.u.float.open || len(fakes) != 1 || !strings.Contains(fakes[0].prompts[0], setupAsk) {
		t.Fatalf("open %v, claudes %d", h.u.float.open, len(fakes))
	}
	h.u.deskForget()
	h.frame()
	if !h.hasButton("float:pnSetup") {
		t.Fatal("no Set up desk in the empty Desk agent")
	}
	h.clickButton("float:pnSetup")
	if len(fakes) != 2 || !strings.Contains(fakes[1].prompts[0], setupAsk) {
		t.Fatalf("the button: %d claudes", len(fakes))
	}
}

// TestSecretNotSaved: a desk.toml that doesn't read keeps the box open with
// why; Show unmasks; Create token opens the account's own server.
func TestSecretNotSaved(t *testing.T) {
	h := newHarness(t)
	opened := ""
	replace(t, &openURL, func(s string) { opened = s })
	h.orgToml("Acme", "[[github]]\nhost = \"git.example.com\"\n")
	out := secretCall(h, `{"org":"Acme","key":"github.0","label":"GitHub"}`)
	h.clickButton("float:secPage")
	if !strings.HasPrefix(opened, "https://git.example.com/") {
		t.Errorf("Create token opened %q", opened)
	}
	h.clickButton("float:secShow")
	if h.u.secret.ed.Mask != 0 {
		t.Error("Show left it masked")
	}
	h.clickButton("float:secSave") // nothing typed
	if h.u.secret == nil || h.u.secret.err != "" {
		t.Fatal("an empty secret was taken")
	}
	h.orgToml("Acme", "not toml =")
	h.u.secret.ed.SetText("ghp_typed")
	h.clickButton("float:secSave")
	if h.u.secret == nil || h.u.secret.err == "" || !h.has("Not saved: "+h.u.secret.err) {
		t.Fatal("a failed save closed the box or said nothing")
	}
	h.clickButton("float:secCancel")
	if s := secretResult(h, out); !strings.HasPrefix(s, "Cancelled") {
		t.Fatalf("told %q", s)
	}
}

// TestSecretSignInFails: a sign-in that fails, or whose token can't be
// saved, says so in the box, which stays open; its button then opens the
// page the code goes on.
func TestSecretSignInFails(t *testing.T) {
	h := newHarness(t)
	opened := ""
	replace(t, &openURL, func(s string) { opened = s })
	replace(t, &githubClientID, "client")
	replace(t, &oauthStart, func(context.Context, links.OAuth) (links.Device, error) {
		return links.Device{User: "ABCD-1234", URL: "https://github.com/login/device"}, nil
	})
	replace(t, &oauthWait, func(context.Context, links.OAuth, links.Device) (string, error) { return "", links.ErrDenied })
	out := secretCall(h, `{"org":"Acme","key":"github.0","label":"GitHub"}`)
	h.clickButton("float:secOAuth")
	h.pumpUntil("the refusal", func() bool { return h.u.secret.oerr != "" })
	h.frame()
	if !h.has("Sign-in with GitHub failed: " + h.u.secret.oerr) {
		t.Fatalf("not told: %q", h.u.secret.oerr)
	}
	h.clickButton("float:secOAuth")
	if opened != "https://github.com/login/device" {
		t.Errorf("opened %q", opened)
	}
	oauthWait = func(context.Context, links.OAuth, links.Device) (string, error) { return "gho_signed", nil }
	h.orgToml("Acme", "not toml =")
	h.u.secretSignIn(h.u.secret)
	h.pumpUntil("the failed save", func() bool { return h.u.secret.oerr != "" })
	h.clickButton("float:secCancel")
	if s := secretResult(h, out); !strings.HasPrefix(s, "Cancelled") {
		t.Fatalf("told %q", s)
	}
}

// TestSetupStatusAccounts: every kind of account is named with where it
// is, and search folders with their switches.
func TestSetupStatusAccounts(t *testing.T) {
	h := newHarness(t)
	h.orgToml("Acme", "[[gitlab]]\nurl = \"https://gitlab.example.com\"\n[[linear]]\nworkspace = \"acme\"\n[[bitbucket]]\nworkspace = \"acme-bb\"\n"+
		"[[nagios]]\nurl = \"https://nagios.example.com\"\ntoken_env = \"X\"\n[[vault]]\nname = \"main\"\nkind = \"bitwarden\"\n")
	os.WriteFile(filepath.Join(h.u.root, "Acme", ".desk", "ssh_config"), []byte("Host web1\n  HostName 192.0.2.1\n"), 0o600)
	os.MkdirAll(filepath.Join(h.u.root, "Initech"), 0o755)
	orgs.List(h.u.root) // scans again
	s, _ := h.tool("desk:", "setup_status", `{}`)
	for _, want := range []string{"GitLab https://gitlab.example.com (no token)", "Linear acme (no token)", "Bitbucket acme-bb (no token)",
		"Nagios https://nagios.example.com (token)", "vault main", "servers: 1 in ", "folders that could be one: Initech"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in\n%s", want, s)
		}
	}
	orgs.SaveFolders([]orgs.Folder{{Path: h.u.root, Depth: 1, All: true, Root: true}})
	if s, _ = h.tool("desk:", "setup_status", `{}`); !strings.Contains(s, "(depth 1, every subfolder, the folder is an org)") {
		t.Errorf("search folder in\n%s", s)
	}
}
