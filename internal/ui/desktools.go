package ui

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/diff"
	"github.com/lfdominguez/desk/internal/infra"
	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/orgs"
)

// deskArgs are the desk Claude's tools' arguments, all in one.
type deskArgs struct {
	Org, Query, Column, Key, Title, Notes, Text, Since string
	Range                                              string
	Path, Section, Kind, Name, Label                   string
	Max                                                int
	Start, Restore                                     bool
	Value                                              json.RawMessage
}

// deskTool answers the desk Claude's tool call (infra's deskTools), off the
// UI goroutine.
func (u *ui) deskTool(name string, raw json.RawMessage) (string, bool) {
	var a deskArgs
	json.Unmarshal(raw, &a)
	if slices.Contains(infra.TicketTools, name) {
		org, err := onBoard(u, func() (string, error) { return u.deskOrg(a.Org, true) })
		if err != nil {
			return err.Error(), false
		}
		return u.ticketOp(org, name, raw)
	}
	var text string
	var err error
	switch name {
	case "docs_search":
		text = docsSearch(a.Query, a.Max)
	case "docs_lookup":
		text, err = docsLookup(a.Kind, a.Name)
	case "docs_read":
		text, err = docsRead(a.Path, a.Section)
	case "config_set":
		text, err = u.configSet(a)
	case "wizard":
		text, err = wizardText(a.Name)
	case "setup_status":
		text, err = onBoard(u, func() (string, error) { return u.setupStatus(), nil })
	case "secret_ask":
		text, err = u.secretAsk(a)
	case "org_add":
		text, err = onBoard(u, func() (string, error) { return u.deskAddOrg(a.Path) })
	case "usage":
		var by map[string][]string
		if by, err = onBoard(u, func() (map[string][]string, error) { return u.accountOrgs(), nil }); err == nil {
			text = usageText(u.home, by)
		}
	default:
		text, err = onBoard(u, func() (string, error) { return u.deskBoard(name, a, raw) })
	}
	if err != nil {
		return err.Error(), false
	}
	return text, true
}

// deskOrg is name as one of desk's organizations; "" stays "" unless need.
func (u *ui) deskOrg(name string, need bool) (string, error) {
	if name == "" && !need {
		return "", nil
	}
	if o, ok := u.gnOrg(name); ok {
		return o, nil
	}
	return "", fmt.Errorf("no organization %q; desk has %s", name, strings.Join(u.orgList, ", "))
}

// deskBoard answers the desk Claude's tools that read or change the board,
// on the UI goroutine.
func (u *ui) deskBoard(name string, a deskArgs, raw json.RawMessage) (string, error) {
	org, err := u.deskOrg(a.Org, false)
	if err != nil && name != "card_edit" {
		return "", err
	}
	switch name {
	case "cards":
		return u.boardList(org, a.Query, a.Column), nil
	case "digest":
		span, ok := gnSpans[cmp.Or(a.Since, "today")]
		if !ok {
			return "", fmt.Errorf("since: today, yesterday or week, not %q", a.Since)
		}
		return u.digestText("", digestSince(span, time.Now())), nil
	case "time_report":
		span := slices.Index(timeWords, cmp.Or(a.Range, "today"))
		if span < 0 {
			return "", fmt.Errorf("range: today, week, 7days or month, not %q", a.Range)
		}
		return timeText(u.report(span, org, timeNow())), nil
	case "card_create":
		_, said, err := u.gnNew(kanban.Card{Org: a.Org, Title: a.Title, Notes: cmp.Or(a.Notes, a.Title)}, a.Start)
		return said, err
	case "orgs":
		return u.orgsText(), nil
	case "config_read":
		path, raw, err := u.configFile(org)
		if err != nil {
			return "", err
		}
		return u.tilde(path) + "\n\n" + cmp.Or(rawText(raw), "(empty)"), nil
	case "tickets":
		return u.gnTickets(org), nil
	case "alerts":
		return u.gnAlerts(org), nil
	case "ci":
		return u.gnCI(org), nil
	}
	key := strings.ToUpper(strings.TrimSpace(a.Key))
	if name == "card_archive" && a.Restore {
		return u.deskRestore(key)
	}
	c := u.cardOfKey(key)
	if c == nil || c.Desk {
		return "", fmt.Errorf("no card %s on the board", key)
	}
	id := c.ID
	switch name {
	case "card_read":
		return u.boardRead(c.Org, key)
	case "card_message":
		if strings.TrimSpace(a.Text) == "" {
			return "", errors.New("say what to tell it: text")
		}
		u.send(id, a.Text)
		return "Sent to " + key + ".", nil
	case "card_start":
		return u.gnStart(id) + ".", nil
	case "card_stop":
		if u.procs[id] == nil || c.Status != kanban.StatusWorking {
			return key + " isn't on a turn.", nil
		}
		u.stop(id)
		return "Stopped " + key + "'s turn.", nil
	case "card_move":
		return u.deskMove(id, a.Column)
	case "card_edit":
		return u.deskEdit(id, raw)
	case "card_archive":
		u.archiveCard(id)
		return "Archived " + key + "; the user can undo it for a few seconds.", nil
	case "card_delete":
		return u.deskDelete(id)
	}
	return "", fmt.Errorf("no tool %s", name)
}

// orgsText lists desk's organizations: folder and Claude account.
func (u *ui) orgsText() string {
	if len(u.orgList) == 0 {
		return "No organizations: desk's search folders (settings.toml's [[folder]]) find none."
	}
	var b strings.Builder
	for _, o := range u.orgList {
		fmt.Fprintf(&b, "- %s · %s · Claude account %s\n", o, u.tilde(orgs.Dir(u.root, o, "")), cmp.Or(orgs.Account(u.root, o), "default"))
	}
	return b.String()
}

// tilde is path with the home folder as ~.
func (u *ui) tilde(path string) string { return strings.Replace(path, u.home, "~", 1) }

// deskMove is card_move: the card to column t, undone by the toast.
func (u *ui) deskMove(id, t string) (string, error) {
	c := u.b.Card(id)
	key := c.Key()
	if c.AdHoc {
		return "", fmt.Errorf("%s is an ad-hoc session, off the board", key)
	}
	i := slices.IndexFunc(u.b.Columns, func(col kanban.Column) bool { return strings.EqualFold(col.Title, strings.TrimSpace(t)) })
	if i < 0 {
		var names []string
		for _, col := range u.b.Columns {
			names = append(names, col.Title)
		}
		return "", fmt.Errorf("no column %q; the board has %s", t, strings.Join(names, ", "))
	}
	from, _ := u.b.Find(id)
	was, to := u.b.Columns[from].Title, u.b.Columns[i].Title
	if was == to {
		return key + " is in " + to + " already.", nil
	}
	u.moveTo(id, to)
	u.save()
	u.showUndo("Desk moved "+key+" to "+to, func() { u.moveTo(id, was); u.save() })
	return "Moved " + key + " from " + was + " to " + to + ".", nil
}

// prios are card_edit's priority words.
var prios = map[string]int{"none": kanban.PrioNone, "low": kanban.PrioLow, "medium": kanban.PrioMedium, "high": kanban.PrioHigh}

// deskEdit is card_edit: the fields given, checked first, undone by the toast.
func (u *ui) deskEdit(id string, raw json.RawMessage) (string, error) {
	var e struct {
		Title, Notes, Priority, Due, Org, Folder *string
		Labels                                   *[]string
	}
	if err := json.Unmarshal(raw, &e); err != nil {
		return "", err
	}
	c := u.b.Card(id)
	n := *c
	if e.Title != nil {
		if strings.TrimSpace(*e.Title) == "" {
			return "", errors.New("a card needs a title")
		}
		n.Title, n.Named = strings.TrimSpace(*e.Title), true
	}
	if e.Notes != nil {
		n.Notes = *e.Notes
	}
	if e.Labels != nil {
		n.Labels = slices.Clone(*e.Labels)
	}
	if e.Priority != nil {
		p, ok := prios[strings.ToLower(*e.Priority)]
		if !ok {
			return "", fmt.Errorf("priority: none, low, medium or high, not %q", *e.Priority)
		}
		n.Priority = p
	}
	if e.Due != nil {
		if _, err := time.Parse(kanban.DateLayout, *e.Due); err != nil && *e.Due != "" {
			return "", fmt.Errorf("due: YYYY-MM-DD, not %q", *e.Due)
		}
		n.Due = *e.Due
	}
	if e.Org != nil {
		o, err := u.deskOrg(*e.Org, true)
		if err != nil {
			return "", err
		}
		if o != n.Org {
			n.Org, n.Dir = o, ""
		}
	}
	if e.Folder != nil {
		n.Dir = strings.Trim(*e.Folder, "/")
	}
	if n.Dir != c.Dir {
		if fi, err := os.Stat(orgs.Dir(u.root, n.Org, n.Dir)); err != nil || !fi.IsDir() {
			return "", fmt.Errorf("no folder %q in %s", n.Dir, n.Org)
		}
	}
	old := *c
	set := func(to kanban.Card) {
		if c := u.b.Card(id); c != nil {
			c.Title, c.Named, c.Notes, c.Labels, c.Priority, c.Due, c.Org, c.Dir = to.Title, to.Named, to.Notes, to.Labels, to.Priority, to.Due, to.Org, to.Dir
			u.save()
		}
	}
	set(n)
	u.showUndo("Desk edited "+c.Key(), func() { set(old) })
	return "Edited " + c.Key() + "; the user can undo it for a few seconds.", nil
}

// deskRestore is card_archive's restore: an archived card back on the board.
func (u *ui) deskRestore(key string) (string, error) {
	i := slices.IndexFunc(u.b.Archive, func(c kanban.Card) bool { return c.Key() == key })
	if i < 0 {
		return "", fmt.Errorf("no archived card %s", key)
	}
	u.b.Restore(u.b.Archive[i].ID)
	u.save()
	u.showToast("Desk restored "+key, false)
	return "Restored " + key + " to the board.", nil
}

// deskDelete is card_delete, which the user allowed: gone, but the toast
// can still put it back.
func (u *ui) deskDelete(id string) (string, error) {
	col, i := u.b.Find(id)
	card := *u.b.Card(id)
	u.endSession(id)
	u.b.Delete(id)
	if u.sel == id {
		u.sel = ""
	}
	u.save()
	u.showUndo("Desk deleted "+card.Key(), func() {
		cs := u.b.Columns[col].Cards
		u.b.Columns[col].Cards = slices.Insert(cs, min(i, len(cs)), card)
		u.save()
	})
	return "Deleted " + card.Key() + ".", nil
}

// deskAsk words the desk Claude's permission for a tool desk asks about
// (a ticket write, DeskWrites); "" for any other.
func (u *ui) deskAsk(r *claude.Request) string {
	if line := ticketAsk(r); line != "" {
		return line
	}
	var a deskArgs
	json.Unmarshal(r.Input, &a)
	switch strings.TrimPrefix(r.Tool, "mcp__desk__") {
	case "config_set":
		if a.Org == "" {
			return "Change desk's settings.toml: " + a.Key
		}
		return "Change " + a.Org + "'s desk.toml: " + a.Key
	case "card_delete":
		return "Delete " + strings.ToUpper(a.Key) + " for good"
	case "org_add":
		return "Add the organization " + a.Path
	case "secret_ask":
		where := "desk's settings.toml"
		if a.Org != "" {
			where = a.Org + "'s desk.toml"
		}
		return "Ask you for " + cmp.Or(a.Label, "a secret") + " (saved as " + a.Key + " in " + where + ", never shown to Claude)"
	}
	return ""
}

// deskPreview is what a config_set permission shows: the file and the
// change as a diff (secrets hidden), or why it won't work; "" for others.
func (u *ui) deskPreview(r *claude.Request) string {
	if r.Tool != "mcp__desk__config_set" {
		return ""
	}
	var a deskArgs
	json.Unmarshal(r.Input, &a)
	org, err := u.deskOrg(a.Org, false)
	if err != nil {
		return "It won't work: " + err.Error()
	}
	path, before, after, _, err := u.configChange(org, a.Key, a.Value)
	if err != nil {
		return "It won't work: " + err.Error()
	}
	d, _, _ := diff.Unified(before, after, 3)
	return u.tilde(path) + "\n" + cmp.Or(d, "(no change)")
}

// configSet is config_set, which the user allowed: the change written
// through the same load and save the Settings dialog uses, keys desk
// doesn't know kept, then desk reads its organizations again.
func (u *ui) configSet(a deskArgs) (string, error) {
	org, err := onBoard(u, func() (string, error) { return u.deskOrg(a.Org, false) })
	if err != nil {
		return "", err
	}
	path, before, after, raw, err := u.configChange(org, a.Key, a.Value)
	if err != nil {
		return "", err
	}
	if before == after {
		return "Nothing to change: " + a.Key + " is that already.", nil
	}
	if _, err := onBoard(u, func() (bool, error) { return true, u.configSave(org, raw) }); err != nil {
		return "", err
	}
	d, _, _ := diff.Unified(before, after, 3)
	return "Changed " + u.tilde(path) + ":\n" + d, nil
}

// configSave writes org's file ("" desk's settings.toml) as raw, then takes
// it in as Settings' Save does; on the UI goroutine.
func (u *ui) configSave(org string, raw map[string]any) error {
	var err error
	if org == "" {
		err = orgs.SaveSettingsRaw(raw)
	} else {
		err = orgs.SaveRaw(u.root, org, raw)
	}
	if err != nil {
		return fmt.Errorf("not saved: %w", err)
	}
	if org == "" {
		u.settingsChanged()
	}
	u.reloadConfig()
	return nil
}

// settingsChanged takes settings.toml's live parts in again after config_set
// wrote it, as Settings' Save does: the parts read only at start otherwise.
func (u *ui) settingsChanged() {
	u.phoneSettled()
	u.rmConfig()
	u.loadKeys()
	u.wsRekey()
	u.wsEd = orgs.EditorSettings()
	zed := orgs.IDESettings().Zed
	if zed && !u.zedOn.Swap(zed) {
		go u.zedSetup()
	}
	u.zedOn.Store(zed)
}

// configFile is org's desk.toml ("" desk's settings.toml) and its tables.
func (u *ui) configFile(org string) (string, map[string]any, error) {
	if org == "" {
		raw, err := orgs.LoadSettingsRaw()
		return orgs.SettingsFile(), raw, err
	}
	raw, err := orgs.LoadRaw(u.root, org)
	return orgs.File(u.root, org), raw, err
}

// configChange is key set to value (JSON; null or none removes it) in org's
// file: its path, its text before and after (secrets hidden) and its new
// tables. A secret's value is refused.
func (u *ui) configChange(org, key string, value json.RawMessage) (path, before, after string, raw map[string]any, err error) {
	if path, raw, err = u.configFile(org); err != nil {
		return
	}
	segs := strings.Split(strings.TrimSpace(key), ".")
	if slices.Contains(segs, "") {
		return path, "", "", nil, fmt.Errorf("key: a dotted path like git.worktrees, not %q", key)
	}
	value = bytes.TrimSpace(value)
	del := len(value) == 0 || string(value) == "null"
	var v any
	if !del {
		if err = json.Unmarshal(value, &v); err != nil {
			return path, "", "", nil, fmt.Errorf("value: %w", err)
		}
		if v = tomlish(v); hasSecret(segs[len(segs)-1], v) {
			return path, "", "", nil, errors.New("desk never writes a secret's value into a file: point at it with token_env, token_cmd or a vault item (vault, item), or the user types it in Settings")
		}
	}
	before = rawText(raw)
	n, err := setIn(raw, segs, v, del)
	if err != nil {
		return path, "", "", nil, err
	}
	raw = n.(map[string]any)
	return path, before, rawText(raw), raw, nil
}

// secretKeys are the keys whose values desk never shows a Claude, nor
// lets one write: tokens, passwords, Telegram's api_hash, Sentry's DSN.
var secretKeys = []string{"token", "password", "passphrase", "client_secret", "secret", "api_hash", "dsn"}

func isSecret(k string) bool { return slices.Contains(secretKeys, strings.ToLower(k)) }

// hasSecret says v, under key, holds a secret's value somewhere.
func hasSecret(key string, v any) bool {
	switch x := v.(type) {
	case string:
		return x != "" && isSecret(key)
	case map[string]any:
		for k, e := range x {
			if hasSecret(k, e) {
				return true
			}
		}
	case []map[string]any:
		return slices.ContainsFunc(x, func(m map[string]any) bool { return hasSecret(key, m) })
	case []any:
		return slices.ContainsFunc(x, func(e any) bool { return hasSecret(key, e) })
	}
	return false
}

// masked is a copy of v with every secret's value hidden.
func masked(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			if s, ok := e.(string); ok && s != "" && isSecret(k) {
				out[k] = "(set, hidden)"
				continue
			}
			out[k] = masked(e)
		}
		return out
	case []map[string]any:
		out := make([]map[string]any, len(x))
		for i, m := range x {
			out[i] = masked(m).(map[string]any)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = masked(e)
		}
		return out
	}
	return v
}

// rawText is a file's tables as TOML, secrets hidden.
func rawText(raw map[string]any) string {
	var b bytes.Buffer
	toml.NewEncoder(&b).Encode(masked(raw))
	return b.String()
}

// tomlish is JSON's v as TOML keeps it: whole numbers as integers, a list
// of objects as an array of tables.
func tomlish(v any) any {
	switch x := v.(type) {
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1<<53 {
			return int64(x)
		}
	case map[string]any:
		for k, e := range x {
			x[k] = tomlish(e)
		}
	case []any:
		tables := len(x) > 0
		for i, e := range x {
			x[i] = tomlish(e)
			_, ok := x[i].(map[string]any)
			tables = tables && ok
		}
		if tables {
			out := make([]map[string]any, len(x))
			for i, e := range x {
				out[i] = e.(map[string]any)
			}
			return out
		}
	}
	return v
}

// setIn is cur with the value at path set to v (or removed, del); a number
// in the path picks a list's entry, one past its end adds one.
func setIn(cur any, path []string, v any, del bool) (any, error) {
	seg, last := path[0], len(path) == 1
	switch c := cur.(type) {
	case map[string]any:
		if last {
			if del {
				delete(c, seg)
			} else {
				c[seg] = v
			}
			return c, nil
		}
		next := c[seg]
		if next == nil {
			if del { // nothing there to remove
				return c, nil
			}
			next = map[string]any{}
			if _, err := strconv.Atoi(path[1]); err == nil {
				next = []map[string]any{}
			}
		}
		n, err := setIn(next, path[1:], v, del)
		if err != nil {
			return nil, err
		}
		c[seg] = n
		return c, nil
	case []map[string]any:
		i, err := entry(seg, len(c), del)
		if err != nil {
			return nil, err
		}
		if last {
			if del {
				return slices.Delete(c, i, i+1), nil
			}
			m, ok := v.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("%s is a table: give an object", seg)
			}
			if i == len(c) {
				return append(c, m), nil
			}
			c[i] = m
			return c, nil
		}
		if i == len(c) {
			c = append(c, map[string]any{})
		}
		n, err := setIn(c[i], path[1:], v, del)
		if err != nil {
			return nil, err
		}
		c[i] = n.(map[string]any)
		return c, nil
	case []any:
		i, err := entry(seg, len(c), del)
		if err != nil {
			return nil, err
		}
		if last {
			switch {
			case del:
				return slices.Delete(c, i, i+1), nil
			case i == len(c):
				return append(c, v), nil
			}
			c[i] = v
			return c, nil
		}
		if i == len(c) {
			c = append(c, map[string]any{})
		}
		n, err := setIn(c[i], path[1:], v, del)
		if err != nil {
			return nil, err
		}
		c[i] = n
		return c, nil
	}
	return nil, fmt.Errorf("%s: its parent is a value, not a table", seg)
}

// entry is seg as an index into a list of n: one past the end adds an
// entry, unless removing.
func entry(seg string, n int, del bool) (int, error) {
	i, err := strconv.Atoi(seg)
	if err != nil || i < 0 || i > n || del && i == n {
		return 0, fmt.Errorf("%s: an entry's number, 0 to %d", seg, max(0, n-1))
	}
	return i, nil
}
