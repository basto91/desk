<div align="center">

<img src="packaging/desk.svg" width="96" alt="desk logo">

# desk

<img src="docs/desk.gif" width="820" alt="desk: a card typed in plain words becomes a prompt, its Claude session works, and the infra Claude fixes a server">

**A Kanban board where every card is a Claude Code session.**<br>
Say what to do; Claude works on it in the right organization, under its own account, and asks you when it needs you.<br>
Pull requests, tickets, CI, alerts and the org's servers sit next to the work.<br>
And you never touch a config file: **the Desk agent sets desk up and runs it when you ask.**

▶ [The 85-second demo, narrated](docs/desk-demo.mp4) · 📖 [**Documentation**](https://desk.domivega.com/)

[![Build](https://github.com/lfdominguez/desk/actions/workflows/release.yml/badge.svg)](https://github.com/lfdominguez/desk/actions/workflows/release.yml)
[![Release](https://img.shields.io/github/v/release/lfdominguez/desk?sort=date)](https://github.com/lfdominguez/desk/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
![Go](https://img.shields.io/github/go-mod/go-version/lfdominguez/desk)
![Platform](https://img.shields.io/badge/platform-Linux%20%C2%B7%20Wayland%20%C2%B7%20macOS%20%C2%B7%20Windows-informational)
[![Nix](https://img.shields.io/badge/nix-run-5277C3?logo=nixos&logoColor=white)](#nix)
[![Docs](https://img.shields.io/badge/docs-desk.domivega.com-0a84ff)](https://desk.domivega.com/)

[Desk agent](#the-desk-agent) · [Features](#features) · [Install](#install) ·
[Getting started](#getting-started) · [Documentation](#documentation) · [Development](#development)

</div>

---

## The Desk agent

**Set up and run desk by asking.** Press **Ctrl+Shift+A**, or the round green button next to
**New card** in the toolbar, and desk's own Claude opens over whatever you're looking at, like a
support chat. No config files, no hunting through Settings.

- **Set up desk** (in its empty conversation, or the palette's **Ctrl+K**) runs the quick-start
  wizard with you: the Claude login, a search folder, your first organization, an account for its
  tickets and code, your first card. More wizards set up an organization, GitHub, GitLab, Jira,
  Linear, Telegram, servers, the ticket workflow, worktrees and Zed. It checks what is already
  done and skips it.
- **It knows desk.** The whole documentation is compiled in and searched on your machine (no AI
  model, no network, typos fine), so *"how do I connect Jira?"* gets the real buttons, keys and
  settings, one step at a time, with the page to read more.
- **It asks, you click.** When a choice is yours (which organization, which column, go ahead or
  not) it asks with clickable options; digits and Enter work too.
- **It does the work.** It makes, moves, edits, starts, messages and archives cards across every
  organization (each undoable from the toast), reads the digest, time, tickets, alerts, CI and
  plan usage, adds organizations, and changes `settings.toml` or any organization's `desk.toml`:
  shown as a diff, written only once you allow it.
- **Tokens never go through the chat.** When it needs one, a masked box opens in desk's window,
  with **Create token ↗**; desk saves what you paste, and Claude only hears that it was saved.
- **The same conversation on your phone.** It is the desk Claude of the Telegram bot's General
  chat: ask from the phone, carry on in the window.

It runs on your own Claude profile with only desk's tools: it never edits files or runs commands
(it makes or messages a card for that). [More on the Desk agent →](https://desk.domivega.com/sessions/desk-agent/)

<p align="center"><img src="docs/screenshots/desk-agent.png" width="760" alt="The Desk agent's floating card over the board: you ask it something, it answers and works the board"></p>

## Features

| | |
|---|---|
| 🗂️ **Board of sessions** | Backlog, To do, In progress, Blocked, Review, Done. Sessions move their own card: a message sends it to In progress, Claude reporting blocked to Blocked, done to Review. No session moves its card to Done on its own: you do, or you tell its Claude it's done. |
| 🏢 **Organizations** | Each org is a folder with desk's `.desk/` in it: its `desk.toml` and accounts, its Claude profile (sandboxed with bwrap on Linux, `CLAUDE_CONFIG_DIR` on macOS and Windows), its skills, its agents. Its sessions are walled into it: other orgs' folders and desk's own data stay out of reach. |
| 👥 **The company** | Every card's Claude can hand work to desk's roles: a tech lead, an architect, a senior developer, QA, DevOps, security, and the org's CTO, CISO and CFO, with briefs and verdicts; each org's Engineering, Security and Finance leads remember its decisions; budgets pause a session that spends too much. The org's own agents, skills and workflows come first. The **Company** view draws it all as a solar system around you. |
| ✨ **Prompt optimization** | A new card's request is worked out by Haiku in the org's folder into a real brief: context, steps, acceptance criteria, labels, links and the skills to use. |
| 🔗 **Live links** | GitHub, GitLab and Bitbucket PRs/MRs and Jira and Linear issues on each card, with their state and CI. Tickets follow their card's column. |
| 🎫 **My tickets, CI, alerts** | Per org: tickets assigned to you, failing pipelines, and Nagios alerts. One click turns any of them into a card. |
| 🛩️ **Autopilot** | Check several tickets and one Claude runs a card for each: it starts them, answers their questions and permissions, and brings you only what it can't decide. Changes outside the cards' folders always ask you, unless you allowed them. |
| 🖥️ **Infra workspace** | Live SSH panes of the org's servers and a shell on this machine (for aws, kubectl, terraform…), from a plain OpenSSH config (or imported from Ásbrú), shared with an infrastructure Claude that asks before every change (or, with an organization's **Free rein**, only before what removes something or is critical). |
| 💬 **Rich conversation** | A tree of what happened: your prompts as bands, tools folded in groups, what each subagent was asked and answered. Markdown with highlighted code, diffs of every edit, explained shell commands, subagents and background shells, permission prompts and interviews inline. |
| 🧑‍💻 **Full TUI too** | Any card opens in the real Claude Code TUI, inside desk, on the same session. |
| 🪄 **Your editor** | Keep Zed (or any Agent Client Protocol editor): `desk acp` puts your cards in its agent panel as threads of the same sessions, live in both. |
| 🚢 **Review & ship** | Per org, each new card works on its own git branch and worktree. Its Review shows the branch's commits and every changed file as a diff, then pushes it, opens a GitHub PR or GitLab MR, or fast-forwards main and takes the card to Done. |
| 📝 **Digest & time** | The sidebar's Digest writes your standup from the board (done, in review, blocked, in progress, by org) to copy, or to your phone each morning. **Time** shows where the hours went: your active time in desk beside your Claudes', per day, organization, card and label, and how long finished cards spent in each column. Each card's Claude's work time can be logged on its Jira or Linear ticket at Done. |
| 💭 **Ad-hoc sessions** | **Ctrl+Shift+N** asks a Claude something in an organization without making a card; one click puts it on the board if it turns into work. |
| 📥 **Import sessions** | A Claude Code session started in a terminal, an IDE or another app goes on in desk as a card, with its conversation, in its folder or worktree. |
| ⚡ **Triggers** | Per org rules in `desk.toml` that act by themselves: a new assigned ticket makes its card, failed CI tells the card's Claude to fix it, a long monitoring alert opens an investigation, a schedule makes a card every Monday at 9. |
| 🛎️ **Desk agent** | desk's own Claude for desk itself: setup wizards, answers from the docs, the board and settings by asking. See [above](#the-desk-agent). |
| 📱 **Your phone** | A Telegram bot brings cards that need you to your phone while you're away: Allow or Deny a command, pick an answer, or reply to a card's Claude. **Desk Control** goes further: a forum group per organization with a topic per card, mirrored live. No port opened. |
| 📂 **Workspace** | Each card's editor view: its projects' files in an editor beside a second Claude that reads them with you (never writes), answers the card's Claude, and opens any diff from the chat on the change. |
| ✏️ **Drawings** | Excalidraw diagrams per organization and per card, in desk's own editor. Every Claude can read and draw in them: edits show live and undo, and what you didn't ask for comes as a suggestion to approve. |
| 🔀 **Model providers** | Per org, any of desk's Claudes (card sessions, Improve, Explain, workspace, leads, drawings, infra) can run on OpenRouter or another Anthropic-compatible endpoint instead of your Claude subscription, each tier mapped to a near model or your own, and each company role on the model you pick. |
| 🧭 **pihelm** | Every Claude desk starts is pihelm, desk's agent, with a SOUL it answers "who are you" from: its model, role, organization, card and what it can do there. Rewrite the SOUL in Settings, or per organization in `.desk/SOUL.md`. |
| 🙋 **Who am I** | Tell desk who you are, globally and per organization (adding to the global one or replacing it): the Claudes it starts for your work are told, so answers and choices fit you. |
| 🔐 **Vaults** | Tokens from Bitwarden/Vaultwarden, Passbolt, env vars or a command. Unlocked keys stay in memory only. |
| 🪶 **No CLIs needed** | Every provider and vault is spoken to in Go. No `gh`, `glab`, `bw` or `wl-paste`. |

## Screenshots

Taken from `desk demo`: the organizations, tickets and servers are made up.

| | |
|---|---|
| ![The board: every card a Claude Code session, grouped by organization in the sidebar](docs/screenshots/board.png) | ![A new card's request turned into a full prompt by Improve with Claude](docs/screenshots/improve.png) |
| **The board.** Every card is a session; Agent Sessions groups them by organization. | **Improve with Claude.** A one-line request becomes a brief: goal, context, steps, done when. |
| ![A session at work: your prompt as a blue band, Claude's replies and an open Tools called group with its edits](docs/screenshots/session.png) | ![Claude asking to run git push, with Allow once and Deny](docs/screenshots/permission.png) |
| **The session.** Your prompts as bands, tools in groups that fold, every edit a click from its diff. | **Your turn.** Permission prompts and answers right in the conversation. |
| ![An organization's Nagios alerts: web-02 critical, db-01 warning](docs/screenshots/alerts.png) | ![The infra workspace: an SSH pane on web-02 shared with the infra Claude, which found the full disk and fixed it after approval](docs/screenshots/servers.png) |
| **Alerts.** Each organization's Nagios alerts, next to the work. | **Servers.** SSH panes and a local shell shared with an infra Claude that asks before every change. |
| ![Acme's drawings: New drawing, Import a file…, then Whiteboard and Login flow with their pictures](docs/screenshots/drawing-list.png) | ![A drawing with its Claude: asked for a cache, it drew one, marked as its own, and suggested an audit log to approve, rework or dismiss](docs/screenshots/drawing-claude.png) |
| **Drawings.** Excalidraw diagrams for each organization and card, as `.excalidraw` files. | **Claude in drawings.** It draws when you ask and suggests the rest; every edit undoes. |

## Install

desk runs on **Linux under Wayland** (Hyprland, Sway, KDE, GNOME…; the AppImage also opens under
X11, the other packages are on the [roadmap](#roadmap) for it), on **macOS 12+** (Apple silicon and Intel) and on **Windows 10/11** (x64).
It needs [Claude Code](https://docs.anthropic.com/en/docs/claude-code) (`claude`) on `PATH`, or where its native installer puts it (`~/.local/bin`, on Windows `%USERPROFILE%\.local\bin\claude.exe`).
Optional on Linux: `bwrap` ([bubblewrap](https://github.com/containers/bubblewrap)) for
per-organization Claude profiles (macOS and Windows hand the profile to Claude Code as
`CLAUDE_CONFIG_DIR` instead). The infra workspace speaks SSH itself (no `ssh` program needed).

> [!WARNING]
> **macOS and Windows are new and not fully tested.** desk is developed on Linux.
> - **Windows** was tested under Wine on Linux, not on a real Windows machine: the test suite
>   passes there, but some of it (PowerShell, console resizing, sockets) can't run under Wine.
>   The window was seen running under Proton (Steam's Wine, drawing through DXVK), until the
>   mouse moves over it: Proton's pointer input is incomplete and Gio, the UI toolkit, stops on
>   it. Plain Wine can't open the window at all. Real Windows has both.
> - **macOS** was tested in a QEMU macOS VM without a GPU: it builds and the test suite passes,
>   but desk's window needs Metal, so the GUI has never been seen running. It should work on a
>   real Mac.
>
> If something breaks on either, please [open an issue](https://github.com/lfdominguez/desk/issues).

### Windows

Download `desk-<version>-windows-amd64.msi` from the [latest release](https://github.com/lfdominguez/desk/releases/latest)
and run it: a wizard installs desk for you alone (`%LOCALAPPDATA%\Apps\desk`, no administrator
rights) or, under **Advanced**, for everyone (`Program Files\desk`), adds it to `PATH` (sessions
run `desk peer`), puts desk in the Start Menu and on the desktop, and can launch it when it's done;
a newer MSI replaces the old install. Or take the portable
`desk-<version>-windows-amd64.zip` and run `desk.exe` from anywhere. Neither is code-signed (see
[Roadmap](#roadmap)), so SmartScreen warns the first time: **More info → Run anyway**.

Terminals run on ConPTY; local shells are `pwsh`, else Windows PowerShell. Data lives where it does
on Linux, under `%USERPROFILE%` (`.config\desk`, `.local\share\desk`). Linux-only on Windows: the
infra workspace's virtual camera. From Linux, `packaging/windows/build.sh` cross-builds both files.

### macOS

Download `desk-<version>-macos.zip` from the [latest release](https://github.com/lfdominguez/desk/releases/latest)
(one universal `desk.app`), unzip it into Applications. It isn't signed with an Apple Developer ID
(see [Roadmap](#roadmap)), so open it the first time with right-click → **Open**, or clear the quarantine flag:

```sh
xattr -dr com.apple.quarantine /Applications/desk.app
```

desk says on its toolbar when a newer release is out (Settings → General → Check for updates).

From source, with Go and the Xcode command line tools: `packaging/macos/build-app.sh` builds
`dist/desk.app`. Run the app rather than a bare binary: macOS only shows an app bundle's
notifications. Data lives where it does on Linux (`~/.config/desk`, `~/.local/share/desk`).
Linux-only on macOS: the infra workspace's virtual camera (PipeWire / v4l2loopback).

#### Require review from Mac users

Each session is walled into its organization with macOS's own sandbox (`sandbox-exec`), and desk
knows which of its Claudes calls it by the process (`LOCAL_PEERPID`). Both were built and tested
on Linux only, and never ran on a Mac. On macOS, check:

1. Sessions start: a card's session, its workspace, a drawing's Claude, the card's terminal, and
   Improve with Claude in a new card.
2. The walls hold: an Acme card's Claude can't read Globex's folder or `~/.local/share/desk`, and
   still reads its own folder, a project added to the card and a pasted image.
3. An organization with its own account (`~/Secure/Claudes/<Org>`) still finds its login and
   settings.
4. With Claude Code's own sandbox on (`sandbox.enabled`), its Bash commands still run: macOS may
   refuse a sandbox inside desk's.
5. From an Acme card's Claude, `desk peer tell Globex --text x` is refused and `desk peer list`
   shows only Acme.

### Nix

```sh
nix run github:lfdominguez/desk
```

Or add it to a flake:

```nix
inputs.desk.url = "github:lfdominguez/desk";
# …
environment.systemPackages = [ inputs.desk.packages.${pkgs.system}.default ];
```

### AppImage

Download `desk-<version>-x86_64.AppImage` from the [latest release](https://github.com/lfdominguez/desk/releases/latest):

```sh
chmod +x desk-*-x86_64.AppImage
./desk-*-x86_64.AppImage
```

It brings its libraries, glibc too (used on distributions older than Ubuntu 22.04), and updates
with [AppImageUpdate](https://github.com/AppImageCommunity/AppImageUpdate) from the latest release.

### Debian / Ubuntu

Download `desk_<version>_amd64.deb` from the [latest release](https://github.com/lfdominguez/desk/releases/latest):

```sh
sudo apt install ./desk_<version>_amd64.deb
```

### Arch Linux

desk isn't on the AUR yet (its registration is closed for now). Build the PKGBUILD from this repo,
set to the latest release:

```sh
git clone https://github.com/lfdominguez/desk && cd desk/packaging/aur
sed -i "s/^pkgver=.*/pkgver=$(git describe --tags --abbrev=0)/" PKGBUILD
makepkg -si
```

It builds that release from source and installs `desk` as the package `desk-kanban`. The AUR's
`desk` is another program (a shell workspace manager), so the two conflict. Claude Code itself is
the AUR's `claude-code`. Or use the AppImage above.

### From source

Go (the version in `go.mod`), cgo, and the Wayland, xkbcommon, EGL and PipeWire headers:

```sh
CGO_CFLAGS_ALLOW=-fno-strict-overflow go build -tags nox11 -o desk ./cmd/desk
```

## Getting started

**The quick way: ask.** Open the Desk agent (**Ctrl+Shift+A**, or the green button next to **New
card**) and click **Set up desk**. It walks you through the steps below one question at a time,
does the configuration itself once you allow it, and takes your tokens in a masked box. Stuck
later? Ask it *"how do I…"*.

**By hand:**

1. **Lay out your work as organizations.** By default desk looks in `$DESK_ROOT` (`~/Work`), two
   levels down: a subfolder with desk's `.desk` folder is an organization (`~/Work/Acme`,
   `~/Work/Globex`…). **+** beside **Organizations** in the sidebar (or the palette's **Add
   organization**) makes one of a folder there, or of a new one by the name you type. Change the
   folders and depth (or take **Every subfolder**) in **Settings → Search folders** (the
   toolbar's cog), and in **Settings → General** the languages cards are written in and Claude
   speaks with you in (English unless you change them; each new card can pick its own).
2. **Optionally give an org a Claude account.** A profile in `~/Secure/Claudes/<Org>/` makes that
   org's sessions run under it, sandboxed with bwrap (on macOS and Windows, with `CLAUDE_CONFIG_DIR` at it).
   Others use your own login. At start desk checks that each of these can run Claude Code; one
   that isn't installed or signed in gets the **Set up Claude** dialog, which signs it in
   (`claude auth login`) in a terminal inside the dialog, or shows how to install Claude Code.
3. **Optionally connect its accounts** in **Settings**: GitHub, GitLab, Bitbucket, Jira, Linear,
   Nagios, and the vaults their tokens come from. Each token has **Create token**, and each part
   a **?** that opens its docs page. Or write them by hand in `<Org>/.desk/desk.toml`
   ([reference](https://desk.domivega.com/reference/desk-toml/)).
4. **Ctrl+N** for a new card: say what to do, pick the organization, **Improve with Claude**,
   **Create card**. The card starts working right away.

Just looking? `desk demo` opens a made-up board (Acme, Globex, Initech) whose Claude sessions,
tickets, CI, alerts and Globex's servers (with their infra Claude) are scripted: no accounts, no
SSH, nothing of yours read or written.

Everything is saved as you go: the board in `~/.local/share/desk/board.json`, conversations in
`~/.local/share/desk/chats/<card>.jsonl`, settings in `~/.config/desk/settings.toml`. The board is
synced to disk on each save, with an earlier copy kept as `board.json.bak`; the folder is readable
by you alone, and one desk at a time runs on it. What to back up, and how to restore it: [Backup](https://desk.domivega.com/reference/backup/).

desk sends nothing about itself unless you ask it to. To get its crashes and errors
in your own Sentry project, give it the project's DSN (`[sentry] dsn` in `settings.toml`, or
`SENTRY_DSN`): [desk crashed](https://desk.domivega.com/reference/troubleshooting/#report-to-sentry).

## Documentation

The full documentation is at **[desk.domivega.com](https://desk.domivega.com/)** (and built into
desk, where the Desk agent reads it). Where to look:

- **[The board](https://desk.domivega.com/board/overview/)**: cards that move themselves (a
  message sends one to In progress, Claude reporting blocked to Blocked, done to Review; Done is
  yours), the [sidebar](https://desk.domivega.com/board/sidebar/)'s views and counts,
  [search](https://desk.domivega.com/board/search/) in fzf syntax, the
  [Done archive](https://desk.domivega.com/board/archive/), the
  [Digest](https://desk.domivega.com/board/digest/), [Time](https://desk.domivega.com/board/time/),
  the [palette](https://desk.domivega.com/board/palette/) (**Ctrl+K**) and
  [notifications](https://desk.domivega.com/board/notifications/).
- **[Cards](https://desk.domivega.com/cards/new-card/)**: the new-card dialog reads `@Org`,
  `#label`, `!priority`, due days and ticket keys as you type;
  [Improve with Claude](https://desk.domivega.com/cards/optimize/) (**Ctrl+J**) has Haiku turn a
  one-liner into a brief from the org's own code and tickets; pasted screenshots; a **Ticket**
  switch has the card create its Jira, Linear or GitHub issue; [links](https://desk.domivega.com/cards/links/)
  to PRs, MRs and issues with their live state and CI.
- **[Sessions](https://desk.domivega.com/sessions/panel/)**: the conversation (Markdown, every edit
  as a diff, commands explained, **Suggested next**),
  [questions and permissions](https://desk.domivega.com/sessions/questions/),
  [`!` commands](https://desk.domivega.com/sessions/shell/),
  [subagents and shells](https://desk.domivega.com/sessions/subagents/), the
  [canvas](https://desk.domivega.com/sessions/canvas/), the
  [full window or a window of its own](https://desk.domivega.com/sessions/full-window/), the
  Claude Code [terminal](https://desk.domivega.com/sessions/terminal/) with Remote Control, the
  [workspace](https://desk.domivega.com/sessions/workspace/),
  [Review & ship](https://desk.domivega.com/sessions/review/) on worktrees,
  [ad-hoc sessions](https://desk.domivega.com/sessions/adhoc/),
  [imported Claude Code sessions](https://desk.domivega.com/sessions/import/),
  [Zed and other ACP editors](https://desk.domivega.com/sessions/editors/) and
  [plan usage](https://desk.domivega.com/sessions/usage/).
- **[Organizations](https://desk.domivega.com/orgs/organizations/)**: folders, Claude profiles and
  the walls around their sessions; [Settings](https://desk.domivega.com/orgs/settings/) (the
  toolbar's cog); [accounts](https://desk.domivega.com/orgs/accounts/) and
  [vaults](https://desk.domivega.com/orgs/vaults/) (Bitwarden, Vaultwarden, Passbolt);
  [my tickets](https://desk.domivega.com/orgs/tickets/), which follow their card's column, and a
  [ticket workflow](https://desk.domivega.com/orgs/workflow/);
  [CI](https://desk.domivega.com/orgs/ci/); Nagios [alerts](https://desk.domivega.com/orgs/alerts/);
  [triggers](https://desk.domivega.com/orgs/triggers/);
  [autopilot](https://desk.domivega.com/orgs/autopilot/); the
  [company](https://desk.domivega.com/orgs/company/);
  [model providers](https://desk.domivega.com/orgs/models/); and the
  [tools every card's Claude has](https://desk.domivega.com/orgs/card-tools/).
- **[Servers](https://desk.domivega.com/servers/overview/)**: the infra workspace, its
  [servers file](https://desk.domivega.com/servers/servers-file/) (a real `ssh_config` with `#@`
  lines), [panes](https://desk.domivega.com/servers/panes/),
  [host keys](https://desk.domivega.com/servers/host-keys/), the
  [infra Claude](https://desk.domivega.com/servers/infra-claude/) and its approvals (Haiku's review,
  Free rein), [server work from cards](https://desk.domivega.com/servers/cards/) (`desk peer`), its
  [palette](https://desk.domivega.com/servers/palette/) (**Ctrl+Shift+K**) and
  [import from Ásbrú](https://desk.domivega.com/servers/asbru/).
- **[Drawings](https://desk.domivega.com/drawings/overview/)**: the
  [editor](https://desk.domivega.com/drawings/editor/), [Claude in drawings](https://desk.domivega.com/drawings/claude/)
  and [export, import, share](https://desk.domivega.com/drawings/export/).
- **Phone**: the [Telegram bot](https://desk.domivega.com/sessions/phone/) and
  [Desk Control](https://desk.domivega.com/sessions/desk-control/).
- **Reference**: [keys](https://desk.domivega.com/reference/keys/),
  [command line](https://desk.domivega.com/reference/cli/),
  [files](https://desk.domivega.com/reference/files/),
  [`desk.toml`](https://desk.domivega.com/reference/desk-toml/),
  [backup](https://desk.domivega.com/reference/backup/),
  [troubleshooting](https://desk.domivega.com/reference/troubleshooting/),
  [glossary](https://desk.domivega.com/reference/glossary/).
### Keys

| Do | How |
|---|---|
| Ask desk itself (the Desk agent) | **Ctrl+Shift+A**, or the green button next to **New card** |
| Command palette | **Ctrl+K** |
| New card / ad-hoc session | **Ctrl+N** / **Ctrl+Shift+N** |
| Open, edit, terminal of the selected card | **Enter**, **E**, **T** (right-click for its menu) |
| Select, move a card | **arrows**, **Ctrl+arrows** (or drag) |
| Search | **/** or **Ctrl+F** (fzf syntax) |
| Improve the request | **Ctrl+J** in the new-card dialog |
| A session in its own window | **Ctrl+Shift+O** |
| Undo an archive or delete | **Ctrl+Z** |
| Back out | **Esc** |
| Text size | **Ctrl+=**, **Ctrl+-**, **Ctrl+0** |

Board keys work on the board only, not while you type. Every shortcut can be changed in
**Settings → Keyboard shortcuts**; the [Keys](https://desk.domivega.com/reference/keys/) page lists
them all, the workspace's, the servers' and the drawings' included.

## Development

[CONTRIBUTING.md](CONTRIBUTING.md) says how to report bugs and send pull requests;
[SECURITY.md](SECURITY.md), how to report a vulnerability privately.

```sh
nix develop                     # Go, cgo and the Wayland headers; or install them yourself
go test ./...                   # the dev shell sets -tags nox11
go run ./cmd/qa cover           # every package's coverage against its floor
go run ./cmd/qa mutate -file internal/ui/smart.go ./internal/ui   # mutation testing
```

**Releases** are dated, not semver (desk is an app, not a library): `2026.11.03`, and another
the same day `2026.11.03.1`, `.2`… Pushing such a tag builds the `.deb`, the AppImage, the macOS
zip and the Windows MSI and zip and publishes them, with that tag's `CHANGELOG.md` section as the
notes; `desk --version` and the Settings say which one runs (a build between releases says
`dev-<commit>`). Every push to `main` also replaces the
[`nightly` pre-release](https://github.com/lfdominguez/desk/releases/tag/nightly) with that
commit's builds.

```sh
git tag 2026.11.03 && git push origin 2026.11.03
```

Point `XDG_DATA_HOME` and `DESK_ROOT` at scratch directories when running checks, never at your
real board. For screenshots and videos, `desk demo` runs in a fresh temp folder (board, settings,
organizations and `HOME` all inside it) with every provider faked, in a window titled `desk demo`. [CLAUDE.md](CLAUDE.md) has the package map and the conventions (it's written for
Claude Code, which builds most of desk, but reads fine for people).

## Vendored dependencies

desk's terminals (card sessions and SSH panes) run on charmbracelet's
[`x/vt`](https://github.com/charmbracelet/x/tree/main/vt) emulator and
[`ultraviolet`](https://github.com/charmbracelet/ultraviolet) cell buffer. Their released versions
copy every cell of the screen on each scrolled line, and drop the bottom of the screen when a pane
shrinks. A busy pane (a build log, `journalctl -f`) then costs seconds of CPU, and resizing a split
hides the prompt. Until upstream releases fixes, [`third_party/`](third_party) holds both modules
as published, with only the changes below, wired in by the `replace` block in `go.mod`. Their MIT
licenses are kept.

| Module | Function | Before | After | Measured | Upstream |
|---|---|---|---|---|---|
| ultraviolet | `Buffer.InsertLineArea` / `DeleteLineArea` | every cell of every line below is copied: O(width × height) per scrolled line | full-width areas rotate the row slices: O(height) pointer moves | one line on a 200×1000 buffer: 2.0 ms → 3 µs; `seq 1 300000` through a pane: 7.0 s → 1.0 s (80 cols), 15.2 s → 1.8 s (200 cols) | not fixed: [issue #214](https://github.com/charmbracelet/ultraviolet/issues/214), open [PR #215](https://github.com/charmbracelet/ultraviolet/pull/215) |
| x/vt | `Scrollback.Push` | a full scrollback drops its oldest line with `slices.Delete`, shifting all 10,000 lines | drops it by reslicing | one line into a full scrollback: 5.3 µs → 1.9 µs | not fixed: open [PR #888](https://github.com/charmbracelet/x/pull/888) (a ring buffer) |
| x/vt | `Emulator.Resize` | a shorter main screen cuts its bottom rows, where the prompt is | the top rows scroll into the scrollback first, as xterm does | behaviour fix | not fixed: [issue #1013](https://github.com/charmbracelet/x/issues/1013), open [PR #1019](https://github.com/charmbracelet/x/pull/1019) |

Each copy goes away once upstream releases its fix. [`third_party/README.md`](third_party/README.md)
has the versions copied.

## Roadmap

Planned, not there yet:

- **X11 in every package.** The AppImage opens under X11 (and pastes images there), but the Nix,
  .deb and Arch (PKGBUILD) builds still use `-tags nox11`.
- **Apple signing and Homebrew.** macOS support is done (see [Install](#macos)), but the release's
  `desk.app` is only ad-hoc signed: signing it with a Developer ID and notarizing it needs an Apple
  Developer account, which the developer doesn't have and doesn't plan to get for now. The release
  workflow already has the signing steps, ready for when an account exists. No Homebrew cask yet
  either. The virtual camera stays Linux-only (PipeWire / v4l2loopback).
- **Windows code signing, winget and Scoop.** Windows support is done (see [Install](#windows)), but
  `desk.exe` and the MSI aren't Authenticode-signed, so SmartScreen warns: signing needs a code
  signing certificate, which the developer doesn't have and doesn't plan to get for now. The
  release workflow already has the signing steps (`WINDOWS_CERT_PFX`), ready for when one exists.
  No winget or Scoop package yet either.

## Acknowledgements

- [Gio](https://gioui.org) for the GUI, [charmbracelet](https://github.com/charmbracelet)'s
  `x/vt` and `ultraviolet` for the terminals (patched copies in [`third_party/`](third_party)),
  [goldmark](https://github.com/yuin/goldmark) and [chroma](https://github.com/alecthomas/chroma)
  for the conversation, [gvcode](https://github.com/oligo/gvcode) for the workspace's editor,
  [fzf](https://github.com/junegunn/fzf)'s matching algorithm for every
  search box, [go-adf](https://github.com/nyactl/go-adf) and
  [go-passbolt](https://github.com/passbolt/go-passbolt).
- Drawings follow [Excalidraw](https://github.com/excalidraw/excalidraw)'s file format and look:
  their hand-drawn strokes are a Go port of [rough.js](https://github.com/rough-stuff/rough)
  (MIT), and their outlines of [perfect-freehand](https://github.com/steveruizok/perfect-freehand)'s idea.
- Fonts: [Manrope](https://github.com/sharanda/manrope),
  [Geist Mono](https://github.com/vercel/geist-font) and
  [Excalifont](https://github.com/excalidraw/excalidraw), under the SIL Open Font License; the
  file icons are [Seti UI](https://github.com/jesseweed/seti-ui)'s font and colors, as VS Code
  ships them, under the MIT License.

## License

[MIT](LICENSE) © Luis Felipe Domínguez Vega
