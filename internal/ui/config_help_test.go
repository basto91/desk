package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/lfdominguez/desk/internal/docs"
	"github.com/lfdominguez/desk/internal/links"
	"github.com/lfdominguez/desk/internal/testwait"
)

// TestCfgHelp: every part has a "?", and every one of them names a page
// and section the compiled docs have, so the links can't rot.
func TestCfgHelp(t *testing.T) {
	for _, p := range append(append([]cfgPart{removePart}, deskParts...), orgParts...) {
		if cfgHelp[p.key] == "" {
			t.Errorf("part %s has no help", p.key)
		}
	}
	for _, c := range cfgKinds {
		if cfgHelp["kind."+c.key] == "" {
			t.Errorf("kind %s has no help", c.key)
		}
	}
	for key, ref := range cfgHelp {
		if _, err := docs.Page(ref); err != nil {
			t.Errorf("%s: %v", key, err)
		}
	}
	if got := docsURL("orgs/settings#ide"); got != "https://desk.domivega.com/orgs/settings/#ide" {
		t.Errorf("docsURL = %s", got)
	}
	if got := docsURL("reference/keys"); got != "https://desk.domivega.com/reference/keys/" {
		t.Errorf("docsURL = %s", got)
	}
}

// waitFrames runs frames until ok, failing after testwait.Long.
func waitFrames(t *testing.T, h *harness, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(testwait.Long); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("no %s", what)
		}
		h.frame()
	}
}

// settingsAt opens the settings on Acme's accounts with a new account of
// kind open; opened is what the browser was asked to open.
func settingsAt(t *testing.T, kind string) (h *harness, e *cfgEntry, opened *[]string) {
	h = newHarness(t)
	h.size = image.Pt(1300, 900)
	opened = &[]string{}
	was := openURL
	openURL = func(s string) { *opened = append(*opened, s) }
	t.Cleanup(func() { openURL = was })
	h.clickButton("tbSettings")
	h.clickButton("cfgAdd" + kind)
	return h, h.u.cfg.entries[len(h.u.cfg.entries)-1], opened
}

// TestCfgHelpOpens: a part's "?" and a token's Create token open the browser.
func TestCfgHelpOpens(t *testing.T) {
	h, e, opened := settingsAt(t, "github")
	h.clickButton("cfgHelp:accounts")
	h.clickButton(fmt.Sprintf("cfg%p", e) + "tokpage")
	want := []string{"https://desk.domivega.com/orgs/settings/#accounts", "https://github.com/settings/tokens/new?scopes=repo,read:org&description=desk"}
	if got := *opened; strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("opened %v, want %v", got, want)
	}
}

// TestTokenPage: each kind's page, a self-hosted server's own.
func TestTokenPage(t *testing.T) {
	for kind, want := range map[string]string{
		"github":    "https://ghe.example.com/settings/tokens/new?scopes=repo,read:org&description=desk",
		"gitlab":    "https://gitlab.example.com/-/user_settings/personal_access_tokens?name=desk&scopes=api,read_user",
		"linear":    "https://linear.app/settings/account/security",
		"jira":      "https://id.atlassian.com/manage-profile/security/api-tokens",
		"bitbucket": "https://id.atlassian.com/manage-profile/security/api-tokens",
		"nagios":    "",
	} {
		e := newEntry(kind, map[string]any{"host": "ghe.example.com", "url": "https://gitlab.example.com/"})
		if got := tokenPage(e); got != want {
			t.Errorf("%s: %s, want %s", kind, got, want)
		}
	}
	if got := tokenPage(newEntry("gitlab", map[string]any{})); !strings.HasPrefix(got, "https://gitlab.com/") {
		t.Errorf("gitlab.com: %s", got)
	}
}

// TestOAuthFor: off without a client id or on a server of one's own.
func TestOAuthFor(t *testing.T) {
	defer func(g, l string) { githubClientID, gitlabClientID = g, l }(githubClientID, gitlabClientID)
	githubClientID, gitlabClientID = "", ""
	for _, kind := range []string{"github", "gitlab"} {
		if _, _, why, ok := oauthFor(newEntry(kind, map[string]any{})); !ok || !strings.Contains(why, "isn't set up") {
			t.Errorf("%s without a client id: %q %v", kind, why, ok)
		}
	}
	githubClientID, gitlabClientID = "gh", "gl"
	for _, c := range []struct {
		kind string
		raw  map[string]any
		on   bool
	}{
		{"github", map[string]any{}, true},
		{"github", map[string]any{"host": "github.com"}, true},
		{"github", map[string]any{"host": "ghe.example.com"}, false},
		{"gitlab", map[string]any{}, true},
		{"gitlab", map[string]any{"url": "https://gitlab.com/"}, true},
		{"gitlab", map[string]any{"url": "https://gitlab.example.com"}, false},
	} {
		o, _, why, ok := oauthFor(newEntry(c.kind, c.raw))
		if !ok || (why == "") != c.on || o.ClientID == "" {
			t.Errorf("%s %v: %q %v", c.kind, c.raw, why, ok)
		}
	}
	if _, _, _, ok := oauthFor(newEntry("jira", map[string]any{})); ok {
		t.Error("Jira has a sign-in")
	}
}

// TestOAuthSignIn: the button shows the code with Copy and Open, then the
// token lands in the account's own token, In desk.toml.
func TestOAuthSignIn(t *testing.T) {
	defer func(g string) { githubClientID = g }(githubClientID)
	defer func(s, w any) {
		oauthStart = s.(func(context.Context, links.OAuth) (links.Device, error))
		oauthWait = w.(func(context.Context, links.OAuth, links.Device) (string, error))
	}(oauthStart, oauthWait)
	githubClientID = "cid"
	tok, asked := make(chan string), make(chan bool)
	oauthStart = func(_ context.Context, o links.OAuth) (links.Device, error) {
		<-asked // held, so a frame draws "Asking GitHub for a code…"
		if o.ClientID != "cid" {
			t.Errorf("client id %q", o.ClientID)
		}
		return links.Device{Code: "dc", User: "ABCD-1234", URL: "https://github.com/login/device"}, nil
	}
	oauthWait = func(ctx context.Context, _ links.OAuth, d links.Device) (string, error) {
		select {
		case s := <-tok:
			return s, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	h, e, opened := settingsAt(t, "github")
	id := fmt.Sprintf("cfg%p", e)
	h.clickButton(id + "oauth")
	d := h.u.cfg
	if d.oauth == nil || d.oauth.dev.User != "" {
		t.Fatalf("not asking: %+v", d.oauth)
	}
	close(asked)
	waitFrames(t, h, "code", func() bool { return d.oauth != nil && d.oauth.dev.User == "ABCD-1234" })
	h.clickButton(id + "oauthopen")
	if got := *opened; len(got) != 1 || got[0] != "https://github.com/login/device" {
		t.Errorf("opened %v", got)
	}
	h.clickButton(id + "oauthcopy")
	tok <- "gho_secret"
	waitFrames(t, h, "token", func() bool { return d.oauth == nil })
	if e.src["."] != srcFile || e.text("..token") != "gho_secret" {
		t.Errorf("token %d %q", e.src["."], e.text("..token"))
	}
}

// TestOAuthSignInFails: an error shows on the card and Close clears it;
// a sign-in waiting is cancelled by Cancel, and none starts while off.
func TestOAuthSignInFails(t *testing.T) {
	defer func(g string) { githubClientID = g }(githubClientID)
	defer func(s, w any) {
		oauthStart = s.(func(context.Context, links.OAuth) (links.Device, error))
		oauthWait = w.(func(context.Context, links.OAuth, links.Device) (string, error))
	}(oauthStart, oauthWait)
	githubClientID = ""
	h, e, _ := settingsAt(t, "github")
	id := fmt.Sprintf("cfg%p", e)
	d := h.u.cfg
	h.clickButton(id + "oauth")
	if d.oauth != nil {
		t.Fatal("a sign-in started without a client id")
	}
	githubClientID = "cid"
	oauthStart = func(context.Context, links.OAuth) (links.Device, error) {
		return links.Device{}, errors.New("device_flow_disabled")
	}
	h.clickButton(id + "oauth")
	waitFrames(t, h, "error", func() bool { return d.oauth != nil && strings.Contains(d.oauth.err, "device_flow_disabled") })
	h.clickButton(id + "oauthx")
	if d.oauth != nil {
		t.Fatal("Close kept the sign-in")
	}
	started := make(chan struct{})
	oauthStart = func(context.Context, links.OAuth) (links.Device, error) { return links.Device{User: "WXYZ"}, nil }
	oauthWait = func(ctx context.Context, _ links.OAuth, _ links.Device) (string, error) {
		close(started)
		<-ctx.Done()
		return "", ctx.Err()
	}
	h.clickButton(id + "oauth")
	<-started
	waitFrames(t, h, "code", func() bool { return d.oauth != nil && d.oauth.dev.User == "WXYZ" })
	r := d.oauth
	h.clickButton(id + "oauthx")
	h.frame()
	if d.oauth != nil || r.err != "" {
		t.Errorf("Cancel: %v %q", d.oauth, r.err)
	}
	if (*oauthRun)(nil).sig() != "" {
		t.Error("nil run has a sig")
	}
}

// TestIDECopy: the IDE part's Copy copies the snippet.
func TestIDECopy(t *testing.T) {
	h, _, _ := settingsAt(t, "github")
	h.clickButton(navID(navRow{o: cfgFolders, sub: "ide"}))
	h.clickButton("cfgACPCopy")
	if h.u.toast != "ACP agent settings copied" {
		t.Errorf("toast %q", h.u.toast)
	}
}

// TestACPSnippet: the IDE part's snippet is JSON with the command and acp.
func TestACPSnippet(t *testing.T) {
	var v struct {
		Servers map[string]struct {
			Command string
			Args    []string
		} `json:"agent_servers"`
	}
	if err := json.Unmarshal([]byte(acpSnippet("/home/me/bin/desk")), &v); err != nil {
		t.Fatal(err)
	}
	if s := v.Servers["desk"]; s.Command != "/home/me/bin/desk" || len(s.Args) != 1 || s.Args[0] != "acp" {
		t.Errorf("snippet %+v", v)
	}
	if acpCommand() == "" {
		t.Error("no command")
	}
}
