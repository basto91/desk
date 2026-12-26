// Package update asks GitHub for desk's latest release and says whether it
// is newer than the running one. No GUI: ui decides what to show.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// Release is a desk release as GitHub publishes it.
type Release struct {
	Tag    string // YYYY.MM.DD[.N]
	Page   string // its page on GitHub, what the user opens
	MacZip string // desk-<tag>-macos.zip's download, "" when it has none
}

// API is desk's latest release; tests point it at their own server.
//
// ponytail: an anonymous call on purpose. "Never anonymous calls" is about an
// organization's accounts; this is desk's own public release, and GitHub's
// 60 requests an hour per address are far beyond a check every 6 hours.
var API = "https://api.github.com/repos/lfdominguez/desk/releases/latest"

// maxBody caps what Latest reads: a release's JSON is a few KB.
const maxBody = 1 << 20

// Latest is desk's latest release; GitHub's latest leaves pre-releases
// (nightly) out.
func Latest(ctx context.Context) (Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, API, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("desk's latest release: %s", resp.Status)
	}
	var r struct {
		Tag    string `json:"tag_name"`
		Page   string `json:"html_url"`
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&r); err != nil {
		return Release{}, fmt.Errorf("desk's latest release: %w", err)
	}
	// Page is opened in the browser: only GitHub's own pages.
	if r.Tag == "" || !strings.HasPrefix(r.Page, "https://github.com/") {
		return Release{}, errors.New("desk's latest release: no tag or page")
	}
	out := Release{Tag: r.Tag, Page: r.Page}
	for _, a := range r.Assets {
		if a.Name == "desk-"+r.Tag+"-macos.zip" {
			out.MacZip = a.URL
		}
	}
	return out, nil
}

// Newer is whether tag, a release's YYYY.MM.DD[.N], comes after cur, the
// running desk's Version. A dev build (dev-<commit>) has nothing to compare
// with; a nightly (YYYY.MM.DD~git<commit>) counts as its date, so only a
// later release, or a later .N that day, is newer than it.
func Newer(cur, tag string) bool {
	t, ok := parse(tag)
	if !ok {
		return false
	}
	base, _, _ := strings.Cut(cur, "~")
	c, ok := parse(base)
	return ok && slices.Compare(t, c) > 0
}

// parse is v's numbers, the missing .N as 0, or false when v isn't
// YYYY.MM.DD or YYYY.MM.DD.N.
func parse(v string) ([]int, bool) {
	parts := strings.Split(v, ".")
	if len(parts) < 3 || len(parts) > 4 {
		return nil, false
	}
	n := make([]int, 4)
	for i, p := range parts {
		x, err := strconv.Atoi(p)
		if err != nil || x < 0 {
			return nil, false
		}
		n[i] = x
	}
	return n, true
}
