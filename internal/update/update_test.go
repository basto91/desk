package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestNewer: dated tags compare number by number; a dev build never hears
// of one; a nightly compares by its date; a tag of another shape is never newer.
func TestNewer(t *testing.T) {
	for _, c := range []struct {
		cur, tag string
		want     bool
	}{
		{"2026.12.08", "2026.12.20", true},
		{"2026.12.08", "2026.12.08.1", true},
		{"2026.12.08.1", "2026.12.08.2", true},
		{"2026.12.08.2", "2026.12.08.10", true},
		{"2026.12.08", "2027.01.01", true},
		{"2026.12.08", "2026.12.08", false},
		{"2026.12.08.1", "2026.12.08", false},
		{"2026.12.20", "2026.12.08", false},
		{"2026.12.08~git1a2b3c4", "2026.12.08", false},
		{"2026.12.08~git1a2b3c4", "2026.12.08.1", true},
		{"2026.12.08~git1a2b3c4", "2026.12.09", true},
		{"2026.12.09~git1a2b3c4", "2026.12.08", false},
		{"dev", "2026.12.08", false},
		{"dev-1a2b3c4", "2026.12.08", false},
		{"dev-1a2b3c4-dirty", "2099.01.01", false},
		{"", "2026.12.08", false},
		{"2026.12.08", "nightly", false},
		{"2026.12.08", "v2026.12.09", false},
		{"2026.12.08", "2026.12", false},
		{"2026.12.08", "2026.12.09.1.1", false},
		{"2026.12.08", "2026.12.-9", false},
		{"2026.12.08", "", false},
	} {
		if got := Newer(c.cur, c.tag); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.cur, c.tag, got, c.want)
		}
	}
}

// serve points API at a server answering status and body; it returns
// what the request asked for.
func serve(t *testing.T, status int, body string) *http.Request {
	t.Helper()
	var got http.Request
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = *r
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	old := API
	API = s.URL
	t.Cleanup(func() { API = old })
	return &got
}

const release = `{"tag_name":"2026.12.20","html_url":"https://github.com/acme/desk/releases/tag/2026.12.20",
 "assets":[{"name":"desk-2026.12.20-x86_64.AppImage","browser_download_url":"https://github.com/acme/desk/releases/download/2026.12.20/desk-2026.12.20-x86_64.AppImage"},
 {"name":"desk-2026.12.20-macos.zip","browser_download_url":"https://github.com/acme/desk/releases/download/2026.12.20/desk-2026.12.20-macos.zip"}]}`

// TestLatest: the release's tag, page and macOS zip, asked as GitHub's JSON.
func TestLatest(t *testing.T) {
	req := serve(t, 200, release)
	r, err := Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := Release{Tag: "2026.12.20", Page: "https://github.com/acme/desk/releases/tag/2026.12.20",
		MacZip: "https://github.com/acme/desk/releases/download/2026.12.20/desk-2026.12.20-macos.zip"}
	if r != want {
		t.Fatalf("got %+v", r)
	}
	if a := req.Header.Get("Accept"); a != "application/vnd.github+json" {
		t.Fatalf("Accept %q", a)
	}
}

// TestLatestNoZip: a release without the macOS zip still names itself.
func TestLatestNoZip(t *testing.T) {
	serve(t, 200, `{"tag_name":"2026.12.20","html_url":"https://github.com/acme/desk/releases/tag/2026.12.20","assets":[]}`)
	r, err := Latest(context.Background())
	if err != nil || r.Tag != "2026.12.20" || r.MacZip != "" {
		t.Fatalf("%+v %v", r, err)
	}
}

// TestLatestFails: a status other than 200, JSON that isn't, a release
// without its tag or page, a page off GitHub, one too long, no server and
// a bad URL all fail.
func TestLatestFails(t *testing.T) {
	for name, c := range map[string]struct {
		status int
		body   string
	}{
		"404":       {404, `{"message":"Not Found"}`},
		"403":       {403, `{"message":"API rate limit exceeded"}`},
		"not json":  {200, `<html>`},
		"no tag":    {200, `{"html_url":"https://github.com/acme/desk/releases/tag/x"}`},
		"no page":   {200, `{"tag_name":"2026.12.20"}`},
		"elsewhere": {200, `{"tag_name":"2026.12.20","html_url":"javascript:alert(1)"}`},
		"too long":  {200, `{"tag_name":"2026.12.20","html_url":"https://github.com/` + strings.Repeat("a", maxBody) + `"}`},
	} {
		serve(t, c.status, c.body)
		if r, err := Latest(context.Background()); err == nil {
			t.Errorf("%s: no error, %+v", name, r)
		}
	}
	old := API
	t.Cleanup(func() { API = old })
	API = "http://127.0.0.1:1" // nothing listens there
	if _, err := Latest(context.Background()); err == nil {
		t.Error("no server: no error")
	}
	API = "://bad"
	if _, err := Latest(context.Background()); err == nil {
		t.Error("a bad URL: no error")
	}
}
