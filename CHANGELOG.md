# Changelog

What changed in each desk release. Releases are dated (`2026.11.05`, then `2026.11.05.1` the same
day). A release's section here is its notes on GitHub. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Added

- **The server list where nothing is open.** An organization's Servers view with no session shows
  its servers in place of "No session" (which sent you to a sidebar that lists only open ones):
  type a name and press Enter. An organization with no servers file says where New server makes
  it, with Import from Ásbrú beside it.
- **Pins.** Pin a server first in the list (Pin or Ctrl+P), and unpin one its servers file pins,
  for you only.
- **Remove a server** from its Edit form: a second press confirms, and the toast's Undo puts the
  servers file back (unless it changed in between).
- **The servers file reloads by itself.** Save it in an editor and desk reads it again a few
  seconds later, with a toast, or one saying what's wrong in it (its line, as ssh says it). No
  more Reload after a hand edit.
- **Open the servers file** from the server list (Open file at its top) or the server form's foot,
  in your text editor; one is made when there's none.
- **No Edit where there's nothing to edit.** A server listed by the servers file's hosts-cmd, and
  this machine, show why ("from hosts-cmd", "this machine") in place of an Edit that failed.
- **Out of every group.** Empty a server's Group in its Edit form and it moves out of every group;
  the Claudes' `edit_server` takes `ungroup` for the same.

## [2026.12.28] - 2026-12-28

### Added

- **A card's title history.** A session's header shows the work at hand (**Now: …**); click it for a
  tree of the wide titles the card had and the work done under each. The card's editor and the
  archive's preview show it too, and the search looks in it.
- **A notice when something waits for you on the servers.** An infra Claude's approval (or a password
  desk needs) showed only over its own tab. Now a card at the top of every desk window says what
  waits and where, until you answer; a click goes to it.

### Changed

- Card titles are wide: Haiku names what the whole card is for, not its latest step, and keeps that
  title until the work moves to something else. It also reads only what was said since the last time,
  at about half the tokens.
- **Free rein asks much less, and only for real changes.** Haiku now reads each infra command that isn't
  plainly a read, and you are asked only when it removes something or changes how the remote side
  behaves. A debug pod to read a log, a temporary file or a filter with the word "delete" in it no longer
  ask, nor does cleaning up what Claude itself made. Config edits, `kubectl apply` of a workload and
  service changes always ask now; some went unasked before.

### Fixed

- A card's session split with its servers shows only that card's own tab, not every tab of its
  organization, and coming from another organization's servers no longer lands on the wrong tab.

## [2026.12.27] - 2026-12-27

### Added

- **The conversation is an activity tree.** A session reads down one line, each thing with its icon.
  Your prompts are blue bands across the whole width, so they're easy to find. Tools used in a row
  fold under **Tools called**, with how many of each kind, how long they took and what failed. What
  Claude asks a subagent, the subagent's work so far (folded) and its final answer are rows of their own.
  Each tool shows how it went: its time, that it's running or waiting for you, or that it failed.
- The prompt you're reading under stays pinned at the top, and **Alt+↑** / **Alt+↓** go to your
  previous and next prompt.
- **Fold all** / **Unfold all** in a session's header.
- **Pictures in Desk Control.** A file change waiting for approval (an infra file approval, a
  card's Edit or Write, in its topic or, for a card not mirrored, in the bot's private chat) comes
  as a picture of its colored diff, with line numbers, the diff folded
  in the caption to copy or sent after it as a `.diff` file when long (one with something desk
  would mask stays text). `/board` and `/digest` answer with a picture of the cards (a tall board
  shows fewer cards a column, then counts what it left out), then the text,
  and the new **/time** command sends the Time view's tiles and bars, with Today, This week,
  Last 7 days and This month as buttons.
- **A much more useful Infra topic in Desk Control.** An approval comes as a picture of the
  terminal it will run in (with **Let /screen show a terminal** on and nothing to mask), the
  command its caption, with Claude's reason and a one-line verdict from Haiku, asked at once.
  **Explain** replies with Haiku's breakdown, **Copy** puts the command on your phone's clipboard,
  and a reply with another command edits it (asked again). A long diff comes as a `.diff` file. An
  approved command's result answers its approval (exit code, time, last lines); one that runs
  long gets a message moved on as it runs, with **Stop**. A turn's reply ends with what the infra
  Claude did: its commands with their exit codes, the files it changed, the notes it saved.
- In the Infra topic: **/servers** opens a terminal on a server with a tap, **/quick** sends a
  request you saved (`quick` under `[telegram.orgs.<Org>]`), a voice note goes to the infra
  Claude as its words, a dropped link posts once with **Reconnect**, and with the organization's
  new **Alerts** switch (Settings → Telegram) its new Nagios alerts post with **Investigate**.
- **Remove an organization.** Its Settings pages have a red Remove organization button in their
  header, which opens its Remove page: confirmed, the organization's
  `.desk` goes to desk's new Bin, so desk no longer lists it; its folder stays. Undo, or Restore in
  Settings → Bin, makes it an organization again. Refused while it has cards.
- **Bin.** What desk removes waits in Settings → Bin, to restore, for `[bin] days` (30 by default;
  0 keeps it until you delete it), then goes for good.
- **Import Claude Code session.** A session started outside desk (a terminal, an IDE, another app
  that runs Claude Code) goes on in desk: the palette's **Import Claude Code session** lists them,
  newest first, and makes the one picked a card In progress with its conversation, resuming the
  same session in its folder. A session in a git worktree kept outside the organizations goes to
  the organization of its repository and works in that worktree, which archiving never removes.

### Changed

- An Edit starts folded, with its **+4 −3**: click it for the diff.
- A session's header is shorter: its account, folder, links, artifacts and figures share rows, and
  the status shows once. The message box is a plain line on the pane.
- Desk Control's topics keep their names (a card's key and ticket, "Infra"): the state moved into
  the pinned header, edited in place, so the topics no longer fill with "renamed the topic" lines.
  The Infra topic's header shows the organization's own session and lists the card tabs on one
  line. An infra approval's buttons read **Allow** and **Deny**, and once answered it says how
  (*→ approved*, *→ denied*…).

### Fixed

- A card no longer refuses a link with commas in it (a Grafana or Kibana link carries JSON in its
  address) as "Not a link": the commas inside a URL stay in it, and the links field still splits
  at the commas between links.
- Card sessions no longer compact their conversation at nearly every turn: desk set Claude Code's
  compaction window as `400k`, which Claude Code before 2.1.304 misreads; it is `400000` now.
- Desk's Telegram messages arrive in the order it wrote them: the Desk agent's question could come
  before what it said first.
- An infra pane whose shell's prompt fills its width (fish 3 cuts its prompt to fit) gets its
  command blocks, and so does a shell started inside it: the pane no longer looks busy for as long
  as that shell is open.
- An infra pane's block badges (Claude, exit code, time) no longer land on a line in the middle of
  the output when the last line is full: they go on a line of their own under the block.
- An infra pane, or a card's Claude Code terminal, no longer freezes when more is typed into it at
  once than the system holds: a large paste, and on macOS desk's own setup of a zsh or fish pane.
- Adding an organization outside the search folders says why first, so a long path no longer cuts
  the reason off.
- A card's worktree is made where its folder is when that folder is reached through a symlink
  (on macOS every folder under `/var`): the card no longer points at a path that doesn't exist.

## [2026.12.08] - 2026-12-08

### Added

- **Setup wizards.** The Desk agent sets desk up with you from the conversation, one question at a
  time, so you never edit a file or open Settings: the quick start (Claude login, a search folder,
  your first organization, an account for its tickets and code, your first card), and wizards for
  an organization, GitHub, GitLab, Jira, Linear, Telegram, servers, the ticket workflow, worktrees
  and Zed. It reads what is set up and what is missing first (`setup_status`) and skips what is
  done. **Set up desk**, in its empty conversation and in the palette, starts the quick start.
- **Tokens without the chat.** When the Desk agent needs a token it asks with `secret_ask`: once
  you allow it, a masked box opens above its message box, with **Create token ↗** (and **Sign in
  with GitHub/GitLab** in builds that have it); desk saves what you paste where it belongs, as
  Settings does, and Claude only hears that it was saved. Not from the phone: secrets are typed in
  desk's window only.
- **Free rein for the infra Claude** (dangerous, off by default). Per organization, in Settings →
  its Servers part, inside an orange warning (`[approvals] free_rein`): the infra Claude's commands
  run without asking, except those that remove or destroy something, stop or restart a service,
  reboot, overwrite a file, touch the firewall, or that it marks critical. Deny lists, file
  changes and secrets still ask.

### Changed

- The Desk agent's button moved from the window's bottom right corner to the toolbar, next to
  **New card**: a round pastel green button with the agent's icon. Its floating card still opens
  at the bottom right.

## [2026.12.07] - 2026-12-07

### Added

- **Time.** The sidebar's Time, under All cards, shows where the time went for Today, This week,
  the Last 7 days or This month: your active time in desk beside your Claudes' working time, cards
  finished and the median cycle time, a bar per day, the time by organization, card (a click opens
  its session) and label, and the phases of the cards finished (the median time in each column,
  cycle and lead time); Copy puts it on the clipboard as Markdown. Your active time is counted as
  WakaTime does: pointer and typing in the focused window are heartbeats, 2 minutes without one
  end a stretch, on the card in view. Cards now remember the columns they went through. It all
  stays in `time.jsonl` beside the board. The Desk agent reads it too (`time_report`).

- **Desk agent.** desk's own Claude, for desk itself: press Ctrl+Shift+A or the round button at the
  bottom right of the window and it floats over the view you're in, like a support chat (its own
  message box, its permission box, Stop, Start fresh, full window; Esc puts it away; drag its corner
  to resize; a dot on the button while it works, asks or has an unseen answer; kept open across
  restarts), or click **Desk** at the top of Agent Sessions or pick it in the palette for the full
  window, and ask in plain words. It works the board across
  every organization (makes, moves, edits, archives, starts, stops and messages cards, each move and
  edit undone by the toast), reads the digest, tickets, alerts, CI and plan usage, and reads and
  changes desk's `settings.toml` and each organization's `desk.toml`, a change shown as a diff
  that waits for your approval, as deleting a card does. Secrets stay hidden and are never
  written. It runs on your own Claude profile, no organization's account or MCP servers, and it is
  the same conversation as the desk Claude in Telegram's General chat: ask on the phone, go on in
  the window. Its header's circular arrow starts afresh, as `/forget` does. It is also desk's guide
  for newcomers: it has desk's whole documentation compiled in (`docs_search`, `docs_lookup`,
  `docs_read`, and every page listed in its prompt), searched without any AI model or network:
  each section and reference table row ranked by BM25F, typos fixed, the everyday words of the new
  Glossary page read as desk's ("log in", "org", "phone"), each answer with the sentences that
  matter and its link; `docs_lookup` finds an exact key, setting, file, command, tool or Telegram
  command by name. It answers *how do I…* step by step with the real buttons, keys
  and settings and the page to read more, offers to do the step itself, and suggests one fitting
  feature at a time. When a choice is yours it asks with Claude's question box, in the window, the
  floating card (digits and Enter work there too) or on the phone (a button per option).
- **Claude login check.** At start desk asks Claude Code whether your own account and each
  organization's own profile can run it. When `claude` isn't installed, an account isn't signed in
  or its login expired, or later a session fails on its login, the new **Set up Claude** dialog
  lists them: **Log in** runs `claude auth login` for that account in a terminal inside the dialog
  (as a Claude subscription, Anthropic Console or SSO account), and without Claude Code it shows
  the install command to copy. **Later** leaves a **Claude login** chip in the toolbar, and
  **Settings → General** shows every account's state with **Log in**.
- **Help in Settings.** Every part's title, Telegram's sections, each account's card and its
  token have a **?** that opens the page of the docs explaining them, in your browser.
- **Any ACP editor.** Settings → IDE explains how to use desk from any Agent Client Protocol
  client, not only Zed: the command to give it (`desk acp`, with the path desk would use), a
  snippet to copy, and what the editor can do; the [Editors](https://desk.domivega.com/sessions/editors/#other-acp-clients)
  page has a section for other clients.
- **Account tokens, quicker.** Each GitHub, GitLab, Jira, Linear and Bitbucket account's token has
  **Create token**, which opens the service's page for one, with the scopes desk needs already
  picked on GitHub and GitLab; the fields' hints say the defaults desk uses when they're empty
  (github.com, gitlab.com).
- **Sign in with GitHub or GitLab** on their account cards: the code to enter, Copy and Open, and
  the token filled in once you have (OAuth's device flow, no secret). It works once the build
  carries desk's OAuth apps' client ids; until then the button says to create a token instead.
- **Add organization.** The **+** beside Organizations in the sidebar, or **Add organization** in
  the palette, lists your search folders' subfolders that aren't organizations yet (type to filter);
  pick one, or type a new name to make its folder, and desk gives it a `.desk/desk.toml` and opens
  its Settings page to set up its accounts. The preview on **Settings → Search folders** offers the
  same folders as chips, and the Desk agent can do it on request (`org_add`, which you approve).

### Changed

- **Settings moved to the toolbar.** The gear (now a cog) is at the top right beside the archive
  box, since the settings are desk's as well as the organizations'; the sidebar's Organizations
  header keeps Reload. The IDE switch reads **Zed and other ACP editors**: it always let every
  ACP client in or not.
- **Only configured organizations show by default.** A search folder's subfolder is an organization
  when it has a `.desk` folder (desk's own, made for any organization you set up or used), no
  longer every subfolder. To list every subfolder again, turn on **Every subfolder** for that folder
  in **Settings → Search folders** (`all = true` in `settings.toml`). Nothing vanishes from your
  board: at start, desk gives a `.desk` to each subfolder you have cards in. The **Only with
  desk.toml** switch is gone (a file's `only_toml` still counts).

### Fixed

- **The Desk agent answers again.** desk's sandbox hid desk's own program whenever desk ran
  from inside an organization's folder, so its Claude had none of desk's tools and gave empty
  replies. desk's program is now always reachable inside the sandbox, for every card too. Its
  session no longer offers a card's **Start working**, which sent "Start working on this card."
- **Settings → General shows SOUL again**: it had slipped onto the Search folders page.

## [2026.12.06.1] - 2026-12-06

### Added

- **This machine in the infra workspace.** Every organization now has the host `local` in its
  Servers view, a shell on this machine with no SSH, even without a servers file. A card's Claude
  hands cloud and cluster CLI work (aws, gcloud, kubectl, helm, terraform…) to the infra Claude,
  which runs it there in a pane you watch and approve, instead of running it in the card.
- **Server memory.** The infra Claude's notes about a server now have a Pinned section that always
  reaches it whole, however long the file grows, and Claude curates them: it pins what always
  matters (the OS, shell quirks, rules never to break), replaces or removes notes that went stale
  and merges notes about one thing. **Edit notes** on the focused pane's header opens that
  server's notes.
- The infra Claude knows each pane's shell (bash, zsh, fish or PowerShell, also a shell started
  inside with `sudo -i`) and writes its commands in that shell's syntax, so a fish server no
  longer gets bash-only commands.

### Changed

- Server notes live in the organization's folder, `<Org>/.desk/servers/<server>.md`, beside its
  servers file; each moves there from `~/.local/state/desk/infra/notes/` the first time it is used.
  **Open server notes** opens the organization's folder.

### Fixed

- A card's session view keeps its infra session beside the chat after desk restarts.
- A server pane no longer loses its command blocks once 10,000 lines of output have gone by:
  commands kept running but showed as plain text, without their box and number, until a `clear`
  brought them back for a while.

## [2026.12.06] - 2026-12-06

### Changed

- A card's Claude now compacts its conversation at about 400K tokens instead of 200K.

### Fixed

- **Infra panes losing their blocks and prompt:** a pane resized while its SSH shell was still
  opening kept the old width on the server, so fish drew long commands over the prompt and
  output. The server now gets the pane's real size as soon as the shell opens.
- `clear` in an infra pane no longer erases desk's history: the screen moves up into the
  scrollback, so the blocks before it stay where they were and the next ones come out right.
- A command that wraps at a space keeps that space in its block (`| tr` was read as `|tr`).

## [2026.12.05.2] - 2026-12-05

### Fixed

- **No more console windows on Windows.** git, Claude and the other programs desk runs no longer pop up a cmd window each time.
- On Windows, the Search folders page shows and saves the full path (`C:\Users\…\Work`) instead of `~/Work`, and a `~` in `DESK_ROOT` or a folder (`~/Work` or `~\Work`) is read as your home folder.

## [2026.12.05.1] - 2026-12-05

### Added

- **Suggested next.** When Claude asks you to run a `!` command or expects a short answer, it
  now offers it above the message box: Send it in one click (a command runs), Edit it in the
  box, or dismiss it. No more copying commands out of the reply.

## [2026.12.05] - 2026-12-05

### Added

- **Projects found by themselves.** A repository whose files a card's Claude edits or writes
  joins the card's workspace (with Undo), even without `add_project`.
- **Haiku approves harmless infra commands you left waiting.** Turn on Settings → the
  organization → Servers → Let Haiku approve harmless commands (`[approvals] review`, off by
  default): a command the infra Claude has waited a minute on runs when Haiku understands all of
  it and it edits or removes nothing and changes no service; otherwise it keeps waiting, and the
  card's Claude is told to wait for you. Ctrl+C then goes unasked.

### Changed

- **Open in Zed** no longer opens the whole organization for a card without a folder of its own
  once it has projects.
- The infra Claude's conversation no longer shows your answers to its approvals ("✓ approved:
  …" with the command, or a file edit's whole diff). They stay in the session's report and the
  audit log.

### Fixed

- Desk Control no longer stops updating a card's topic when it renames the topic to the name it
  already has (Telegram's `TOPIC_NOT_MODIFIED` is now taken as nothing to do).

## [2026.12.04.1] - 2026-12-04

### Added

- **pihelm.** desk's agent has a name and a SOUL: every Claude desk starts (cards, ad-hoc
  sessions, the workspace, drawings, leads, the desk Claude on your phone, the infra Claude) is
  pihelm, and asked "who are you" it says so, with the model it runs on, its role, organization
  and card, and what it can do there. Rewrite the SOUL in Settings → General, or for one
  organization in its `.desk/SOUL.md`.
- **desk sets Zed up.** With Settings → IDE → Zed on, desk adds itself to Zed's agents
  (`agent_servers` in Zed's `settings.json`), keeping your comments and layout, at each start and
  on Save; a file already right is left alone.

### Changed

- **Open in Zed** opens the card's whole workspace in a new Zed window: its folder (or worktree)
  and every project added to it. Zed lists a card's thread for any of those folders.

### Fixed

- desk no longer crashes when an infra pane's shell marks a command's output without marking
  its prompt first (fish's own marks and desk's arriving doubled).

## [2026.12.04] - 2026-12-04

### Added

- **Ad-hoc sessions**: a Claude in an organization with no card to set up (no title, notes,
  ticket or worktree). <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>N</kbd>, the toolbar's New session
  button or the palette's New session opens one, in an organization or one of its folders, and Desk Control's `/session Acme/api
  <question>` from your phone; it stays off the board, listed in Agent Sessions and named by
  your first message, and Put it on the board makes it a card.
- **Line-by-line code reviews**: a card's Claude (and the desk Claude) reads a pull or merge
  request's change with its lines numbered (`pr_diff`) and reviews it with comments on specific
  lines (`pr_review`'s `comments`). On GitLab they go out as one real review, published
  together with its summary and marked as requesting changes when it does; on GitHub as one
  review. Every line is checked before anything is sent, and you see each comment before you
  allow it.
- **Your editor (Zed)**: turned on in the new **Settings → IDE** (off by default), `desk acp`
  makes the running desk an agent for Zed (any Agent Client Protocol editor). Add it under `agent_servers` in Zed's settings and its agent panel lists the
  cards of the project you have open, replays their conversation and talks to the same session
  desk shows, live in both; a new thread is an ad-hoc session, and a permission can be answered in
  Zed or desk. A session's **Open in Zed** button opens the card's folder (its worktree) in Zed,
  with that card's thread first in the list.

### Changed

- **Cards name themselves**: Haiku titles every card from its request and conversation once
  its session rests after a turn, and again later when the work has turned into something
  else, no Improve needed; never twice about the same conversation. A title you write in the
  card's editor stays yours.

### Fixed

- A card's artifacts are only the pages its session published (no longer an Artifact type or
  a page it only read), and each is listed by its title instead of its id.
- desk no longer crashes when the desktop's session bus goes away (a desktop session restarting)
  after it showed a notification.
- Sentry: a window lost and opened again is a warning, not an error issue.

## [2026.12.02] - 2026-12-02

### Changed

- **Desk Control's tool messages**: a card's tools in its Telegram topic are now one message per
  run, edited as tools come, instead of a new "🔧 2 tools" message for every few. Its summary shows
  the count and the latest step; inside, each command reads as the description Claude gave it, and
  files and arguments as code, with your home folder as `~`.

### Fixed

- Desk Control's tool summaries no longer show Markdown escapes (`\/`, `\&`) literally, and paths
  in them are no longer turned into bot commands.
- Telegram closing desk's connection to start a fresh one (HTTP/2 GOAWAY) is no longer reported
  to Sentry as an error: it is the network, and the next poll reconnects.

## [2026.12.01.2] - 2026-12-01

### Fixed

- A Claude running `desk --help` (or any argument desk doesn't know) no longer opens a second,
  empty desk window: unknown arguments print the commands and exit, and `desk` inside a
  session's sandbox refuses to open a window.

## [2026.12.01.1] - 2026-12-01

### Changed

- **Command blocks in nested shells**: a shell started from an infra pane (`sudo -i`, `su -`,
  `sudo -u www-data bash`, `ssh` to another host, `docker exec -it … sh`) gets desk's shell
  integration too, so its commands show as blocks instead of plain text.

### Fixed

- A selection in an infra pane stays on its text when the pane scrolls, instead of staying put
  on the screen, so more than a screen can be selected and copied: drag past the pane's top or
  bottom edge to scroll, or turn the wheel while dragging.
- Pasting text with Ctrl+V could stop working for the rest of the session on KDE Plasma (and
  other Wayland desktops) after one paste found nothing or a program that never answered.

## [2026.12.01] - 2026-12-01

### Added

- **Move a ticket from the Tickets view**: click its status to pick where it goes (Jira's
  transitions, Linear's states, a GitHub or GitLab issue open or closed), without making a card. A
  card that links it follows to the matching column.
- **Claude works tickets**: every card's Claude, and the desk Claude in Telegram, can read any
  ticket of the organization's trackers (Jira, Linear, GitHub, GitLab) and, when you ask, move it,
  change its title or description, or comment on it (`ticket_read`, `ticket_move`, `ticket_edit`,
  `ticket_comment`). You allow each change first: in the card's permission box, or with Allow and
  Deny in the Telegram chat.
- **Claude works pull requests**: `pr_read`, `pr_comment`, `pr_review` (approve, ask for changes,
  comment) and `pr_merge` (merge, squash or rebase) for any GitHub pull request or GitLab merge
  request of the organization, for every card's Claude and the desk Claude, each change allowed by
  you first.
- **More ticket tools for Jira and Linear**: `ticket_read` also gives who a ticket is assigned to
  and its latest 10 comments; `ticket_edit` also changes the assignee (you, nobody, or someone by
  name or email), the priority and the labels; and `ticket_search` finds tickets by text (or a JQL
  query for Jira) whatever their status or assignee.
- GitLab issue links are recognized on cards, with their open or closed state.
- **Instructions for the infra Claude**: Settings → an organization → Servers has a field for what
  every infra Claude of the organization is told on top of desk's own rules (how its servers are
  run, what never to touch), kept as `[servers] instructions` in its desk.toml.

### Changed

- The infra Claude's conversation no longer lists the commands it runs or the files it reads and
  writes: commands show in their pane and file changes in their approval, so the conversation keeps
  to what you and Claude say. The session report and the audit log still have every call.
- The canvas groups the shells one Claude ran into one **Shells ×N** node, with how many are
  running, done and failed and the latest commands, instead of a node per shell.

### Fixed

- A Jira link to a site the organization has no `[[jira]]` account for shows "no Jira account" on
  its chip, like other providers' links, instead of a warning reported to Sentry on every check.

## [2026.11.29] - 2026-11-29

### Changed

- A selection in Claude's reply goes on across paragraphs, list items, quotes and code blocks,
  copied as one text, instead of stopping at the end of the paragraph it started in.

### Fixed

- A server error named only by its text (Telegram's "Bad Gateway", "Service Unavailable") is no
  longer reported to Sentry as an error of desk's.

## [2026.11.26.1] - 2026-11-26

### Fixed

- Telegram being unreachable (no network, a dropped connection) is no longer reported to Sentry
  as an error of desk's.

## [2026.11.26] - 2026-11-26

### Added

- **More to Sentry, each behind its own switch** in Settings → Diagnostics, all off by default:
  - **Errors:** desk's own failures it only showed as a toast: link checks, ticket moves,
    Telegram, SSH, a Claude that ended badly. Failures of your setup (a 401, a timeout, a server
    down) stay out.
  - **Freezes:** a window that stops answering, with every goroutine's stack.
  - **Breadcrumbs:** the actions before an error or crash.
  - **Logs** and **Metrics:** desk's own lines; turn time, tokens and cost by model.
  - **AI agent monitoring:** each card turn as a span with its tools, model, tokens and cost.

  No card's words are sent, nor the machine's name.
- Release tags become Sentry releases with their commits, given the `SENTRY_AUTH_TOKEN` secret.

### Changed

- **desk reports its own crashes to Sentry instead of New Relic.** Give it your Sentry project's
  DSN in **Settings → Diagnostics** (`[sentry] dsn`, or `SENTRY_DSN`): crashes arrive as fatal
  issues with the crashing goroutine's stack trace and the version that crashed, the full trace
  attached. Nothing is sent without a DSN. `[newrelic]` and `NEW_RELIC_LICENSE_KEY` are no longer
  read.
- An autopilot's cards move their tickets with their column, as any card does: a card in Review
  moves its Jira ticket at once, instead of waiting for the autopilot to reach Done.

### Fixed

- A card's organization field no longer says "No folder like that" for a folder that's there but
  has no `desk.toml` while *Only with desk.toml* is on: it says the folder has no `desk.toml`.
- The infra workspace no longer restores a tab whose folder is gone: its Claude failed to start
  with `fork/exec …/bwrap: no such file or directory`.
- On NixOS without bubblewrap on `PATH`, every Claude desk started flashed Claude Code's
  "bubblewrap (bwrap) not installed": desk now puts the Nix store's bwrap on `PATH` for them.

## [2026.11.25] - 2026-11-25

### Changed

- **Desk Control reads better on a phone**:
  - **Topic names:** a card's topic is named short, by its state, key and ticket (`🟢 DESK-12 :: ABC-123`). The title is in the pinned header.
  - **Pinned topics:** with your account logged in, the Infra and General topics stay pinned at the top of the topic list.
  - **Messages:** they use Telegram's rich text:
    - who said what is in bold, with a divider between messages
    - a run of tools is folded under "🔧 N tools"
    - the header lists links with a cost footer
    - a permission request shows its command as a highlighted `sh` block
    - long replies arrive as one message instead of several.
  - **Done and archived cards:** their topic is deleted instead of closed, so the list keeps only work under way. The desk Claude and `/card` still reach the card, and it gets a new topic if it comes back to the board.

## [2026.11.24] - 2026-11-24

### Changed

- **Claudes that cost less per turn**: a card's Claude compacts its conversation at about 200K
  tokens instead of near its 1M window (your own `CLAUDE_CODE_AUTO_COMPACT_WINDOW` wins), and
  loads only desk's tools, not your own MCP servers, unless Settings → General's **Cards use my
  MCP servers** is on. It gets the server and lead tools only when its organization has servers
  or desk's roles. The workspace, lead and Telegram Claudes carry only the tools they use,
  Explain and Learn skip your MCP servers (Explain also the project's `CLAUDE.md`), Improve sees
  them only when cards will, and
  the infra Claude no longer gets a terminal block's output again once it has seen it.

### Fixed

- A `ci_failed` trigger no longer loops: a round's failures of one link come as one message, a
  card is told at most 3 times a day, and a tell no longer counts as your go-ahead past a budget.

## [2026.11.23] - 2026-11-23

### Changed

- **Settings, rebuilt**: desk's own pages (General, Search folders, Telegram, Keyboard shortcuts,
  Diagnostics) come first, then each organization opens in the nav to a page per part
  (Accounts, Ticket workflow, Git & review, Triggers, Models, Company, Servers, About me) instead
  of one long page; a search box finds a page by what's on it. New there: the phone's Telegram bot
  and New Relic crash reports, an organization's worktrees, worklog per Jira or Linear account,
  its triggers (added and edited as cards) and its Company budgets.

### Added

- **Digest & work time**: the sidebar's Digest writes your standup from the board (done, in
  review, blocked and in progress, by organization, for today, since yesterday or the last 7 days),
  with Copy; a `digest` trigger sends it to your phone. desk keeps how long each card's Claude
  worked, shows it there, and with `worklog = true` on a Jira account logs it on the card's issue
  when the card goes to Done (a comment on Linear).
- **Triggers**: `[[trigger]]` rules in an organization's `desk.toml` act by themselves. A new
  ticket assigned to you makes its card (started, if you like), a failed CI run on a card's pull
  request tells its Claude to fix it, a monitoring alert that lasts opens an investigation card,
  and a schedule makes a card at a time of day on chosen days. Nothing is done twice, and a new
  trigger doesn't act on what was already there.
- **Your phone**: a Telegram bot (its token under `[telegram]` in `settings.toml`, paired by
  sending it `/start`) brings cards that need you to your phone while desk isn't in front of you.
  Permission requests come with Allow and Deny, a question's options as buttons, and a reply to a
  card's message goes to its Claude.
- **Desk Control setup**: Settings → Telegram logs in as your own Telegram account (the code and
  2FA password asked in desk) to make a "Desk Control" chat folder and a private forum group per
  organization you turn on, with the bot as their admin; or send `/link Acme` in a group you made.
  Each organization is off until you pick what its group gets: Notify, Summary or Full. A login
  that doesn't finish isn't kept, a session Telegram refuses asks you to log in again, and Set up
  waits out Telegram's "slow down" between groups.
- **Card topics**: in a mirrored organization's group, every card with a conversation gets a
  Telegram topic named by its state (🟢 working, 🟡 your turn, 🔴 blocked…) with a pinned header
  of its column, links and cost. Its conversation follows in rich text, its permission requests
  come with Allow once, Deny and Allow every, a question with its options, and what you write in
  the topic goes to its Claude, pictures and files too (`/stop` stops its turn); the group's menu
  lists its commands. Done or archived closes the topic, a
  restore reopens it. What looks like a token is masked before it's sent.
- **The General chat**: the bot's private chat works with the whole board. `/board`, `/inbox`,
  `/find`, `/card DESK-12` (with Start it or Stop its turn), `/new @Acme fix the login !high`
  (read as the new card dialog reads it, with Improve it and Start it), `/tickets`, `/alerts`,
  `/ci`, `/digest`, `/company` (the Company in words), `/usage` (each Claude account's plan
  limits), and `/always` and `/mirror` to change what comes to Telegram. Anything else goes to the
  desk Claude, which reads cards and the digest, looks at pictures, makes or messages cards when you
  ask, and keeps its conversation over restarts. With topics on for the bot in BotFather, the chat
  gets Board, Inbox, Digest and Settings topics, each with a pinned message that follows the board;
  cards that need you come to Inbox.
- **Voice notes in Telegram**: a voice note in a card's topic or the bot's chat reaches Claude as
  its words, transcribed by Telegram itself as your logged-in account (Telegram Premium).
- **Quiet hours and your own masking for Telegram**: Settings → Telegram's **Quiet hours**
  (`22:00-07:00`) send desk's messages without a sound then, and **Also mask** takes a regular
  expression masked like a token in everything that goes to Telegram.
- **Pictures and reviews in Telegram**: `/drawings` sends drawings as pictures and `/canvas` a
  card's canvas; a Claude's drawing suggestion comes as the drawing it would make, with Approve,
  Rework (your next message goes back to that Claude) and Dismiss; `/review` in a card's topic (or
  `/review DESK-12` in the private chat) sends its branch, commits and files with the diff as a
  file, and Merge, Push and Open PR, each asked twice; `/widget` puts the board in the private chat
  as a live widget (column counts, the cards waiting on you, a tap posts one) that keeps following
  the board after desk restarts.
- **The Infra topic**: an organization with servers gets an Infra topic in its group, named by its
  infra Claudes' state, its header listing each infra session and what its terminals run. The
  infra Claude's replies follow, a command or change waiting for approval comes with Approve, Deny
  and Always, and what you write there goes to that Claude. A card's own infra session asks in the
  card's topic instead. `/screen` sends a picture of a terminal, once "Let /screen show a
  terminal" is on in Settings → Telegram (as masked text when something on it would be masked).
- **Review & ship**: with `[git] worktrees = true` in an organization's `desk.toml`, each new card
  in a git repository works on its own branch and worktree (`<repo>/.worktrees/desk-n`). Its
  session's new Review button shows the branch's commits and every changed file as a diff, and
  ships it: Push, Open request (a GitHub pull request or GitLab merge request, linked to the card)
  and Merge (a fast-forward of main, confirmed with a second click; the card goes to Done).
  Archiving the card removes its worktree when nothing is left uncommitted.
- **Board tools for Claudes**: a card's Claude has `cards` and `card_read`, to see its
  organization's board and read any of its cards (notes, links, last messages), and
  `card_create` and `ticket_create`, which make a new card or the card's ticket and answer at
  once with its key or why not. The workspace and autopilot Claudes can read the board too.
- **Linear**: a `[[linear]]` account (Settings → + Linear) with a personal API key makes Linear
  issues tickets like Jira's: links and bare keys (ENG-12), their state on the chip, your
  assigned issues in Tickets, a card's ticket created in its first team, issues following their
  card's column (`[linear.status]`, `ignore`, `sync`), `ticket_status`, and Learn reading its
  teams' states.
- **Add and edit servers from the picker**: the server picker (double-click Servers) ends with a
  New server row, and the selected server has Edit (Ctrl+E). Both open a form with the name,
  address, port, user, key file, group, description and vault password; Enter saves it to the
  organization's servers file, changing only what you changed.

### Fixed

- A card's Claude that asks for a new card (when its own card already has a ticket) is now told
  the card was made and its key. It used to hear nothing, think the request failed and ask again,
  which made the same card twice.

### Security

- `settings.toml` is now written readable by you alone (0600), since it can hold the phone bot's
  token and the New Relic key.

## [2026.11.20.1] - 2026-11-20

### Added

- **Claude changes the servers file for you**: a card's Claude and the infra Claude have
  `servers`, `add_server`, `edit_server` and `remove_server`. Say "add web4 and web5, user deploy,
  key ~/.ssh/acme, in group eu/web" and Claude writes the blocks: address, user, port, key (with
  `IdentitiesOnly yes`), group, description and any other ssh option. Every change asks you
  first and shows the file and the change as a diff; the servers show in the infra workspace as
  soon as it's written. Passwords in the file (`#@ password-raw`) show as `[hidden]`, and Claude
  can't write one.

## [2026.11.20] - 2026-11-20

### Changed

- New Relic gets crashes only: no frame or link timings, no Go runtime metrics. A crash's error
  now says where in desk it happened (so different crashes group apart) and which version
  crashed; crashes in C code (a GPU driver's signal) are reported too.

## [2026.11.19.4] - 2026-11-19

### Added

- **New Relic for desk itself**: with a license key in `settings.toml` (`[newrelic]`) or
  `NEW_RELIC_LICENSE_KEY`, desk sends its crashes (at the next start, with the whole trace), the
  errors it notes in `crash.log`, how long its frames and link checks take, and the Go runtime's
  metrics to your New Relic account. Without a key it sends nothing.

## [2026.11.19.3] - 2026-11-19

### Fixed

- An autopilot moved to Done takes its cards to Done too: they are one piece of work. Its cards no
  longer stayed behind, listed in Agent Sessions under an unrelated card.

## [2026.11.19.2] - 2026-11-19

### Added

- An autopilot's cards show under it: indented right below it in the sidebar's Agent Sessions, as
  nodes wired from its session on its canvas (where it now opens; a click opens a card's session),
  and next to it in the Company view, tied to it by dashed tethers.
- **Server panes act like Konsole or Kitty**: Shift+Page Up/Down page through the scrollback,
  Shift+Insert pastes and Ctrl+Insert copies, and Ctrl+click opens a URL (underlined while Ctrl
  is held over it), whole even when the terminal wrapped it over several rows.
- **The primary selection, as in X terminals**: what you select in a pane can be pasted with a
  middle click in any window, and a middle click in a pane pastes the text last selected with the
  mouse anywhere. On macOS, Windows and GNOME, it pastes what you last selected in desk.

### Changed

- Only one desk runs on a board at a time: a second one says desk is already running and quits,
  instead of each saving its own copy of the board over the other's.
- The Tickets view offers no autopilot checkbox for a ticket that already has a card, and a ticket
  checked before its card was made is left out of the autopilot.

### Fixed

- A power cut while saving can no longer leave the board empty: it is synced to disk before it
  replaces the old one. desk also keeps an earlier copy, `board.json.bak` (at most about an hour
  older), and opens it when `board.json` doesn't read.
- Ctrl+← and Ctrl+→ move a word in a server pane and a card's terminal, as in any terminal.
  Shift, Alt and Ctrl with the arrows, Home, End, Delete, Page Up/Down and the F-keys reach the
  program now instead of sending nothing, and Ctrl+Backspace sends `^H`.
- While a pane shows the server password's box, nothing pasted reaches its prompt (a pasted line
  could have run behind the box), and the password is never typed once the prompt has gone or
  you cancelled, however close the timing. With boxes on two panes, each one's Cancel and Try
  again act on its own pane.

### Security

- desk's data folder (`~/.local/share/desk`: the board, conversations, pasted images) is readable
  by you alone. It was readable by every user of the machine, and conversations hold commands,
  their output and servers' details. Existing files are fixed when desk starts.

## [2026.11.19.1] - 2026-11-19

### Changed

- Getting a server's password for a sudo prompt (<kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>P</kbd>)
  shows in the pane what desk is doing, step by step with its time, as the connection box does:
  looking it up in the vault, waiting for your master password, unlocking, typing it. It replaces
  the "Loading password…" dialog. **Cancel** (C or Esc) stops the fetch, and a password that comes
  after never gets typed. A failed fetch stays with its error, and **Try again** (R).

### Fixed

- Claude no longer fails to start ("bwrap: Can't mkdir …" or "Can't mount on symlink destination")
  when another organization's folder is a symlink, such as a synced folder kept elsewhere: its wall
  now goes on the folder the link points at.

## [2026.11.19] - 2026-11-19

### Added

- **Autopilot for several tickets.** Check tickets in an organization's Tickets view and start an
  autopilot: a card per ticket, run by one Claude that starts them (as many at once as you pick),
  answers their questions and permission requests, and steers them, without doing their work.
  Only what it can't decide reaches you, and only its card notifies you. At the Supervised level
  it decides reading and local edits; at Autopilot, everything inside the cards' folders. Changes
  outside them always ask you, unless you allowed them in the dialog in your own words. desk holds
  it to that: it can allow a change outside only by quoting what you allowed. Its cards' tickets
  move once you move it to Done. An optional budget for the whole group pauses every card past
  it. The board's search finds its cards.

### Changed

- Typing or copying a server's password from a vault shows "Loading password…" until it arrives,
  with Cancel (Esc). On a slow vault, Enter at sudo's prompt no longer goes before the password.
- When the infra Claude exits with an error, its chat says why (what Claude Code printed), not
  only the exit status.

### Fixed

- desk no longer crashes when a program in a terminal asks for a scroll region taller than the
  pane.

## [2026.11.17] - 2026-11-17

### Added

- **The infra Claude edits files properly.** It reads and changes a server's files with its own
  tools (`file_read`, `file_edit`, `file_write`) over the connection, instead of `printf … | cat >`
  in your pane. Every change asks you as a diff; the file is written atomically keeping its owner
  and mode, only if it's still what Claude read, and desk keeps the old content. Files up to 64 MB
  (a big one read a window at a time), binary ones as base64, on Linux, BSD and macOS servers;
  `sudo` works with passwordless sudo.
- **Cards write the files their servers get.** A card's Claude writes a config, unit or script with
  its own context and agents and hands it over with `desk peer file`; the infra Claude checks it
  against the server and places it, and you approve the diff, which names the card.
- **Servers reached from another one.** A machine reached only from one of your servers, with a
  key that lives there, gets `#@ on` and `#@ via` in the servers file: desk connects through that
  server and runs the ssh there, so panes, the files panel, the file tools and port forwards work
  on it and the key stays put. The infra Claude adds these itself (`add_host`, approved) instead of
  running ssh inside a pane.
- **Ticket workflow.** An organization whose statuses mean something of their own (its "Test" is
  "deployed to the testing environment") gets a Ticket workflow in its settings: write how its
  tickets move, or where to read it, and Learn has Haiku turn it, with the Jira projects' statuses,
  into each column's status, the statuses others move tickets to, and rules for the card's Claude,
  all shown to check before Save. Then every card's Claude follows the rules and can move its
  ticket itself (`ticket_status`), a ticket someone moves takes its card to the matching column,
  and desk never moves such tickets back. Moving a card yourself still moves its ticket, and a
  ticket desk couldn't move (someone else's) doesn't pull the card back.
- **Who am I.** Tell desk who you are (Settings → General): your role, what you know, how you like
  the work done. The Claudes desk starts for you (card sessions and their terminal, workspace,
  leads, drawings, infra, Improve with Claude) are told, to focus their answers and choices on you.
  An organization can add who you are there, or, with Extend from global off, replace the global
  one.
- **Model providers.** An organization's settings take a Model provider: OpenRouter or any other
  Anthropic-compatible endpoint, its API key, and the models it puts in place of Opus, Sonnet and
  Haiku. Each tier says what it is for, with the models that come close to it, or a custom one with
  a warning about what desk may get wrong on a model it doesn't know. **Models** picks which of
  desk's Claudes run on it (card sessions, Improve with Claude, Explain, workspace, leads, drawings,
  infra) and which stay on the Claude subscription, and the model each company role runs on. A
  session on a provider shows it in place of the plan's limits.

### Fixed

- Telling a card's Claude it's done ("you're done", "that's all") moves the card to **Done**; it
  stayed in Review. Claude finishing by itself, or after desk's own messages, still only puts it in
  Review.
- Improve with Claude runs under the organization's own Claude profile on macOS and Windows.
- git and ssh in sessions of an organization on the default Claude account work again when
  `~/.ssh/config` or `/etc/ssh/ssh_config` is a symlink (NixOS, home-manager): the sandbox showed
  them as nobody's and ssh refused them ("Bad owner or permissions"). Profiles already had the fix.

## [2026.11.16.5] - 2026-11-16

### Changed

- The Company view is dark: dark paper and muted pastels in place of its bright cream sky.

## [2026.11.16.4] - 2026-11-16

### Changed

- The sidebar's sessions show their status as an icon instead of a colored dot: a spinner while
  Claude is working, a speech bubble on your turn, a struck-through circle when blocked, a cross
  when failed, an eye for review.
- Reload and Settings in the sidebar's Organizations header are icons (a circling arrow, a gear),
  named on hover.

## [2026.11.16.3] - 2026-11-16

### Changed

- **Pasted images in the message box.** An image pasted in a session's message box goes in as
  `[Image 1]`, as in Claude Code: a badge in the text that edits as one piece (arrows step over
  it; Backspace, Delete or the thumbnail's × removes the whole image), with its thumbnail and name
  above the box. It reaches Claude as an image of the message instead of a file path, so a
  message holding one is never run as a `!` shell command, and the images stay with an unsent
  draft.

### Fixed

- Ctrl+Backspace and Ctrl+Delete delete a word again in desk's text boxes (Linux and Windows).

## [2026.11.16.2] - 2026-11-16

### Added

- **The company.** Every card's Claude can hand work to desk's roles with the Agent tool: a tech
  lead who plans and briefs the others, an architect, a senior developer, QA, DevOps, security,
  and the organization's own CTO, CISO and CFO. Each gets a brief and answers with a short result
  ending in a verdict (ready, blocked, partial). The organization's own CLAUDE.md, skills, agents
  and workflows come first; one of its agents named like a role takes its place, and its
  `desk.toml` can map, skip or turn off desk's roles (`[company]`). Cards get them whether or
  not they run as an agent.
- **Department leads.** Each organization has an Engineering, a Security and a Finance lead:
  long-running Claudes that only read and keep the department's decisions from card to card. A
  card's Claude briefs one with `ask_lead` (objective, where to look, limits, done-when, the
  decision needed); the answer comes back into its conversation. The infra Claude is the
  organization's Infra lead.
- **The Company view.** The sidebar's Company shows every organization's Claudes as a pastel
  solar system around you: executives, department leads and cards on three rings, halos while
  they work, stickers when a card needs you, hand-offs flying between them, and sticky notes for
  the cards waiting on you. A click opens the card's session.
- **Who decides what.** Every card's Claude is told the organization's decision rights
  (architecture: CTO, security: CISO, spending: CFO, merge: tech lead, deploy and access: you),
  which `[company.decides]` changes.
- **Budgets.** `card_budget` and `day_budget` in `[company]` cap what an organization's sessions
  spend; a card over one pauses, what other Claudes send it waits, and your next message
  continues it.
- **The company log.** Every hand-off between an organization's Claudes (subagents, leads, the
  infra Claude) and what came back, verdict included, goes to `<Org>/.desk/company/log.jsonl`.

### Security

- **One organization's Claudes stay in it.** A card's Claude could reach another organization
  through desk: its card tools took whatever card they were told to act as (another
  organization's alerts, tickets, CI, drawings, workspace), `desk peer` could talk to any
  organization's infra Claude under any name and list them all, an infra Claude's
  `message_card` could write to another organization's card, the infra tabs' server tools
  answered any caller, and a drawing's name could lead out of its folder. desk now knows each
  call's Claude by its process (Linux, macOS, Windows) and holds it to its own card and
  organization; your own programs outside desk's Claudes keep full reach.
- **Each session walled into its organization (Linux with bubblewrap, and macOS).** A session's Claude,
  and an infra tab's local panes, now find every other organization's folder empty, as well as
  desk's board, chats and state and the other Claude accounts' profiles; its own folder, its added
  projects and pasted images stay. On Linux what it starts stays in its own process namespace, so
  a background process can't leave it; on macOS the system's sandbox (`sandbox-exec`) refuses
  those folders to it and to everything it starts.

### Fixed

- Hyprland (and other Wayland compositors) no longer reports desk as not responding at start, after
  the display wakes, or while its window sits on another workspace, with NVIDIA's driver: drawing a
  window the compositor isn't showing waited in the driver for a frame that never came, so desk
  missed the compositor's pings. A hidden window now draws when it is shown again. A window away
  from its events for more than 3 seconds also leaves a line in `crash.log` and its stacks in
  `stall.log`.

## [2026.11.16.1] - 2026-11-16

### Fixed

- A long command waiting for approval in the infra workspace no longer pushes Approve and Deny out
  of the window: the sheet stays inside the window and the command scrolls, the buttons always in
  view. The vault unlock and exit questions scroll the same way in a short window.

## [2026.11.16] - 2026-11-16

### Fixed

- A card's Claude replying to the infra Claude (`desk peer tell`: the answer to its question, the
  go-ahead it waited for) no longer sits in the infra chat until you type something: once that
  session has a conversation, the message starts its next turn by itself, right away or when its
  current turn ends.
- With two cards' sessions in their own windows (or one there and one in the main window), each
  with its servers beside it, the servers no longer stay stuck in the first window: they move to
  the window you work in, on that card's own infra tab, and opening a server from the main window
  shows it there instead of in the other card's window.

## [2026.11.15.2] - 2026-11-15

### Added

- **The AppImage updates itself** with AppImageUpdate (or AppImageLauncher, Gear Lever…): it
  carries where its updates are published, and each release has its `.zsync`, so an update
  downloads only what changed.
- The AppImage brings its own glibc and uses it on distributions older than Ubuntu 22.04 (Debian
  11, RHEL 8…), where it didn't start before.

### Fixed

- The AppImage opens its window on systems without the GLES library (`libgles2`), which it now
  brings along.

## [2026.11.15.1] - 2026-11-15

### Fixed

- The AppImage is in the release again: 2026.11.15 shipped without it. This is the one that opens
  under X11 and brings its libraries (see 2026.11.15).

## [2026.11.15] - 2026-11-15

### Added

- **Exit confirmation**: closing desk while cards have Claude at work (a turn, background
  subagents or shells, a `!` command) asks first and names those cards. Exit anyway with Enter, or
  stay with Esc.
- **The AppImage opens under X11** as well as Wayland, and brings the libraries it needs, so it
  runs on Ubuntu 22.04 and later and other distributions without installing anything. Under X11,
  Ctrl+V of an image pastes it, as under Wayland.

### Changed

- PipeWire is only needed for the infra workspace's virtual camera, loaded when the camera
  starts: desk starts without it, and the .deb and AUR package only recommend it.

### Fixed

- **Shift+Enter** makes a new line in a message box again, as Alt+Enter does (the last release left
  it doing nothing).
- After a monitor switched off and back on, the window desk reopened froze along with every
  detached window: stale, stretched and deaf to clicks and keys. It now draws and responds again.
- A window the graphics driver holds back (a detached session on a workspace that isn't on screen,
  on NVIDIA) no longer keeps every other desk window, the main one too, from drawing or opening.

## [2026.11.12.1] - 2026-11-12

### Added

- **Compact** in a session's message box summarizes Claude's conversation (`/compact`). The card
  says "Compacting the conversation…" while it runs, and the conversation then shows the context's
  size before and after, also when Claude compacts by itself.

## [2026.11.12] - 2026-11-12

### Added

- **Change any keyboard shortcut**: **Settings → Keyboard shortcuts** (or **Keyboard shortcuts**
  in the command palette) lists every shortcut of desk and its infra workspace by where it works.
  **Change** (or a click on a shortcut's keys) takes the next key you press, a key another shortcut there already uses is named
  before you save, **Reset** and **Reset all** put the defaults back. Saved in `settings.toml`
  under `[keys]`; buttons, tips and the workspace editor's open tabs take your keys at once.

### Changed

- **No shortcut is Shift alone any more**: every key with a modifier has Ctrl or Alt in it, since
  Shift alone types (Shift+2 is `@` on many layouts). What moved:
  - A new line in a message box (a session's, the workspace's, a drawing's chat, the permission
    and approval boxes' edit, the infra Claude's): **Alt+Enter**, was Shift+Enter, which now does
    nothing.
  - The palettes' previous scope: **Ctrl+Shift+Tab**, was Shift+Tab.
  - Drawings: show it all is **Ctrl+1**, was Shift+1; arrows move by 10 with **Ctrl**, was Shift.
  - The files split: **Ctrl**+arrows, PgUp/PgDn, Home/End mark what they pass, was Shift; rename
    is **F2** only (Shift+F6 is gone).

### Fixed

- Passbolt items are read in about a tenth of a second instead of several: desk no longer downloads
  every secret of the vault to find one, but only the item's own (a name is looked up once per
  session in the list of names; an item's id goes straight to it).

## [2026.11.11.1] - 2026-11-11

### Fixed

- Card sessions and the infra Claude start when Claude Code isn't on `PATH` but is where its
  installer puts it, `~/.local/bin` (on Windows `%USERPROFILE%\.local\bin\claude.exe`), instead of
  failing with `executable file not found in %PATH%`.

## [2026.11.11] - 2026-11-11

### Added

- **A card's session in its own window**: the session header's pop-out, the card menu's **Open in
  new window** (O) or Ctrl+Shift+O open just that session in a separate window, with its own
  message box and keyboard, while the board stays in the main one (which shows where the session
  went, with Show window, which brings it to the front on Hyprland and KDE, and Bring it back
  here). Its workspace, drawings, terminal, card editor and server split open in that window too.
  Closing the window puts the session back with what you'd written; a card still in its own window
  when desk closes gets it again at the next start.
- **Remote Control for a card's session**: **Remote** in its terminal's header, or **R** in the
  card menu, restarts the card's Claude Code terminal with Remote Control, to go on from
  claude.ai/code or the Claude app (its link and QR code show in the terminal). It stays on for the
  card until turned off.
- **Each step of a server connection, with its time**: a pane that opens a new SSH connection
  shows, live in its connection box, every step (the config, the name lookup, the TCP connect or
  jump host, the vault's password, key exchange, host key, each authentication method, the
  shell) and how long it took, a wait on you apart from network time. A failed step stays with
  its error; once connected, the pane's header says "connected in …" and lists the steps on hover.
  A pane that reuses an open connection shows none.
- **Find and replace in the workspace editor**: Ctrl+F finds (plain text, any case unless the
  query has capitals, every match marked and counted), Ctrl+H replaces one or all (one undo),
  Ctrl+G goes to a line.
- A message you write to a card's Claude and don't send stays with that card: opening another
  card's session no longer wipes it, and it comes back when you return, even after closing desk.
- In a card's session the keyboard stays in the message box: selecting or copying chat text, or
  clicking anywhere in the conversation, no longer takes it away, so you can keep typing. Any
  selected chat text is now copied as you let go of the mouse, as Claude's replies already were.
- Quick open: Ctrl+P in a card's workspace opens the palette on its files (a **Files** tab).
- Line commands in the workspace editor: Alt+↑/↓ move lines, Ctrl+Shift+D duplicates them,
  Ctrl+/ comments them out or back in.
- Word wrap in the workspace editor: Alt+Z or the foot's **Wrap**, for every tab, kept.
- A card's workspace keeps its open tabs and opens them again.
- The workspace's tree and chat are as wide as you drag the lines beside them, kept for every card;
  in a narrow window they give way to the editor.

### Changed

- **The Windows installer is a wizard**: the license, then Install for you alone (in
  `%LOCALAPPDATA%\Apps\desk`, no administrator rights) or Advanced: for everyone in Program Files,
  another folder, the desktop shortcut. desk goes on your `PATH` (the system's for everyone), in
  the Start Menu and on the desktop, and the last page can launch it. An install made for everyone
  by an earlier MSI is replaced in place.
- A card's drawing's Claude works in the card's folder and its workspace's projects, and reads
  nowhere else unless you ask it to.
- The workspace's tabs scroll sideways when they don't fit, instead of being squeezed out.
- The workspace's tree shows a file the card's Claude creates, and reads open folders again when
  you open the workspace; it leaves out `.worktrees`, `__pycache__` and `.venv` too.
- A server with a `#@ password` no longer has it read from the vault on every connection: desk
  looks it up only when the server asks for a password, so a server your key logs into connects
  without waiting on the vault (or on unlocking it).

### Fixed

- desk's window comes back when the compositor drops it (on Wayland, a monitor that powers off to
  save energy and back on can do that), with the board and running sessions as they were. Before,
  desk went on running without a window, one CPU core at full use. Each loss is noted in
  `crash.log`, and desk exits only after ten minutes without being able to open a window.
- desk no longer crashes when a server pane to the left of the focused one closes (its shell
  ended, or Ctrl+W), nor can the infra workspace's active tab go astray when another tab closes.
- Opening a card in its Claude Code terminal no longer leaves "signal: killed" as an error in its
  conversation, nor marks the card failed: that was the conversation's own process, which desk
  stops on purpose so the terminal can take the session over. Archiving a card with a session
  running did the same.
- Labels wrap inside their shape, which grows taller to hold them, instead of running over its
  edges.
- Arrows a Claude draws with bends have sharp corners, no longer curves that hook at each bend.
- A Claude's drawing tools no longer fail with "desk's board didn't answer" while desk's window
  is hidden; the edit used to land anyway after the Claude had given up on it.
- Saving a file opened through a symlink in the workspace replaced the link with a plain file.
- Quitting desk no longer loses the workspace editor's changes not saved: they come back, still
  unsaved, when you open that card's workspace again.
- Typing in the workspace editor no longer stalls on big files: the highlighting runs in the
  background (a 100 KB file stalled each key for about 0.2 s, a 4 MB one for seconds).
- A double or triple click in Claude's replies (a word, a block) counts by when the clicks
  happened, not by when desk got round to them: on a busy machine it no longer turns into two
  single clicks.
- The infra Claude's commands in a pane wait for the shell's next prompt before reporting, so the
  command it runs right after no longer finds the pane "busy".
- Home and End work in vim, less and other programs that switch the terminal to application
  cursor keys, in a card's terminal and in server panes.
- Dragging the edge of the infra workspace's Claude panel follows the pointer: the panel jumped
  back to its old width and forth again while it moved.
- A card's terminal and server panes no longer flicker while Claude Code (or any program using
  synchronized output) redraws: a screen half redrawn never shows.

## [2026.11.09.1] - 2026-11-09

### Changed

- **The Done archive, reworked**: cards in sections by date (Today, Yesterday, This week, This
  month, then by month) or by organization, compact rows (key, title, organization, labels, links,
  cost, when it finished), and filter chips with counts for Done, Archived, each organization and
  the top labels.
  - A click previews a card beside the list: its notes, labels, links, numbers and last five
    messages, with Open session, Restore or Archive, and Delete.
  - Checkboxes, on rows and whole sections, and a bar to archive, restore or delete many cards at
    once; one undo puts them all back.
  - Keys: ↑/↓ preview, Space checks, Ctrl+A checks all, Enter opens the session, Delete deletes,
    Esc unchecks.
- Cards remember when they went to Done, which the archive sorts by.

### Fixed

- Dead keys work in terminals on Linux: on a layout with them (US International, for one), a
  quote, tilde or accent typed in a card's terminal or a server pane came out only when the next
  key went down before it came up, and was lost otherwise.

## [2026.11.09] - 2026-11-09

### Added

- **Drawings**: Excalidraw diagrams for each organization (**Drawings** under it in the sidebar)
  and each card (the shapes icon in its panel), kept as `.excalidraw` files that excalidraw.com
  opens too. desk's own editor has Excalidraw's tools, keys and styles, hand-drawn or clean, light
  or dark: shapes, arrows that stay attached, lines, free hand, text, the eraser, frames, groups,
  images from a file or the clipboard, and the organization's library.
  - Each drawing has a Claude of its own in a chat beside the canvas; what you select goes with
    your message.
  - Card sessions, the infra Claude and the drawing's Claude can read drawings and draw in them;
    the workspace Claude reads them. An edit shows live, marked with the Claude's name, and
    <kbd>Ctrl</kbd>+<kbd>Z</kbd> takes it back.
  - A change nobody asked for comes as a suggestion over the drawing, to **Approve**, send back
    with a comment (**Rework**) or **Dismiss**.
  - Copy and paste go both ways with excalidraw.com. **Export** writes a PNG, an SVG or the
    `.excalidraw` file; **Import a file…** brings in a drawing or a library; **Share** has the
    drawing's Claude publish it as a claude.ai artifact and keeps the link.
- In the infra workspace, <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>Page Down</kbd> and
  <kbd>Page Up</kbd> go to the organization's next and previous tab (⌘ on macOS).
- **A Review column**, between Blocked and Done ("Ready for review", in cyan, with its own
  sidebar view and notification). Existing boards get it on start.

### Changed

- **Claude no longer moves a card to Done.** `DESK-STATUS: done` puts it in Review; only you move
  it to Done (drag, <kbd>Ctrl</kbd>+arrows, Move to, the card editor). In ticket sync Review is
  in progress: a GitHub issue still closes only in Done.

### Fixed

- A card no longer reports done while its subagents or background shells still run: it stays
  Working, and goes to Review once a turn ends with nothing left running.
- A card whose Claude is working is always in In progress: every turn, the ones Claude starts
  itself when a subagent finishes included, takes it out of any column, Review and Done too, even
  when it was dragged there by mistake.
- In the infra workspace the keyboard follows the console: picking a server in the sidebar, or
  closing a pane (<kbd>Ctrl</kbd>+<kbd>D</kbd>) while another one stays, leaves the server's
  console ready to type in, with no extra click. It doesn't take the keys while you are typing in
  the Claude panel.

## [2026.11.08] - 2026-11-08

### Added

- **Show the server's login message**, a switch in an organization's settings
  (`clear_login = false` in its `desk.toml`), keeps what a server prints at login (banner,
  message of the day) in its panes. By default the screen is still cleared once desk's
  shell integration is in.
- The server picker (double-click **Servers**) moves its selection with <kbd>↑</kbd>,
  <kbd>↓</kbd>, <kbd>Page Up</kbd> and <kbd>Page Down</kbd>, and <kbd>Enter</kbd> opens the
  selected server. A long list shows a scrollbar.
- The infra workspace's toolbar icons (new pane, broadcast, directory, group view, Claude panel)
  show a tip with their name and key on hover.

### Changed

- **Importing from Ásbrú refuses while Ásbrú is open**, in Settings and in
  `desk servers import-asbru`: Ásbrú writes its connections only when it closes, so its file could
  be days old. Close it from its menu or tray icon, then import. An export is read anyway.
- The workspace's tree and tabs show an icon for each file, colored by its kind (Go, Markdown,
  Dockerfile…), and folders a folder that opens.

### Fixed

- Importing from Ásbrú one group at a time no longer drops hosts whose name another group's host
  already took (each client's `tracker`, say): they come with their group in front
  (`Globex-tracker`). Hosts already there are recognized by address and port, not by name, and
  accents leave names as their plain letter instead of vanishing.
- A terminal pane whose shell prompt is exactly as wide as the pane (fish's default prompt in a
  git repository with a long branch name, in a narrow pane) now gets its shell integration, so a
  restored pane brings back its directory, environment and history instead of staying busy.

## [2026.11.07.1] - 2026-11-07

### Changed

- **The Team view is now a canvas.** A card's full window switches **Canvas | Conversation**, and
  the canvas draws the card's process as nodes and wires, as Blender draws nodes: the card, its
  tickets and the workspace Claude feed the session, the session hands work to its subagents and
  shells, its pull requests and commits go to their CI, and all of it to Done. Each Claude's node
  shows its avatar and what it's on. Drag or scroll to pan, Ctrl/⌘+scroll to zoom, Fit to see it
  all; a click on a node opens it (a conversation, a shell's output, the workspace, a link). Any
  card can show it; a card that runs as an agent opens on it. The handoffs list is behind
  **Handoffs**, and a question Claude asks now shows over the canvas too.

## [2026.11.07] - 2026-11-07

desk now runs on macOS and Windows as well as Linux. Both are new and not fully tested: Windows
was tested under Wine and Proton on Linux, and macOS in a QEMU VM without a GPU, where the window
can't open. If something breaks on either, please
[open an issue](https://github.com/lfdominguez/desk/issues).

### Added

- **macOS.** desk runs on macOS 12 and newer, as a universal `desk.app` (Apple Silicon and Intel)
  in each release's `desk-<version>-macos.zip`, and from the flake on Apple Silicon.
  - Image paste (<kbd>⌘</kbd>+<kbd>V</kbd>) reads the system pasteboard.
  - An organization's Claude profile runs with `CLAUDE_CONFIG_DIR` instead of bubblewrap.
  - Local shells use bash 4.4 or newer if it's on `PATH`, else zsh.
  - Opened from Finder or the Dock, desk takes `PATH` from your login shell, so `claude` is found.
  - Files live where they do on Linux (`~/.config/desk`, `~/.local/share/desk`).
  - The app is ad-hoc signed, not with an Apple Developer ID: Gatekeeper asks the first time.
  - The infra workspace's virtual camera stays Linux-only.
- **Windows.** desk runs on Windows 10 (1809 or newer) and 11, x64: each release has an
  installer, `desk-<version>-windows-amd64.msi` (Program Files, `PATH`, Start Menu; a newer one
  replaces the old install), and a portable `desk-<version>-windows-amd64.zip`.
  - Terminals run in a Windows pseudo console (ConPTY). Local panes and `!` commands use PowerShell
    7 (`pwsh`) when it's on `PATH`, else Windows PowerShell, with command blocks; a restored
    PowerShell pane gets its folder and environment variables back. `token_cmd` and a servers
    file's `#@ hosts-cmd` run with `cmd /C`.
  - The local file panel and Claude's `changes` tool work without `sh`; chmod takes octal and
    symbolic modes, though only the read-only flag means anything on Windows.
  - An organization's Claude profile runs with `CLAUDE_CONFIG_DIR` instead of bubblewrap.
  - Files live where they do on Linux, under your user folder (`.config\desk`, `.local\share\desk`).
  - Neither file is code-signed: SmartScreen asks the first time (More info → Run anyway).
  - The infra workspace's virtual camera stays Linux-only.
- **A card's workspace:** its projects in a tree, an editor, and a read-only Claude that answers
  about the code.
- **desk's own SSH client.** Server panes, file transfers and port forwards no longer run the `ssh`
  program. desk reads the servers file as OpenSSH 10.5 does and connects with its own client, one
  shared connection per server.
- **Text size** for the terminals and the session panel, with zoom keys in every view.

### Changed

- Relative paths in a servers file (`IdentityFile`, `Include`…) resolve from the folder of the file
  that holds them.
- The Ásbrú import drops algorithms desk's SSH client doesn't support.
- Shortcut hints in messages show the keys as symbols (<kbd>⌃⇧K</kbd>, or <kbd>⌘K</kbd> on
  macOS).
- Everything desk starts finds `desk` first on its `PATH` (desk's own folder), so card sessions
  can run `desk peer` from a portable or unpacked desk too.

### Fixed

- A card's session has the claude.ai Artifact tools (Claude Code turns them off for
  stream-json sessions unless asked).
- A card lists only the artifacts its session published with the Artifact tool, not every
  artifact link that shows up in a command's output or Claude's reply.
- Chat code blocks draw tabs, and code blocks inside list items stay in the item.
- Closing a server pane while another pane of the same server was still connecting broke the
  second pane.
- A broken settings file is kept as it is, instead of being overwritten when you zoom.
- Demo mode: the servers' Files tab and the `changes` tool work.
- Two cards made in the same instant could get the same id.
- Changing permissions with no file selected in the Files panel failed with "missing operand"; it
  now does nothing.

## [2026.11.05.1] - 2026-11-05

### Added

- The documentation at [desk.domivega.com](https://desk.domivega.com).

### Changed

- **Improve** runs in the folder you picked, and the folder field filters as you type.

## [2026.11.05] - 2026-11-05

### Added

- A documentation site on GitHub Pages, with screenshots made from desk itself.

### Changed

- An organization's files move to `<Org>/.desk/`: `desk.toml`, `ssh_config`, and the infra folder
  (`.desk/infra`).
- Servers come only from the organization's `ssh_config`.

## [2026.11.04] - 2026-11-04

The first release: `.deb`, AppImage, and the AUR package `desk-kanban`.

[Unreleased]: https://github.com/lfdominguez/desk/compare/2026.12.28...HEAD
[2026.12.28]: https://github.com/lfdominguez/desk/compare/2026.12.27...2026.12.28
[2026.12.27]: https://github.com/lfdominguez/desk/compare/2026.12.08...2026.12.27
[2026.12.08]: https://github.com/lfdominguez/desk/compare/2026.12.07...2026.12.08
[2026.12.07]: https://github.com/lfdominguez/desk/compare/2026.12.06.1...2026.12.07
[2026.12.06.1]: https://github.com/lfdominguez/desk/compare/2026.12.06...2026.12.06.1
[2026.12.06]: https://github.com/lfdominguez/desk/compare/2026.12.05.2...2026.12.06
[2026.12.05.2]: https://github.com/lfdominguez/desk/compare/2026.12.05.1...2026.12.05.2
[2026.12.05.1]: https://github.com/lfdominguez/desk/compare/2026.12.05...2026.12.05.1
[2026.12.05]: https://github.com/lfdominguez/desk/compare/2026.12.04.1...2026.12.05
[2026.12.04.1]: https://github.com/lfdominguez/desk/compare/2026.12.04...2026.12.04.1
[2026.12.04]: https://github.com/lfdominguez/desk/compare/2026.12.02...2026.12.04
[2026.12.02]: https://github.com/lfdominguez/desk/compare/2026.12.01.2...2026.12.02
[2026.12.01.2]: https://github.com/lfdominguez/desk/compare/2026.12.01.1...2026.12.01.2
[2026.12.01.1]: https://github.com/lfdominguez/desk/compare/2026.12.01...2026.12.01.1
[2026.12.01]: https://github.com/lfdominguez/desk/compare/2026.11.29...2026.12.01
[2026.11.29]: https://github.com/lfdominguez/desk/compare/2026.11.26.1...2026.11.29
[2026.11.26.1]: https://github.com/lfdominguez/desk/compare/2026.11.26...2026.11.26.1
[2026.11.26]: https://github.com/lfdominguez/desk/compare/2026.11.25...2026.11.26
[2026.11.25]: https://github.com/lfdominguez/desk/compare/2026.11.24...2026.11.25
[2026.11.24]: https://github.com/lfdominguez/desk/compare/2026.11.23...2026.11.24
[2026.11.23]: https://github.com/lfdominguez/desk/compare/2026.11.20.1...2026.11.23
[2026.11.20.1]: https://github.com/lfdominguez/desk/compare/2026.11.20...2026.11.20.1
[2026.11.20]: https://github.com/lfdominguez/desk/compare/2026.11.19.4...2026.11.20
[2026.11.19.4]: https://github.com/lfdominguez/desk/compare/2026.11.19.3...2026.11.19.4
[2026.11.19.3]: https://github.com/lfdominguez/desk/compare/2026.11.19.2...2026.11.19.3
[2026.11.19.2]: https://github.com/lfdominguez/desk/compare/2026.11.19.1...2026.11.19.2
[2026.11.19.1]: https://github.com/lfdominguez/desk/compare/2026.11.19...2026.11.19.1
[2026.11.19]: https://github.com/lfdominguez/desk/compare/2026.11.17...2026.11.19
[2026.11.17]: https://github.com/lfdominguez/desk/compare/2026.11.16.5...2026.11.17
[2026.11.16.5]: https://github.com/lfdominguez/desk/compare/2026.11.16.4...2026.11.16.5
[2026.11.16.4]: https://github.com/lfdominguez/desk/compare/2026.11.16.3...2026.11.16.4
[2026.11.16.3]: https://github.com/lfdominguez/desk/compare/2026.11.16.2...2026.11.16.3
[2026.11.16.2]: https://github.com/lfdominguez/desk/compare/2026.11.16.1...2026.11.16.2
[2026.11.16.1]: https://github.com/lfdominguez/desk/compare/2026.11.16...2026.11.16.1
[2026.11.16]: https://github.com/lfdominguez/desk/compare/2026.11.15.2...2026.11.16
[2026.11.15.2]: https://github.com/lfdominguez/desk/compare/2026.11.15.1...2026.11.15.2
[2026.11.15.1]: https://github.com/lfdominguez/desk/compare/2026.11.15...2026.11.15.1
[2026.11.15]: https://github.com/lfdominguez/desk/compare/2026.11.12.1...2026.11.15
[2026.11.12.1]: https://github.com/lfdominguez/desk/compare/2026.11.12...2026.11.12.1
[2026.11.12]: https://github.com/lfdominguez/desk/compare/2026.11.11.1...2026.11.12
[2026.11.11.1]: https://github.com/lfdominguez/desk/compare/2026.11.11...2026.11.11.1
[2026.11.11]: https://github.com/lfdominguez/desk/compare/2026.11.09.1...2026.11.11
[2026.11.09.1]: https://github.com/lfdominguez/desk/compare/2026.11.09...2026.11.09.1
[2026.11.09]: https://github.com/lfdominguez/desk/compare/2026.11.08...2026.11.09
[2026.11.08]: https://github.com/lfdominguez/desk/compare/2026.11.07.1...2026.11.08
[2026.11.07.1]: https://github.com/lfdominguez/desk/compare/2026.11.07...2026.11.07.1
[2026.11.07]: https://github.com/lfdominguez/desk/compare/2026.11.05.1...2026.11.07
[2026.11.05.1]: https://github.com/lfdominguez/desk/compare/2026.11.05...2026.11.05.1
[2026.11.05]: https://github.com/lfdominguez/desk/compare/2026.11.04...2026.11.05
[2026.11.04]: https://github.com/lfdominguez/desk/releases/tag/2026.11.04
