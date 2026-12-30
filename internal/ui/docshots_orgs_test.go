package ui

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/lfdominguez/desk/internal/claude"
	"github.com/lfdominguez/desk/internal/kanban"
	"github.com/lfdominguez/desk/internal/links"
	"github.com/lfdominguez/desk/internal/orgs"
	"github.com/lfdominguez/desk/internal/vault"
)

// The Organizations section's scenes: settings, accounts, vaults, and each
// org's Tickets, CI and Alerts views over the demo's fakes.

// orgsFetch asks the demo's trackers, CI and Nagios once, as desk's link
// poll does at start, and waits until every view has its data.
func orgsFetch(s *shooter) {
	go func() { s.u.checkTickets(); s.u.checkAlerts(); s.u.checkCI() }()
	s.wait("tickets, alerts and CI", 10*time.Second, func() bool {
		_, tk := s.u.tickets["Acme"]
		_, al := s.u.alerts["Globex"]
		_, ci := s.u.ci["Acme"]
		return tk && al && ci
	})
}

// orgsEntryID is the Click id prefix of settings entry i on the page shown.
func orgsEntryID(s *shooter, i int) string { return fmt.Sprintf("cfg%p", s.u.cfg.entries[i]) }

// orgsAway moves the pointer off every button (the board's empty bottom
// right), so no hover shows in the shot.
func orgsAway(s *shooter) {
	s.move(f32.Pt(float32(1590*shotScale), float32(940*shotScale)))
	s.settle()
}

// orgsOpen shows organization o's Accounts in the settings, open in the
// nav (a click on the open one would fold it).
func orgsOpen(s *shooter, o string) {
	if s.u.cfg.org != o || s.u.cfg.page() != "accounts" {
		s.click("cfgOrg" + o)
	}
	s.u.cfg.set.open[o] = true
	s.settle()
}

// orgsCard is the id of the demo card titled title.
func orgsCard(s *shooter, title string) string {
	for _, c := range s.u.boardCards() {
		if c.Title == title {
			return c.ID
		}
	}
	s.t.Fatalf("no card %q", title)
	return ""
}

func init() {
	scenes = append(scenes,
		scene{"orgs-sidebar", func(s *shooter) {
			orgsFetch(s)
			boardSideScroll(s, 600) // the organizations run past the window's foot
			r := around(union(s.at("sideorg:Acme"), s.at("sideOrgReload"), s.at("sidetk:Initech")), 6)
			orgsAway(s)
			s.shot("orgs-sidebar", cut{"orgs", r, true})
		}},
		scene{"orgs-account", func(s *shooter) {
			// a Claude profile for Globex, as ~/Secure/Claudes/Globex would be
			sec := filepath.Join(os.Getenv("HOME"), "Secure", "Claudes")
			os.MkdirAll(filepath.Join(sec, "Globex"), 0o700)
			os.WriteFile(filepath.Join(sec, "claude-globex.json"), []byte(`{"oauthAccount":{"emailAddress":"me@globex.example.com"}}`), 0o600)
			s.u.openSession(orgsCard(s, "Migrate the billing exports to S3"))
			s.settle()
			s.shot("orgs-account", cut{"header", dp(236, 52, 900, 128), true})
		}},
		scene{"orgs-settings-general", func(s *shooter) {
			// a nested organization (Acme's billing, with its own desk.toml) and
			// a folder that isn't one (no desk.toml), for the preview to show
			home := os.Getenv("HOME")
			s.t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config")) // the footer's path from ~
			os.MkdirAll(filepath.Join(home, "Work", "Acme", "billing"), 0o755)
			writeAt(filepath.Join(home, "Work", "Acme", "billing", ".desk", "desk.toml"), []byte("org = \"Billing\"\n"), 0o644)
			os.MkdirAll(filepath.Join(home, "Work", "scratch"), 0o755)
			s.u.cl.profiles = map[string]clProfile{"": {}} // the check at start found it signed in
			s.click("tbSettings")
			s.click("cfgOrg" + cfgFolders)
			s.shot("orgs-settings-general",
				cut{"nav", dp(202, 40, 450, 322), true},
				cut{"me", dp(466, 100, 1388, 238), false},
				cut{"langs", dp(466, 244, 1388, 338), false}, // under the 144dp Who am I?
				cut{"zoom", dp(466, 342, 1388, 412), false},
			)
			was := acpCommand
			acpCommand = func() string { return "/home/me/.local/bin/desk" } // not the test binary's path
			defer func() { acpCommand = was }()
			s.click("cfgSub" + cfgFolders + "/ide")
			ide := around(union(s.at("cfgZed"), s.at("cfgACPCopy")), 10)
			ide.Min.X, ide.Max.X = dp(466, 0, 1388, 0).Min.X, dp(466, 0, 1388, 0).Max.X
			ide.Min.Y -= int(16 * shotScale)  // the switch's label above its knob
			ide.Max.Y += int(110 * shotScale) // the note under the snippet
			orgsAway(s)
			s.shot("orgs-settings-ide", cut{"page", ide, false})
			s.click("cfgSub" + cfgFolders + "/folders")
			s.shot("orgs-settings-folders", cut{"folder", dp(466, 96, 1388, 210), false})
			s.shot("orgs-settings-add", cut{"preview", dp(466, 96, 1388, 410), false})
		}},
		scene{"orgs-add", func(s *shooter) {
			// folders in ~/Work with no .desk: what Add organization offers
			for _, d := range []string{"scratch", "Vandelay"} {
				os.MkdirAll(filepath.Join(os.Getenv("HOME"), "Work", d), 0o755)
			}
			s.click("sideOrgAdd")
			s.settle()
			s.shot("orgs-add", cut{"box", dp(444, 78, 1156, 360), false})
		}},
		scene{"orgs-settings-telegram", func(s *shooter) {
			s.click("tbSettings")
			s.click("cfgSub" + cfgFolders + "/telegram")
			e, a := s.u.cfg.phone, s.u.cfg.tgacct
			e.src["."] = srcEnv
			e.ed("..token_env").SetText("DESK_TELEGRAM_TOKEN")
			a.ed("api_id").SetText("1234567")
			a.src["api_hash"] = srcEnv
			a.ed("api_hash.token_env").SetText("DESK_TELEGRAM_API_HASH")
			a.ed("phone_number").SetText("+1 555 0100")
			a.ed("mirror.Acme").SetText(orgs.MirrorFull)
			a.ed("mirror.Globex").SetText(orgs.MirrorNotify)
			page := dp(466, 100, 1388, 0)
			rows := func(y0, y1 int) image.Rectangle { return image.Rect(page.Min.X, y0, page.Max.X, y1) }
			a.ed("theme.Globex").SetText("compact")
			// each part is cut after scrolling its first button near the top, so parts added above move the cuts along
			top := func(id string) image.Rectangle {
				r, ok := s.find(id)
				for ; !ok; r, ok = s.find(id) {
					s.u.cfg.list.Position.Offset += int(200 * shotScale)
				}
				s.u.cfg.list.Position.Offset += r.Min.Y - page.Min.Y - int(40*shotScale)
				return s.at(id)
			}
			theme := s.at("tgTheme0")
			orgsAway(s)
			s.shot("orgs-settings-telegram", cut{"bot", rows(page.Min.Y, theme.Min.Y-int(40*shotScale)), false})
			theme = top("tgTheme0")
			last := s.at(tgOrgChoice(s.u.orgList[len(s.u.orgList)-1]) + "0") // the last organization's choices end the part
			orgsAway(s)
			s.shot("orgs-settings-telegram-look", cut{"theme", rows(theme.Min.Y-int(32*shotScale), last.Max.Y+int(4*shotScale)), false})
			login := top("tgLogin")
			orgsAway(s)
			s.shot("orgs-settings-telegram-setup", cut{"account", rows(login.Min.Y-int(32*shotScale), login.Min.Y+int(354*shotScale)), false})
			s.u.cfg.list.Position.Offset = 5000 // down to the organizations, at the end
			setup := s.at("tgSetup")
			orgsAway(s)
			s.shot("orgs-settings-telegram-more", cut{"orgs", rows(setup.Min.Y-int(190*shotScale), setup.Max.Y+int(6*shotScale)), false})
			s.click("cfgSub" + cfgFolders + "/diag")
			orgsAway(s)
			s.shot("orgs-settings-diag", cut{"page", dp(466, 48, 1388, 260), false})
		}},
		scene{"orgs-settings-bin", func(s *shooter) { // an organization with no cards, removed
			os.MkdirAll(filepath.Join(s.u.home, "Work", "Umbrella", ".desk"), 0o755)
			s.u.reloadConfig()
			s.click("tbSettings")
			orgsOpen(s, "Umbrella")
			s.click("cfgRemoveHead")
			btn := s.at("cfgRemoveOrg")
			orgsAway(s)
			page := dp(466, 48, 1388, 0)
			page.Max.Y = btn.Max.Y + int(12*shotScale)
			s.shot("orgs-settings-remove", cut{"page", page, false})
			s.click("cfgRemoveOrg")
			s.click("cfgRemoveOrg")
			page.Max.Y = s.at("binRestore"+s.u.cfg.set.bin[0].ID).Max.Y + int(20*shotScale)
			orgsAway(s)
			s.shot("orgs-settings-bin", cut{"page", page, false})
		}},
		scene{"orgs-settings-search", func(s *shooter) {
			s.click("tbSettings")
			s.u.cfg.set.q.SetText("worktree")
			orgsAway(s)
			s.shot("orgs-settings-search", cut{"nav", dp(202, 40, 450, 200), true})
		}},
		scene{"orgs-settings-git", func(s *shooter) {
			s.click("tbSettings")
			orgsOpen(s, "Acme")
			s.click("cfgSubAcme/git")
			s.click("cfgWorktrees")
			orgsAway(s)
			s.shot("orgs-settings-git", cut{"page", dp(466, 48, 1388, 240), false})
			s.click("cfgSubAcme/company")
			s.u.cfg.comp.ed("card_budget").SetText("5")
			s.u.cfg.comp.ed("day_budget").SetText("40")
			orgsAway(s)
			s.shot("orgs-settings-company", cut{"budgets", dp(466, 48, 1388, 230), false})
		}},
		scene{"orgs-settings-triggers", func(s *shooter) {
			s.click("tbSettings")
			orgsOpen(s, "Acme")
			s.click("cfgSubAcme/triggers")
			for _, t := range []map[string]any{
				{"name": "New tickets", "on": "ticket", "project": "ABC", "start": true},
				{"name": "Fix red CI", "on": "ci_failed"},
			} {
				s.u.cfg.entries = append(s.u.cfg.entries, newEntry("trigger", t))
			}
			s.click("cfgAddtrigger")
			e := s.u.cfg.entries[len(s.u.cfg.entries)-1]
			e.ed("name").SetText("Weekly audit")
			e.ed("on").SetText("schedule")
			e.ed("at").SetText("09:00")
			e.ed("days").SetText("mon")
			e.ed("title").SetText("Dependency audit")
			e.ed("column").SetText("Backlog")
			s.u.cfg.list.ScrollTo(0)
			orgsAway(s)
			s.shot("orgs-settings-triggers", cut{"page", dp(466, 48, 1388, 860), false})
		}},
		scene{"orgs-settings-keys", func(s *shooter) {
			s.click("tbSettings")
			s.click("cfgOrg" + cfgKeys)
			s.shot("orgs-settings-keys", cut{"", dp(202, 40, 450, 322), true})
			s.click("keyChangeboard.new")
			page := dp(466, 0, 1388, 0)
			r := s.at("keyChangeboard.new")
			s.shot("orgs-settings-keys-change", cut{"row", image.Rect(page.Min.X, r.Min.Y-int(8*shotScale), page.Max.X, r.Max.Y+int(8*shotScale)), true})
			s.key("Z", key.ModShortcut) // undo's key: the clash shows under the row
			r = s.at("keyChangeboard.new")
			s.shot("orgs-settings-keys-clash", cut{"row", image.Rect(page.Min.X, r.Min.Y-int(14*shotScale), page.Max.X, r.Max.Y+int(34*shotScale)), true})
		}},
		scene{"orgs-settings-org", func(s *shooter) {
			s.click("tbSettings")
			orgsOpen(s, "Acme")
			add := around(union(s.at("cfgAddvault"), s.at("cfgAddprovider")), 8)
			orgsAway(s)
			s.shot("orgs-settings-org", cut{"add", add, true}, cut{"bar", dp(450, 868, 1400, 916), false})
			id := orgsEntryID(s, 1) // the Jira account
			s.click(id + "hd")
			tok := dp(478, 386, 1376, 0) // down to Create token under it
			tok.Max.Y = s.at(id+"tokpage").Max.Y + int(4*shotScale)
			orgsAway(s) // after at, which hovers what it finds
			s.shot("orgs-settings-account", cut{"token", tok, true})
		}},
		scene{"orgs-vault", func(s *shooter) {
			s.click("tbSettings")
			s.click("cfgOrgGlobex")
			s.click("cfgAddvault")
			v := s.u.cfg.entries[len(s.u.cfg.entries)-1]
			v.ed("name").SetText("globex")
			v.ed("email").SetText("me@globex.example.com")
			orgsAway(s)
			s.shot("orgs-vault-form", cut{"card", dp(474, 168, 1380, 690), false})
			gh := orgsEntryID(s, 0) // the GitHub account
			s.u.cfg.list.ScrollTo(0)
			s.settle()
			s.click(gh + "hd")
			s.click(gh + ".src1") // Vault item
			s.click(gh + ".vglobex")
			s.u.cfg.entries[0].ed("..item").SetText("GitHub token") // the token's ("." secret) item
			orgsAway(s)
			s.shot("orgs-vault-item", cut{"token", dp(478, 322, 1376, 454), true})
		}},
		scene{"orgs-noaccount", func(s *shooter) {
			// a PR of an owner Initech has no GitHub account for: desk never asks
			url := "https://github.com/initech-labs/certs/pull/14"
			check := linkCheck
			linkCheck = func(ctx context.Context, l kanban.Link, cfg orgs.Config) (string, string, error) {
				if l.URL == url {
					return links.Check(ctx, l, cfg) // the real one: it stops at the missing account
				}
				return check(ctx, l, cfg)
			}
			id := orgsCard(s, "Rotate the staging TLS certificates")
			c := s.u.b.Card(id)
			c.Links = append(c.Links, kanban.Link{URL: url, Kind: links.KindGitHubPR, Ref: "PR #14"})
			s.u.save()
			go s.u.checkLinks([]string{id})
			s.wait("the link's check", 5*time.Second, func() bool { return s.u.b.Card(id).Links[0].State != "" })
			orgsAway(s)
			s.shot("orgs-noaccount", cut{"card", dp(250, 96, 570, 206), true})
		}},
		scene{"orgs-unlock", func(s *shooter) {
			v := orgs.Vault{Name: "globex", Kind: "bitwarden", Email: "me@globex.example.com"}
			s.u.vaultLocked(&vault.LockedError{Vault: v})
			s.settle()
			s.shot("orgs-unlock", cut{"dialog", dp(570, 120, 1030, 383), false})
			s.click("ulCancel")
			b := around(s.at("tbUnlock"), 8)
			orgsAway(s)
			s.shot("orgs-unlock-toolbar", cut{"button", b, true})
		}},
		scene{"orgs-unlock-code", func(s *shooter) {
			v := orgs.Vault{Name: "acme", Kind: "passbolt", URL: "https://passbolt.acme.example.com"}
			s.u.vaultLocked(&vault.LockedError{Vault: v, Code: true})
			s.settle()
			s.shot("orgs-unlock-code", cut{"dialog", dp(570, 120, 1030, 387), false})
		}},
		scene{"orgs-tickets", func(s *shooter) {
			orgsFetch(s)
			s.click("sidetk:Acme")
			row := around(s.at("tkhttps://acme.atlassian.net/browse/ABC-131"), 6)
			orgsAway(s)
			s.shot("orgs-tickets", cut{"rows", dp(500, 56, 1334, 216), false}, cut{"card", row, true})
			s.click("tkhttps://acme.atlassian.net/browse/ABC-123")
			s.shot("orgs-tickets-new", cut{"dialog", dp(456, 60, 1144, 420), false})
		}},
		scene{"orgs-tickets-pick", func(s *shooter) {
			orgsFetch(s)
			s.click("sidetk:Acme")
			url := "https://acme.atlassian.net/browse/ABC-123"
			s.click("tkSt" + url)
			s.wait("its statuses", 5*time.Second, func() bool { return s.u.tkPicked != nil && s.u.tkPicked.moves != nil })
			orgsAway(s)
			r := s.at("tkSel" + url).Union(s.at("tkOpen" + url)).Union(s.at("tkTo" + url + "\x00Done"))
			s.shot("orgs-tickets-pick", cut{"status", around(r, 8), false})
		}},
		scene{"orgs-ci", func(s *shooter) {
			orgsFetch(s)
			s.click("sideci:Acme")
			orgsAway(s)
			s.shot("orgs-ci", cut{"runs", dp(496, 56, 1340, 164), false})
			s.click("side") // All cards
			orgsAway(s)
			s.shot("orgs-ci-chip", cut{"cards", dp(928, 98, 1244, 420), true})
		}},
		scene{"orgs-alerts", func(s *shooter) {
			s.infra()
			orgsFetch(s)
			s.click("sideal:Globex")
			orgsAway(s)
			s.shot("orgs-alerts",
				cut{"row", dp(500, 80, 1334, 150), false},
				cut{"actions", dp(1166, 94, 1334, 136), true})
			s.u.snoozing = "Globex|web-02|HTTP"
			s.settle()
			s.shot("orgs-alerts-snooze", cut{"picker", dp(990, 144, 1332, 474), false})
			s.u.snoozing = ""
			s.u.snooze("Globex|web-02|HTTP", 4*time.Hour)
			s.settle()
			s.shot("orgs-alerts-snoozed", cut{"list", dp(500, 56, 1334, 300), false})
		}},
		scene{"orgs-investigate", func(s *shooter) {
			s.infra()
			orgsFetch(s)
			s.click("sideal:Globex")
			s.clickAt(f32.Pt(float32(1283*shotScale), float32(115*shotScale)), pointer.ButtonPrimary) // web-02's Investigate
			s.wait("the investigation's card", 5*time.Second, func() bool { return len(s.u.chat(s.u.sel)) > 1 })
			s.shot("orgs-investigate")
		}},
		scene{"orgs-cardtools", func(s *shooter) {
			id := orgsCard(s, "Fix the flaky checkout e2e test")
			url := "https://github.com/acme-corp/web/pull/604"
			s.u.sayMsg(id, kanban.ChatMsg{Who: "you", Text: "Why did CI fail on the PR?"})
			for _, line := range []string{
				demoTool("m1", "mcp__desk__ci", map[string]any{"url": url}, ""),
				demoTool("m2", "mcp__desk__ci_log", map[string]any{"url": url, "job": 23}, ""),
			} {
				for _, e := range claude.Parse([]byte(line)) {
					if e.Kind == claude.KindTool {
						s.u.sayMsg(id, toolMsg(e))
					}
				}
			}
			s.u.sayMsg(id, kanban.ChatMsg{Who: "claude", Text: "The **e2e (checkout)** job failed on PR #604: the payment iframe took 12 s to load and the test waits 10. I'll wait for the iframe's ready event instead of a fixed timeout."})
			s.u.openSession(id)
			s.settle()
			s.shot("orgs-cardtools", cut{"calls", dp(240, 596, 1596, 780), true})
		}},
		scene{"orgs-models", func(s *shooter) {
			s.click("tbSettings")
			orgsOpen(s, "Acme")
			s.click("cfgAddprovider")
			p := s.u.cfg.entries[len(s.u.cfg.entries)-1]
			p.ed("name").SetText("openrouter")
			p.ed("base_url").SetText("https://openrouter.ai/api")
			p.src["."] = srcEnv
			p.ed("..token_env").SetText("OPENROUTER_API_KEY")
			p.ed("opus").SetText("openai/gpt-6.1-sol")
			p.ed("sonnet").SetText("z-ai/glm-5.3")
			p.ed("haiku").SetText("deepseek/deepseek-v4.1-flash")
			orgsAway(s)
			s.shot("orgs-models-provider", cut{"card", dp(466, 48, 1388, 862), false})
			s.click("cfgSubAcme/models")
			s.u.cfg.models.ed("task.improve").SetText("openrouter")
			s.u.cfg.models.ed("task.explain").SetText("openrouter")
			orgsAway(s)
			s.shot("orgs-models", cut{"page", dp(466, 48, 1388, 836), false})
		}},
		scene{"orgs-workflow", func(s *shooter) {
			s.click("tbSettings")
			orgsOpen(s, "Acme")
			s.click("cfgSubAcme/workflow")
			w := s.u.cfg.wf
			for k, v := range map[string]string{
				"instructions":       `Read ./docs/process. "Test" means deployed to the testing environment; only QA moves a ticket to Done.`,
				"summary":            "Test means deployed to testing; QA moves tickets from Test to Done. Unclear: who moves one back on a bug.",
				"learned":            "2026-11-17",
				"status.In progress": "In Progress",
				"status.Review":      "Code Review",
				"follow":             "Deployed → Done\nTest → Review",
				"rules":              "Move a ticket to Test after you deploy it to the testing environment. Never move one to Done: QA does.",
			} {
				w.ed(k).SetText(v)
			}
			s.u.cfg.list.Position.Offset = 5000 // to its end: the rules' field whole, the intro under the title
			orgsAway(s)
			s.shot("orgs-workflow", cut{"page", dp(466, 48, 1388, 868), false})
		}},
		scene{"orgs-autopilot", func(s *shooter) {
			orgsFetch(s)
			s.click("sidetk:Acme")
			for _, k := range []string{"ABC-123", "ABC-140"} {
				s.click("tkSel" + "https://acme.atlassian.net/browse/" + k)
			}
			list := dp(500, 50, 1334, 0) // the view's column, from the bar to the last ticket
			list.Max.Y = s.at("tkhttps://acme.atlassian.net/browse/ABC-140").Max.Y + int(10*shotScale)
			orgsAway(s)
			s.shot("orgs-autopilot-tickets", cut{"list", list, false})
			s.click("tkPilot")
			s.u.pilotDlg.grants.SetText("push to feature branches; the staging server can be changed freely")
			dlg := s.modal(560, "apStart")
			orgsAway(s)
			s.shot("orgs-autopilot-dialog", cut{"dialog", dlg, false})
		}},
	)
}
