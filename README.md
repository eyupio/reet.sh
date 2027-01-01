[![CI has the Zoomies](https://zoomies.sh/badge.svg)](https://zoomies.sh)

<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="brand/logo/horizontal-color-dark.svg">
  <img src="brand/logo/horizontal-color-light.svg" alt="reet.sh" width="340">
</picture>

### Give your coding agents work on your machines. See what needs you. Review what they deliver.

“Fix the failing retry test, run the suite and show me the changes.” Work directly with an agent you already use, or ask Factory to plan the steps for your approval. Return to **Waiting for you** on Home when an agent needs a decision.<br>
One Go binary. One SQLite file. No telemetry.

[![CI](https://github.com/eyupio/reet.sh/actions/workflows/image.yml/badge.svg)](https://github.com/eyupio/reet.sh/actions/workflows/image.yml)
[![License: AGPL v3](https://img.shields.io/badge/license-AGPL--3.0-c2410c.svg)](LICENSE)
[![Go](https://img.shields.io/badge/go-1.27.1-1d1c1a.svg)](go.mod)
[![Container](https://img.shields.io/badge/ghcr.io-eyupio%2Freet.sh-1d1c1a.svg)](https://github.com/eyupio/reet.sh/pkgs/container/reet.sh)
[![PRs welcome](https://img.shields.io/badge/PRs-welcome-c2410c.svg)](CONTRIBUTING.md)

Session controls put Chat / Terminal, optional Details and Session actions beside the task. Shared native views preserve the running agent where supported; the current implementation targets OpenCode 1.19.5. See [the implementation handoff](docs/handoffs/calm-workspace-redesign.md) for availability and remaining acceptance checks.

[Quick start](#quick-start) · [Features](#features) · [Adding skills](#adding-skills) · [Configuration](#settings-env) · [Contributing](CONTRIBUTING.md)

<br>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/workspace/home-desktop-dark-0e43f467f52c.png">
  <img src="docs/images/workspace/home-desktop-light-303d0831900f.png" alt="The Reet workspace: what is waiting for you, then ideas and Backlog, Active and Finished work" width="860">
</picture>
<p><em>Example workspace with ideas and sessions.</em></p>

</div>

## Why

Your AI workspace spans machines, agents, skills, configuration and ongoing work. Keep the whole lot in good order in a control room you host yourself. Browser terminals put the agents already installed on each machine within reach; reusable setups and a shared skill library help bring the fleet together.

reet.sh is a self-hosted workspace for the machines where you use AI agents. Open a browser terminal, continue ongoing shells, and work with agents already installed on each connected machine. Its skill library keeps Active skills on the machines that follow it and Archived skills in reet only. Skills newly found on one of those machines wait for your decision.

The signed-out landing page says what the control room is for (command agents on any machine, sync skills and setups, back them up, bring an empty machine up to speed with one command). It shows a controller with four machines and an empty one enrolling and filling up, four short tiles, and a before and after slider for a new machine, with routes to sign in, request an invite, create an account when enabled, or set up a new instance, and the colour choice (match this device, light or dark) in its header. Account signup, owner setup and token sign-in share the same workspace language. Public pages do not load private inventories.

Each installation opens its own workspace: sign in at that installation's address, or create its owner account on first run. The entry screen identifies the current host. The public showcase and documentation live at [reet.sh](https://reet.sh/); private entry and workspace pages are excluded from search indexing. Explicitly published lists, community content and hosted skills keep their public sharing pages.

The signed-in **Home** opens on **Waiting for you**, with expiring approvals and questions first. Choose **View all** to see the whole queue or use the open session count to jump to **Your work** in **List** or **Board** view. Side panels keep your machines, the Factory, plans and Desks in view. **Customise** chooses which panels show, their order and how close the rows sit. The board organises sessions into **Backlog → Active → Finished**, with a three-column board or focused stage views, combined machine/project/agent/model filters, saved prompts and reference images. When nothing is in flight, **Start work** offers **Work with an agent**, **Deliver a change** and **Open terminal**. Each opens a full page. For an agent session, choose a project and machine alongside the opening prompt. For a terminal, check the machine and folder, then choose **New terminal**. **Save for later** opens the board. Capture an idea with a title or note, or save a full prompt for a project or a machine and folder. Start an idea by refining its brief first, then launch it when ready. Your machines, folder projects and Quick launch remain close at hand. See [the session board](docs/session-board.md). **Sessions** lists every session across machines (except one on a desk, which the desk holds unless it needs you) and opens each on its own screen beside its terminal, with what it is working on; **Machines** handles connections and inventory. **Skills** maintains the central library. **More** opens beside its button and groups secondary pages under **Skills & tools**, **Workspace**, and **Help & community**. The avatar menu opens **Personal settings** for your own preferences and **Instance administration** for administrators, alongside appearance, notifications and sign out. Archiving or deleting a skill also removes its copies from machines that follow your library, with backups for recovery.

**Sync** shows one status sentence, each machine and recent activity. Machines set to **Follow library** keep up with your library by themselves; a failed machine offers **Retry**, and an offline machine catches up when it reconnects. **Pause sync** leaves a machine alone. A machine's Settings → **Software** can install, update, roll back or remove reet's own OpenCode copy from one verified artifact.

Nothing is sent to skills.sh except read-only page fetches for names and descriptions. To keep its own copy of a skill added by link, the controller downloads it: a GitHub repository's archive from codeload.github.com (up to 128 MiB), or a site's `https://<host>/.well-known/agent-skills/` index. Addresses on the controller's machine or private networks are refused.

## Features

- **Terminal-first control.** Home shows your machines and the sessions in flight, and starts an agent in a folder project from one sentence. A session started without a title is named from what its prompt asks for (no greeting, no pasted wall of text), or from its agent and folder; a title you type is kept. Continue exact sessions from Sessions, or connect and open a machine's terminals. When a session has exited, **Manage → Continue session…** starts a new terminal in the same folder and asks the agent to resume its last conversation there (Claude Code, Codex and OpenCode today).
- **An organised session workspace.** Filter across machines, sort and group, colour-code sessions, drag to reorder, resize or collapse the sidebar. Right-click or use keyboard-accessible row actions to rename, disconnect, stop and remove closed or still-ending sessions from history. Layout stays in this browser, separately per account.
- **Desks.** A desk is a saved set of terminals for one piece of work: tabs, each split into up to nine panes, each pane a shell or an agent's terminal on any of your machines. Split, resize, zoom, swap and lay panes out, name and colour them, combine tabs, and type in every pane at once. A desk saves itself to your account and opens the same in any browser; a shell lost to a restart reopens in its last folder with its own command history. A pane can log its output to a file on its own machine, off until you switch it on. [How desks work](docs/desks.md).
- **The Factory.** Choose **New Factory outcome** to describe a goal, bring a work order or let an authorised agent run it through MCP. Home and Factory open the same workspace. Gaffer can draft the pipelines for your approval, and each stage (plan, design, code, review, test, pull request, merge) runs in an agent session of its own, with the agent, model and effort your crew sets for it. Decisions and merges wait for you, or set an outcome to **Gaffer decides**. A pipeline's detail shows its pull request, CI checks and run time where its machine can read GitHub, and how often Gaffer had to put a stage right; a finished outcome's bar offers **Archive outcome** and **Delete outcome…**. [How the Factory works](docs/factory.md).
- **Session progress and workspace.** The right panel (under **Details** on smaller screens) has Overview, Changes, Files and GitHub views. Catch up on recent agent activity and requests waiting for you, inspect checkout or worktree changes with line bars and diffs, browse files without editing, and see PR reviews, conflicts and CI checks. Last-check labels distinguish current and last-known data. GitHub status uses the GitHub CLI signed in on the session's machine. See [session workspace details](docs/terminal-workspace.md#session-workspace-details).
- **Skills in a session.** **Skills** in Gaffer composer and in an agent terminal's session actions lists skills on the session's machine for its agent, those for other agents (dimmed) and reet-hosted skills. Picking one puts `Use the {name} skill.` in the message box, or types it into the terminal without Enter; nothing is sent for you. Typing `/` first in Gaffer composer opens the same list. A published skill can be added to your skills as Active; it then reaches every machine that follows your library. See [the terminal workspace](docs/terminal-workspace.md#skills-in-a-session).
- **Agents in Gaffer.** Start OpenCode (1.19.5 or newer, accepting ACP), Cline (3.0.74 or newer, `--acp`) or Google Antigravity (AGY 1.5.0 or newer, `agy acp`) in reet's own native view instead of its terminal UI; streamed messages, tool calls, a model choice, Allow once / Deny cards with an optional allow-for-this-session command or file, a live Ask me ↔ YOLO switch, attachments as machine paths, and reopen a closed reet session with its stored history. A monochrome Gaffer with a tiled flat cap, grid-filled face and dashed phosphor outline supervises the agent with unhurried cap-tips, job-sheet reading, tea sips, biscuit inspection, shrugs and deadpan double takes. His transparent ink follows the light or dark theme, and state changes blend smoothly without changing his size. Deliberate nudges earn varied Yorkshire quips and reactions, with a short memory for repeated pokes and one pending gesture at most. He keeps a compact work update showing the current tool, recent activity and time observed in the view. A collapsible executive summary follows a finished or stopped turn and covers retained activity across the session when it ends, with the agent’s handover, file operations, command results and any snags. Returning to an active session catches him with a brew; returning to a finished session wakes him from a doze. Errors and requests for input take priority. Stop during prompt preparation prevents the turn from reaching the agent. **Account → Profile → Gaffer animation** turns motion off while Gaffer, quotes, updates and summaries stay visible. Trusted folders only. Chat availability is reported per agent on current connectors; OpenCode, Cline and AGY are enabled, while Claude Code and Codex stay dark behind a machine switch. See [structured sessions](docs/structured-sessions.md).
- **Which agents are signed in, and how much plan is left.** A machine's Settings → **Agents** says whether Claude Code, Codex, OpenCode, Cline, Google Antigravity and GitHub Copilot are signed in there, as whom and on which plan, read from the agents' own files, and the Start dialog says when no sign-in was found before you start. Each machine also reads the allowance left on those plans (an OpenCode Go plan, an Antigravity plan and a Copilot plan's premium requests, chats and completions among them), asking the agent's provider from the machine with the agent's own sign-in. The sign-in never leaves the machine (reet renews one that has run out there, for Claude Code and Codex, as the agent itself would); the controller keeps a name, a plan and percentages. Read for every account, with no switch, on machines with terminal access on. See [agent sign-ins and plan limits](docs/agent-accounts.md).
- **Usage.** More → **Usage** is one page: what is running low, the tokens your sessions reported for a period and where they went, what Factory finished and what it took, what each provider plan has left (OpenCode Go, ClinePass and Ollama Cloud credits among them), the sessions behind the figures, and what the controller reads for itself (its OpenCode and Cline history and Ollama Cloud activity). See [usage](docs/usage.md).
- **Agent software, installed from one verified artifact.** On a Linux machine, Settings → **Software** shows OpenCode's exact installed version, package evidence, executable path and platform, or says it is not installed. reet can review and apply an install, update, rollback or remove of its own copy at the pinned 1.19.5: it downloads the recorded tarball, verifies its sha512 and binary sha256, keeps its own copy beside any system installation, refuses while OpenCode sessions run, restores the previous managed copy if verification fails, and can roll back to a kept version. Only reet's own copy is updated or removed. Machines → **Software** reviews each machine's plan side by side. Choose machines into an ordered batch and reet applies them one at a time, stopping at the first failure with retry, skip and continue, or abandon. A controller-side artifact mirror, off unless an owner or admin turns it on, lets machines that cannot reach npm download the same verified artifact from reet; an owner or admin can also have machines try it before npm. See [agent software](docs/agent-software.md).
- **An interactive CLI home.** Run `reet` in a terminal for a grouped, searchable list of existing tasks. Use arrows or `j`/`k`, Enter, `/` to search, `e` to edit arguments, Escape to return and `q` to quit. Commands keep their own flags, authentication and confirmations, and their output stays visible until you return home or exit. Doctor, healthcheck and upgrade show compact progress during real work. [CLI home](docs/cli-home.md).

- **Comfortable remote terminals.** Eight themes, one for each machine if you like, with text size, spacing and cursor controls, search by text or pattern, links that ask before they open, clipboard and guarded paste. A command palette (Alt+Shift+P) and shortcuts you can change. Scroll agent output with a mouse or trackpad, or swipe vertically on a phone or tablet, including after returning to a session. **Earlier output** opens a searchable, read-only snapshot of retained terminal history. Search a machine’s saved Bash/Zsh history to paste/edit or explicitly review and rerun a command. Keep a separate account command library for reusable snippets, inserted without an extra Enter. Stopping can remove history after the machine confirms closure; set its default in Account → Profile.
- **One library, the machines you choose.** Active skills go to every machine set to **Follow library**; Archived skills stay in reet and are removed from those machines. Delete removes the library entry and its copies there. New machines start in **Scan only**. [How sync works](docs/sync-skills-between-machines.md).

- **Active and Archived.** Archive, Restore and Delete keep your place, filters and tab. Undo reverses a mistaken action; machines that follow your library keep up by themselves.
- **Opened skills.** See each machine, tags, lists, notes and the original source. Edit reet's copy, review **Update from original**, adopt a machine edit with **Use this version**, or open **History** and **Put back** an earlier saved version.
- **Focused navigation.** Account and Admin dropdowns lead to individual pages with a section menu. Mobile/tablet navigation folds into Menu; team usage becomes compact cards with expandable report details. Server-only heartbeats stay in diagnostics, outside shelf filters and status badges. Jump finds sessions, folder projects, skills and machines; the Machines page filters the fleet by host, alias or a skill any scope reported.
- **Your defaults.** Personal settings keep your preferences across browsers, including how much of Gaffer's progress card opens at first.
- **Machine progress.** Skills show installation, removal, failures and offline work. Accepted changes remain pending until the machine reports the result.
- **Add skills.** Search **Skills → Active** for a built-in such as `reet-web-ui-audit` and choose **Add to library** to make it Active. You can also paste an install command, skills.sh URL or `owner/repo/skill`. Community Save and a list's Add all let you choose Active or Archived.
- **Review discoveries.** Skills found in the managed home folders of machines that follow your library appear under **New on a machine**. **Keep** captures the files into reet and makes the skill Active; **Archive** keeps it off those machines. An inventory scan does not add it to your library.
- **Copy feedback.** Copy buttons confirm success with a brief checkmark reveal; reduced-motion preferences use a gentle fade.
- **Disk pressure.** Machines shows free space and inodes for reported filesystems and warns when pressure starts, worsens or clears. No files are deleted.
  On supported machines, Review disk space previews expired Reet downloads and asks before removing them.
  Optional scheduled cleanup starts in report-only mode and is enabled locally with `reet agent disk-housekeeping`. Go caches stay read-only.
- **Machine maintenance.** Merge hostname/`--env` duplicates, rename or forget machines in Account → Machines. Old names remain aliases, preventing duplicate reports on later scans. `reet scan --prune --reconcile --env NAME` repairs the local hostname and refreshes inventories; fleet commands never install/remove skills.
- **Connected machines.** Enroll once with a short-lived enrolment code and allow local writes. A machine keeps only its own id and secret, never your personal token. Once the machine is set to follow your library, the connector installs reet's saved content directly, checks its digest, and backs up removals and replaced edits. [Setup and recovery](docs/controller-sync.md).
- **Local recovery.** `reet agent restore --list` lists machine backups. `reet sync` and `reet agent library-import` print their replacements and exit without changing files.
- **Metadata that stays fresh.** Description, install count and a weekly sparkline, refreshed every six hours, politely.
- **Tags and notes.** Skills.sh topics are seeded as tags; add your own and filter by several at once.
- **Accounts and profiles.** Owner setup, argon2id passwords, HttpOnly SameSite sessions, rate-limited sign-in. Each person's Account has their profile, password, sessions, personal API tokens, activity and backups. Or token mode, or no auth on a trusted LAN.
- **Yours to take away.** Export JSON (the list of your skills, their status, likes, tags and notes, without the skills' files), Markdown or CSV, and restore from JSON. The database is one file.
- **Notifications that reach the right person.** A notification centre, with an unread count on your account menu, for ticket replies, new support tickets, new accounts and security notices. Each person chooses email or centre-only; the owner sets the defaults and which staff roles hear about operations. [Notifications](docs/notifications.md).
- **Support that stays with the team.** With `REET_SUPPORT_DESK=on`, open a personal or team ticket from **Support**; a team's owner and managers can answer its tickets, and instance admins get one queue with replies, internal notes, assignment and statuses. [Support tickets](docs/support.md).
- **Email that waits.** The owner sets one SMTP server under **Admin → Email**; invitations, password resets, password-change notices and welcomes go through an outbox with retries, a test send and DNS checks. Each team's owner or managers choose what that team is emailed about under **Teams & organisations**. With no server, resets hand over a temporary password, invitations show a link to copy, and the admin page says so. [Email setup](docs/email.md).
- **Sealed backups, here and off-site.** The owner backs up the whole instance; every person can back up their own shelf. Copies are encrypted before they are written or shipped, verified after every take, pruned by a count you choose, and sent to any S3-compatible destination.
- **Yorkshire at heart.** A reet good toolkit, with a white-rose bookmark and a practical, quietly quirky voice. See [voice and copy](docs/voice-and-copy.md) when changing user-facing text.
- **Pleasant to use.** Light and dark themes, works on a phone, keyboard friendly, respects reduced motion.
- **A bit of Gaffer.** His status follows the real session, with a varied repertoire of quiet gestures, a proper cuppa and a resting head after a finished turn. Animation can be paused, follows reduced motion, and stops while the tab is hidden. Quiet commands keep running while you are away; the ten-minute silence deadline applies when no tool or approval is outstanding, with a two-hour hard cap on each turn.

<details>
<summary>Dark mode and phone</summary>

<p align="center">
  <img src="docs/images/workspace/skills-desktop-dark-0f289a8cc13e.png" alt="reet.sh in dark mode" width="560">
  <img src="docs/images/workspace/skills-phone-light-1b8111dd9878.png" alt="reet.sh on a phone" width="190">
</p>

</details>

## Quick start

```sh
git clone https://github.com/eyupio/reet.sh && cd reet.sh   # or just download docker-compose.yml, .env.example and scripts/init-env.sh
sh scripts/init-env.sh          # creates .env, generates REET_TOKEN, sets your UID/GID, creates ./data
docker compose up -d
```

Open http://localhost:8080. On a new instance, create the owner account; if `REET_TOKEN` is set, the setup page asks for it as the bootstrap token (`grep REET_TOKEN .env`). Later visits sign in with email and password.

The compose file uses the prebuilt image `ghcr.io/eyupio/reet.sh` (no local build). The database lives in a host folder, `./data` by default, bind-mounted at `/data`, so you can back it up or move it like any other folder. The container runs as `REET_UID:REET_GID` (your user, set by the script), so that folder stays owned by you.

### Settings (`.env`) <a id="settings-env"></a>

`docker compose` reads `.env` automatically. `.env.example` lists every setting with comments.

### Shared lists

A **list** keeps a set of skills and shared list notes together. New lists default to **Personal**. Choose **Selected people**, a **Team or organisation** (with extra named people and individual exclusions), **Public community**, or an enabled **Unlisted link**. Each choice previews its audience before saving. Editors change skills and list notes; list owners manage audiences. Instance administrators retain administrative access, and read-only accounts stay read-only.

Use **Lists** to browse All, Mine, Shared with me and Teams, and open one to search it, put its skills in order and add the ones you want to your library. **Community** is a public directory of built-in skills, deliberately published lists and the skills those lists share. Personal shelf notes, people, memberships, exclusions and machine reports are never published with a list. Existing signed-in-only lists keep their previous access under **Legacy instance audience**; they do not become public.

**Teams** manages organisations, teams and their members. Sharing with a group follows its membership automatically; exclusions override group and individual access for ordinary accounts. Existing unlisted links remain controlled by the owner's link-sharing switch. See [sharing and audience rules](docs/sharing.md) for permissions, publication, migration and limitations.

### Accounts

The circular **Ask Gaffer** mascot opens a private floating chat for signed-in
accounts with write access. Its saved bottom corner leaves primary actions clear.
Choose Compact, Default, Expanded or Full screen, save left/right placement, or
temporarily drag/resize the desktop panel. Phone layouts follow the viewport and
step aside for the worker's keyboard. History lives in the header; the compact
model control sits below the message box, leaving the main area for chat.

Outside a session Gaffer is general chat; each supported structured session has a
separate companion conversation. Its provider/model is independent of the working
agent. Replies stream and stay saved on the controller; closing keeps the answer
running, while **Cancel answer** stops it. Chat starts with typed messages only;
**Context** can preview and explicitly share retained reet information.

**Look after this session** reviews its provider/model, recent conversation access,
worker messaging and agreed goal in one place, then saves them together. Defaults
are **12 Gaffer reviews over 24 hours**, editable under Change limits. **Use a prompt**
offers a few reet-written goals, and **Save as prompt** keeps your own in this browser
for reuse. Selected
goals continue on the controller while you are away, follow new worker progress
and pause for decisions, uncertain delivery or limits. Advanced session controls
keep detailed sharing and a separate one-request worker relay optional. Gaffer
communicates; the existing session model performs the implementation and PR work
under its own approvals. See [Gaffer AI](docs/gaffer-ai.md#let-gaffer-look-after-a-session).

The default `REET_AUTH=accounts` creates one owner through the setup page on first visit, then signs people in with email and password. Each account has its own shelf. Roles are owner, admin, member and viewer; viewers are read-only. Shared lists are where people work together without sharing a shelf. Sessions are HttpOnly, SameSite=Lax cookies; passwords are stored with argon2id; sign-in is rate-limited.

**Setups** lists and explains server-synced AI setup profiles. Run `reet setup profile` for the interactive create/push wizard; creation, push and pull remain CLI commands. Use the **Account** menu (inside **Menu** on smaller screens); it also switches the theme between light, dark and your device's setting. Its sections are **Profile** (name, theme, time zone and date order), **Password** (which ends every other session), **Agents** (the default agent, model and thinking for sessions outside a project, and favourite models), **Gaffer AI** ([independent provider/model settings](docs/gaffer-ai.md), automatic model discovery and connection tests; independent companion chat with reviewed session access and bounded offline goals, with optional advanced sharing and worker controls, with a followed-session overview), **Sessions**, **Machines** (connect and inspect agent inventories), **Compare & sync** (comparison and reference snapshots), **API tokens** (shown once), **Backups** for your own shelf, and **Activity**. Admins get **Admin → Users** to invite people by link, reset passwords, disable accounts, change roles, revoke tokens and transfer ownership, and **Admin → Backups** for the instance; the owner also gets **Admin → Operator tokens**. If `REET_TOKEN` is set it is required once on the setup page and works for `reet scan` only until a personal API token exists.

- **Single sign-on:** set `REET_OIDC_ISSUER` and a client to let people sign in through the identity provider they already use, with roles from its groups and sign-out from it ending their sessions. Passwords, the owner and personal tokens keep working. The owner changes how people are matched, which role they get and whether passwords still work on the admin page, with no restart. [Setup and rules](docs/single-sign-on.md).
- **Solo or trusted LAN:** `REET_AUTH=none` removes sign-in and maps everything to an implicit owner. Use it only on a network you trust. With no sign-in, reet answers only at an IP address, a local name (one word such as `homeserver`, or one ending `.local`, `.lan`, `.internal` or `.home.arpa`) or the `REET_PUBLIC_URL` host, so a website cannot reach it under its own domain.
- **Legacy single token:** `REET_AUTH=token` keeps the single `REET_TOKEN` login card and requires it for the UI, API and bookmarklets.
- **Upgrading:** an existing shelf is kept and becomes the owner's shelf on first setup; flags, notes, tags and environments are carried over. Nothing is deleted.

| Variable | Default | Purpose |
| --- | --- | --- |
| `REET_DATA_PATH` | `./data` | Host folder for the database. Must exist and be writable by `REET_UID:REET_GID`. |
| `REET_UID`, `REET_GID` | `1000` | User the container runs as. `init-env.sh` sets these to `id -u` / `id -g`. |
| `REET_PORT` | `8080` | Host port for the UI. |
| `REET_VERSION` | `latest` | Compose image tag; when exported, also selects CLI installs/upgrades (`latest`, `dev`, or a release tag). `latest` is the newest stable release; `dev` follows main and is unreleased. Compose additionally accepts `sha-<short>`. |
| `REET_AUTH` | `accounts` | `accounts` (owner setup and sessions), `token` (the single `REET_TOKEN`) or `none` (trusted LAN, no sign-in). |
| `REET_TOKEN` | empty | Accounts mode: setup bootstrap and fallback scan token until a personal token exists. Token mode: the only credential. Empty means no token. |
| `REET_SIGNUP` | empty | Set to `open` to allow self-serve member accounts. Empty keeps accounts invite-only. |
| `REET_SUPPORT_DESK` | empty | Set to `on` to offer **Support** tickets, answered by this instance's administrators, with an **Admin → Support** queue. Off by default: a ticket needs someone other than the requester to answer it, so turn it on when your team runs this controller for other teams. See [Support tickets](docs/support.md). |
| `REET_CONTACT_EMAIL` | empty | Optional admin address shown on the sign-in screen for account and password-reset requests. |
| `REET_TRUSTED_PROXIES` | empty | Reverse proxies in front of reet.sh, as IP addresses and CIDR ranges separated by commas (`127.0.0.1, 10.0.0.0/8`). From a listed proxy, `X-Forwarded-For` names the visitor, so sign-in, reset and single sign-on limits count each visitor rather than the proxy. Empty ignores the header. A bad entry stops the server at start-up. Set the header in the proxy, for example Caddy `header_up X-Forwarded-For {remote_host}` inside the `reverse_proxy` block or nginx `proxy_set_header X-Forwarded-For $remote_addr;`. **List only a proxy that overwrites or appends the header: otherwise visitors choose their own address.** List only the proxy's own address, not a whole private range. With Docker's default port publishing, direct connections arrive from the bridge gateway (for example `172.17.0.1`), so listing `172.16.0.0/12` while the controller's port is published lets anyone who connects directly choose their own address: bind the controller to loopback or do not publish its port. A visitor whose own address is inside a listed range can also choose their address. A range of every address (`0.0.0.0/0`, `::/0`) is refused. |
| `REET_OIDC_ISSUER`, `REET_OIDC_CLIENT_ID`, `REET_OIDC_CLIENT_SECRET` (or `_FILE`) | empty | Sign in through an OpenID Connect identity provider as well as by password. Setting the issuer turns it on; a half-set configuration stops the server with what to fix. Accounts mode only. The five variables here stay in the environment. See [single sign-on](docs/single-sign-on.md). |
| `REET_OIDC_REDIRECT_URL` | `REET_PUBLIC_URL` + `/api/v2/auth/oidc/callback` | The address the provider sends people back to. |
| `REET_OIDC_SCOPES`, `REET_OIDC_NAME_CLAIM`, `REET_OIDC_EMAIL_CLAIM`, `REET_OIDC_GROUPS_CLAIM` | `openid profile email`, `name`, `email`, `groups` | What to ask the provider for, and which claims carry the name, email address and groups. Seeds the setting once; afterwards the owner changes it on the admin page. |
| `REET_OIDC_ADMIN_GROUPS`, `REET_OIDC_MEMBER_GROUPS`, `REET_OIDC_VIEWER_GROUPS` | empty | Provider groups that give each role. The highest match wins; the owner is never given by a group. Seeded once; then changed on the admin page. |
| `REET_OIDC_DEFAULT_ROLE` | `viewer` | `member` or `viewer`, for a new person who matches no group. Seeded once; then changed on the admin page. |
| `REET_OIDC_AUTO_CREATE`, `REET_OIDC_LINK_BY_EMAIL` | `off` | Create accounts for people not met before; link a first sign-in to the account with the same verified email (never an owner or admin). Seeded once; then changed on the admin page. |
| `REET_OIDC_PASSWORD_LOGIN` | `on` | `off` refuses password sign-in for everyone except the owner. Seeded once; then changed on the admin page. |
| `REET_OIDC_BUTTON_LABEL`, `REET_OIDC` | empty | Text on the sign-in button (seeded once; then changed on the admin page); `REET_OIDC=off` switches single sign-on off without removing its settings. |
| `REET_PUBLIC_URL` | empty | Canonical public origin, also the default for links in email. |
| `REET_MAIL_OUTBOX_DIR` | empty | Local development only: write each email here as `.eml`/`.html` instead of sending it. Never set this on a public instance. |
| `SKILLS_SH_TOKEN` | empty | Optional skills.sh API token (needs a Vercel OIDC token, so it can't be generated). Without it, reet reads the public skills.sh pages. |
| `OLLAMA_API_KEY` | empty | Optional Ollama Cloud account key. When set, the Usage page shows, under **Read from the controller**, that account's request, spend and token totals. The key stays on the server and is never sent to a browser. It is not needed for the Ollama Cloud allowance under Plan limits, which each machine reads from its own Ollama sign-in. |
| `REET_LOG` | empty | Set to `debug` for one line per metadata fetch; writes are always logged without tokens. |
| `REET_TOPICS` | empty | Set to `off` to stop the daily skills.sh topic seed (nine read-only page fetches a day). |
| `REET_ENV` | hostname | Stable name for this machine in scan/sync/server reports. |
| `REET_CONTROLLER_URL` | empty | Optional remote controller to receive a server process's scans every minute. |
| `REET_CONTROLLER_TOKEN` | empty | Personal token from the remote controller account; separate from this instance's bootstrap token. |
| `REET_REFRESH` | empty | Set to `off` to stop the six-hourly metadata refresh (the 50 oldest skills, two seconds apart). |
| `REET_EVENTS_KEEP_DAYS` | `365` | Days of activity (the audit trail) to keep; older rows are deleted hourly. `0` keeps it for ever. Anything but a whole number of days stops the start. |
| `REET_RELAY_MAP_URL` | empty | Optional HTTPS Tailcat relay map for private agent connections. Empty uses the Tailcat default. It must be reachable by the controller; it is never returned to a browser. |
| `REET_BACKUP_KEY` | generated | Passphrase that seals every backup and every stored destination secret. Use `reet backup keygen`, and keep a copy away from this machine. Empty generates `data/backup.key` on first start. |
| `REET_BACKUP_DIR` | `<data>/backups` | Where this machine keeps copies. |
| `REET_BACKUP_EVERY`, `REET_BACKUP_KEEP` | `24h`, `48` | Instance backup schedule and the count kept here. `0` turns the schedule off; `0` kept means every copy. |
| `REET_BACKUP_USER_EVERY`, `REET_BACKUP_USER_KEEP` | `0`, `14` | Defaults for a person's own backups; they can change them under Account → Backups. |
| `REET_BACKUP_DESTINATION` | `both` | Where copies go by default: `local` (this machine only), `remote` (an enabled destination only, kept here when none took it) or `both`. Each owner can change it on the Backups page. |
| `REET_BACKUP_COMPRESSION` | `gzip` | Compress copies before sealing by default: `gzip` or `none`. Each owner can change it, and give copies a password, on the Backups page. |
| `REET_BACKUP_S3_*` | empty | One destination from the environment (`ENDPOINT`, `REGION`, `BUCKET`, `PREFIX`, `ACCESS_KEY_ID`, `SECRET_ACCESS_KEY`, `PATH_STYLE`, `NAME`), readable by a machine rebuilt from nothing. More destinations are added in the UI. |
| `REET_BACKUP_ALLOW_LOCAL` | empty | Set `1` to allow an `http://` destination on another machine. Backups are sealed, but the access key id would travel in the clear. It also lets members point their own destinations at private and local addresses, which are otherwise refused. |

### Commands for keys and settings

All of these edit the same `.env`, then `docker compose up -d` applies them:

```sh
sh scripts/init-env.sh                                  # first-time setup; keeps values already set
sh scripts/init-env.sh --rotate                         # new REET_TOKEN (old bookmarklets stop working)
sh scripts/init-env.sh --set SKILLS_SH_TOKEN=your-token # set or change any KEY=value
sh scripts/init-env.sh --set REET_PORT=9090
docker compose up -d                                    # apply changes
```

Without the script, the equivalent manual steps are:

```sh
cp .env.example .env
openssl rand -hex 32            # paste the output after REET_TOKEN= in .env
id -u; id -g                    # paste after REET_UID= and REET_GID=
mkdir -p data
```

If the container exits with "unable to open database file", the data folder isn't writable by `REET_UID:REET_GID`; fix it with `chown -R "$(id -u):$(id -g)" data` and restart.

(The `reet` server itself reads `REET_ADDR` (default `:8080`), `REET_DATA_DIR`, `REET_TOKEN`, `SKILLS_SH_TOKEN` and `OLLAMA_API_KEY`; compose maps the settings above onto them.)

## Install the binary

Install `reet` on a Linux or macOS machine (amd64 or arm64) without Go or Node:

```sh
curl -fsSL https://raw.githubusercontent.com/eyupio/reet.sh/main/scripts/install.sh | sh
export PATH="$HOME/.local/bin:$PATH"
reet --version
```

The installer downloads a GitHub release, verifies its SHA-256 checksum, and installs to `~/.local/bin`. The binary includes the Library web UI (`reet serve`) and the scanner (`reet scan`). See [binary installation](docs/binary-installation.md) for pinned versions, custom destinations, manual installation, and publishing releases. Binaries become available after the first version tag runs the release workflow.

## Hosting your own skills

Open **More → Write a skill** and press **New skill**: start blank, from a template, or from an existing `SKILL.md`. Give it a name, say when an agent should use it (up to 1024 bytes) and write the instructions. reet keeps the YAML frontmatter for you; **Edit as plain SKILL.md** in the ⋯ menu shows the whole file, just as it is. Supporting files are optional and go in the **Files** tab; paths can be edited to preserve folders such as `scripts/` and `references/`. Each bundle can contain up to 100 supporting files and 2 MiB total. A file name that some machine cannot hold, such as one with `:` in it, is refused with the reason.

New hosted skills take the name prefix from **Account → Profile** (`reet-` by default, changeable or disablable). Imported folders use the same prefix. Skill names can be renamed later; the public URL and install command move with the name, and shelf, list and tag references follow the new identity.

A new skill is a private draft that needs no username, and it stays off your machines until you switch on **On my machines**. Machines that follow your library then install it by themselves; one you add now starts in **Scan only**, so choose **Follow library** on its **Skills** tab in **Machines**. That switch is the skill's Active/Archived status in your library, and publishing is a separate choice: **Publish…** shows the skill's public address and what others will be able to read, asks for a permanent publishing username if you have none, and puts the skill in the shared catalogue. Its own **On my machines** switch is on for a first publish; turn it off to publish a skill without installing it. A published skill has a public page at `https://reet.sh/username/skill-name`, with this install command:

```sh
npx skills@1.7.4 add https://reet.sh/username/skill-name
```

The commands reet copies out name the `skills` CLI version reet itself runs and tests with. Use `npx skills add` before the URL; `npx https://…` alone is not a skills CLI command. Self-hosted instances use their own hostname. Scoped Agent Skills discovery endpoints below the public URL let the CLI download `SKILL.md` and all supporting files. You can also paste the URL or its install command into the shelf.

**View public page** is in the skill's ⋯ menu while it is published. Choose **Unpublish** there, or delete the skill to remove its files. Both stop future downloads immediately; existing installations remain on users' machines. Disabled author accounts stop serving public skills. Publishing usernames cannot change or be reused after account deletion, so old links cannot be claimed by another account. Skill hosting follows the instance's normal write permissions; viewers cannot publish. Bundles live in `reet.db` and are covered by whole-instance database backups. Shelf JSON exports and personal shelf backups contain skill references, not authored bundles.

## Skills that fit the work

Gaffer suggests relevant skills in agent sessions and for each Factory stage. Review guidance before adding it to a message, or pin up to two small skills to a future stage. Built-ins work without installing a plugin; personal Active skills and public community sources join the same lookup. **More → Skill insights** shows choices and prepared stage prompts without inventing savings. Administrators maintain the built-in catalogue under **Instance administration → System skills**, with versioned defaults in the repository. Connected agents can progressively discover and load guidance with `reet_recommend_skills` and `reet_load_skill` over the hosted MCP server. See [skill suggestions and insights](docs/skill-buddy.md).

For a web UI review, use [reet-web-ui-audit](internal/api/builtin_skills/reet-web-ui-audit/SKILL.md) at
`/eyupio/reet-web-ui-audit` on your controller. Try “Audit the journey from Home to a waiting session on phone,
tablet and desktop. Check whether the warning clears everywhere after I resolve it.”

For slow GitHub Actions checks, use [reet-faster-ci](internal/api/builtin_skills/reet-faster-ci/SKILL.md) at
`/eyupio/reet-faster-ci`. It works for any language, on GitHub-hosted and self-hosted runners. Try “Make our pull request
checks much faster, and tell me what we give up”, or ask it to audit CI and change nothing.

The `reet-*` skills can send back what they got wrong. When a run shows that a rule was wrong, missing or out of date, the
agent shows you the text and asks once whether it may send it as a public issue on this repository. Your answer covers
later findings from every reet skill and is kept in `~/.config/reet/skill-feedback` on that machine: write `no` there to
stop, or delete the file to be asked again. A skill sends general lessons only, never your code, names, paths or logs.

## Adding skills

Your library holds the copy your machines install. Add a link or write a skill to make it Active, or use Community Save to choose Active or Archived. Open a skill to edit, publish, review changes from its original, or recover a saved version. See [one source for each skill](docs/skills-single-source.md).

### MCP integration

Open **Account → MCP access** and copy the hosted MCP URL into a compatible client. OAuth sign-in and consent are the default; manual bearer tokens and opt-in browser WebMCP are also available. The built-in Go server hosts `/mcp`. Tools list and update Active/Archived skills, restore archived items, delete with the required confirmation, and manage lists and tags. See [MCP setup and access](docs/mcp.md) and the [tool list](mcp/README.md#tools).

### Add a link or keep a machine's skill

- Paste a skills.sh URL, `owner/repo/skill`, or a skills CLI install command. Reet fetches the skill's files into its own library; machines install that saved bundle.
- On **Skills → New on a machine**, choose **Keep** to capture that machine's files and make the skill Active on every machine that follows your library, or **Archive** to keep it in reet and take it off those machines. Unknown skills are left alone until you decide.
- Inventory scans still report installed skills for machine views and session pickers. Scanning alone does not create library items. Project skills remain local to their repositories.
- Search, tags, likes, lists and notes organise the library. A list is not a separate machine sync plan.

Private content uses [immutable revisions](docs/private-skill-revisions.md). Whole-instance database backups include the bundles; shelf exports contain references rather than a complete content backup. The former per-machine pins, content previews and ownership-adoption controls have been superseded by the shared library.

Start a new shell by pressing a machine in the side panel of Sessions or a desk, or with the + beside a machine in Control. Right-click cards or terminal output for actions; the panel button reopens a hidden side panel.

To start an AI agent instead of a shell, use **New agent session** in Terminals or **Start an agent** on a machine's card (disabled, with the reason, while the machine isn't ready): choose the agent, an optional model, a folder inside the machine's home (picked with the machine's folder browser, or typed) and an optional opening prompt. The session's page opens and shows the steps until the agent is there; the machine decides how the agent is started. [What it does and what it does not establish](docs/start-agent-session.md). On a machine that can run them, an agent starts in a reet microVM first, with the project's code from GitHub or copied from its folder, and `reet agent session start --project NAME --agent A` starts one from the command line. [Sessions in reet microVMs](docs/reet-microvms.md). A project can also hold secret variables, kept on its machine, for the agents and terminals reet opens for it: [A project's variables](docs/projects.md#a-projects-variables).

**Google Antigravity (AGY)** is supported. Install the official `agy` command on the machine and update its reet connector; the picker offers AGY when the machine reports it installed. Model selection, an opening prompt and low/medium/high thinking are supported. Approvals stay on by default; YOLO uses the existing account, machine and confirmation controls. Updated machines also offer Gaffer through AGY’s native ACP server, with its configured permission rules, approval cards and history; see [AGY in Gaffer](docs/structured-sessions.md#google-antigravity-agy-in-gaffer).

**GitHub Copilot** is supported in a terminal session. Install the Copilot CLI's `copilot` command on the machine (the npm package `@github/copilot`), sign in there with `copilot login` and update the machine's reet connector; the picker offers GitHub Copilot when the machine reports it installed. Model selection, an opening prompt and low/medium/high thinking are supported. Approvals stay on by default; YOLO uses the existing account, machine and confirmation controls. It has no Gaffer chat and no **Continue session…** yet, and reet does not install the CLI or sign in for you.

A closed agent session offers **Continue session…** under its actions: reet starts a new terminal in the same folder and asks the agent to resume its last conversation there. Claude Code, Codex and OpenCode are supported today; Cline, Google Antigravity and GitHub Copilot have no resume command, and the machine must run a reet that negotiated `resume-v1`.

A lost or crashed OpenCode chat reconnects in place, in the same session, when the machine supports it: the pane shows **Reconnecting to your conversation…** and, if that fails, **Try again** and **Start a new chat**. For a chat a person ended, or on an older connector, **Continue with history** appears beside the reason it ended when the conversation id is saved and the machine supports history. This loads that exact conversation into a new session. The old transcript stays in history. An interrupted reply needs a new prompt; recovery still depends on OpenCode's saved history being available on the machine.

Keep the folders you work in as **projects** in the rail on Home: one folder on one machine each, picked by browsing the machine's folders live, or added **From GitHub** by naming a repository that the machine clones with its own GitHub CLI sign-in. Choosing one opens Start an agent with that folder filled in; saved multi-repository Projects were moved into the rail, and their old runs stay readable in Activity, where their worktrees can still be checked and removed; the scheduled clean-up removes only finished sessions' worktrees with nothing unsaved. [How projects work and their limits](docs/projects.md).

Machine terminals retain the OS account’s usual sudo permissions and authentication. See [sudo setup and migration](docs/terminal-controller-commands.md#sudo-in-a-machine-terminal) for older restricted Linux service units.

When a controller moves, machines follow it on their own: the fenced old controller tells each one the new address (which can be given after the fence goes up), the machine keeps it through restarts and after the old controller is switched off, and the old controller's Move page shows each machine as it arrives. The machine first has the new controller prove it holds the machine's record, and sends no credential until it has. `reet agent follow-moves off` stops a machine following; `reet agent set-server URL` moves one by hand ([following a moved controller](docs/controller-sync.md#follow-a-controller-that-has-moved)).

Connect a machine’s terminal with `reet agent terminal setup`. Interactive install, enrollment and upgrades offer this resumable wizard; it checks tmux, asks for local shell consent and repairs native services while preserving running sessions. See [terminal connection setup](docs/terminal-controller-commands.md#first-class-machine-connection-setup).

Manage the binary or a server with `reet install --mode binary|native|compose`, inspect updates with `reet upgrade --check` (or choose Upgrade from `reet` home), apply a verified update with `reet upgrade` (`--version` overrides `REET_VERSION`/saved defaults; otherwise dev stays dev; replacing the running dev CLI with stable requires an explicit `--version`), and diagnose problems with `reet doctor [--json]`. Managed server upgrades preserve configuration, back up SQLite and restore the previous deployment on a failed restart. Use `reet healthcheck --url https://your-site.example` for a remote health check; without `--url` it uses `REET_URL`/saved defaults. Use `--local` for the local server. Commands preview their intent and require confirmation before applying; see [managed installation and upgrades](docs/binary-installation.md#managed-install-upgrade-and-doctor).

**Account → Machines** groups agents under machines; an enrolled agent shows its build and update state, a waiting update is reviewed before it moves, and each machine's **Settings** hold its policies: automatic updates, which verify the new build and restore the previous binary if it cannot report back, its release channel, whether sync jobs are paused, and an **Agents** section with each installed agent's model-list state and a guarded Refresh. **Account → Compare & sync** offers a two-machine comparison with shared/missing skills and explicit stale/incomplete scan warnings. Library filters follow the same machine → agent hierarchy.

To bring another machine in without leaving the Machines page, choose **Add a machine**: it gives one block of commands to paste on that machine, then watches for it to report in and marks its card when you use it. See [add a machine](docs/add-machine-in-context.md).

See [environment sync](docs/environment-sync.md) for account setup, confirmed installs/removals, server reporting and freshness advice. The rolling `dev` binary release and Docker `:dev` tag update from main after every merge; stable binary releases remain immutable.

## Backup

### CLI defaults and terminal presentation

Set your release channel and target server once:

```sh
reet configure --version dev --url https://reet.sh
# Or run reet configure interactively for prompts.
reet upgrade --check
reet healthcheck
```

Defaults are saved privately in the platform user configuration directory's
`reet/client.env` (`~/.config/reet/client.env` on Linux). Relevant CLI commands load
it automatically. Explicit flags override exported environment variables, which
override saved defaults. `REET_VERSION` selects the release and `REET_URL` selects
the server. Commands prompt for missing required values in a terminal and save the
answers. Scripts receive an actionable error; container checks use `--local`.
The CLI does not modify your parent shell or automatically source a project's
`.env`. A personal API token entered at a hidden prompt (for example by `reet scan`)
is saved as plain text in `reet/token` with owner-only permissions
(`~/.config/reet/token` on Linux), then reused by later commands. `REET_TOKEN`, an
explicit `--token` or `--env-file` selection overrides it. Forget it with
`reet configure --forget-token`.

If the server rejects the token a command used (HTTP 401), the command says where
that token came from, tries a different saved token, and in a terminal asks for a
new personal token and retries. The new token is saved only when it would be used
next time; a token from `REET_TOKEN`, `--token` or an env file takes precedence, so
the command says which one to change. With accounts enabled, the `REET_TOKEN` in the
server's own `.env` is the setup bootstrap token and is refused once personal tokens
exist. Use a personal token from the Account page for CLI commands. This covers
`doctor`, `scan`, `sync` and `setup profile push`/`pull`. Personal API tokens are
listed, made and revoked only from a signed-in browser (**Account → API tokens**);
a request carrying a token cannot manage tokens or the account's sessions and
password, nor do the owner's and admins' changes (backups and their destinations, users, invites, instance settings, the
fence, importing a copy); those are done from a signed-in browser, except the few an
[operator token](docs/operator-tokens.md) can do: the owner makes one under **Admin → Operator
tokens** for whoever looks after the controller, and it reaches taking and downloading an instance
copy, how copies are kept, single sign-on's button and password setting (not who it makes an admin), and
changing or cutting off a person's access, and nothing else. See [SECURITY.md](SECURITY.md) for the full list.

`reet agent enroll` takes an enrolment code instead: make one under **Machines →
Add a machine** (it works once and lasts 15 minutes), then type it at the hidden
prompt or set `REET_ENROL_CODE` (`--code` also works, but other users of the
machine can see a command line). The machine saves only its
own id and secret, sends only those afterwards, and enrolment writes no saved
token. A personal token from `--token`, `REET_TOKEN`, an env file or the saved
token still enrols, with a warning. A machine enrolled with a personal token,
including every machine enrolled before codes, keeps sending that token, stops
when it is revoked, and is marked on the Machines page. To move it to its own
credential, make a code and on the machine run `reet agent enroll --again`. It
asks for the code and replaces only the machine's id and secret, dropping the
token; every local setting (remote apply, terminal access, projects, following
moves) is kept as it was, the agent restarts, and the mark goes. Then revoke the
token under Account.

Run `reet` with no command in a terminal for its grouped home: Check & maintain,
Skills & setups, Machines & access and More commands. Use arrows or `j`/`k`,
Enter, `/` to search, `e` (Tab while searching) to edit the selected command's
arguments and `?` for help. A line at the bottom says how this machine stands and
what to do next. Escape returns and `q` quits. Commands that only report keep their output
in the terminal interface, where you can scroll it; commands that must prompt or
own the terminal hand it back so passwords and confirmations still work.
`REET_NO_TUI=1` keeps the no-command `serve` behaviour. Redirected output,
containers, CI and services keep their existing entry points. The old dashboard
is removed; legacy `--tui` runs the command and offers a return home.

Interactive maintenance commands show Reet's static wordmark and a small
burnt-orange working indicator, elapsed time, observations and explicit outcomes.
`REET_NO_ANIMATION=1`, leading `--no-animation`, or reduced-motion preferences
use static feedback. `NO_COLOR` removes colours, including when set to an empty
value. `REET_TUI_BACKGROUND=light|dark`, then `COLORFGBG`, selects the palette
without a terminal background query. JSON, pipes and `TERM=dumb` stay plain.
See [CLI home and terminal handling](docs/cli-home.md), the generated
[command reference](docs/cli-reference.md) and [CLI defaults](docs/binary-installation.md#saved-cli-defaults).

### Local AI agent setup discovery

`reet setup scan` provides a standalone, read-only inventory of known configuration
locations and executables for Claude Code, Codex, OpenCode, Pi and Cursor. It does
not require a reet account or server:

```sh
reet setup scan
reet setup scan --json
reet setup scan --project /path/to/project
reet setup scan --components --json
reet setup scan --export-policy --json
reet setup scan --probe-versions --json
reet setup scan --inspect-installation --json
reet setup backup --preview --json
reet setup backup
reet setup backup --password-file ~/.config/reet/setup.pass
reet setup backup --probe-versions --inspect-installation --password-file ~/.config/reet/setup.pass
reet setup backup --include-credentials --password-file ~/.config/reet/setup.pass
reet setup backup --s3 --password-file ~/.config/reet/setup.pass
reet setup fetch --s3 SNAPSHOT
reet setup fetch --s3 --profile work
reet setup remote list
reet setup remote test
reet setup remote prune --keep 10 --apply
reet setup remote delete --yes SNAPSHOT
reet setup profile
reet setup profile save work
reet setup profile save --exclude-kind instructions --machine laptop work2
reet setup profile save --exclude-kind skills work3
reet setup profile rename work2 personal
reet setup profile remove --yes personal
reet setup profile push --server https://reet.example work
reet setup profile pull --server https://reet.example work
reet setup prune --keep 10 --apply
reet setup restore --profile work --password-file ~/.config/reet/setup.pass
reet setup list
reet setup inspect --password-file ~/.config/reet/setup.pass SNAPSHOT
reet setup restore --password-file ~/.config/reet/setup.pass SNAPSHOT
reet setup restore --apply --password-file ~/.config/reet/setup.pass SNAPSHOT
reet setup restore --apply --on-conflict replace --password-file ~/.config/reet/setup.pass SNAPSHOT
reet setup restore --resume JOURNAL --password-file ~/.config/reet/setup.pass SNAPSHOT
reet setup restore
reet setup restore --probe-versions --inspect-installation --password-file ~/.config/reet/setup.pass SNAPSHOT
reet setup restore --apply --on-conflict skip --conflict ~/.claude.json=replace --password-file ~/.config/reet/setup.pass SNAPSHOT
reet setup verify --probe-versions --inspect-installation --password-file ~/.config/reet/setup.pass SNAPSHOT
reet setup rollback --journal FILE --password-file ~/.config/reet/setup.pass SNAPSHOT
reet setup rollback --last --password-file ~/.config/reet/setup.pass SNAPSHOT
reet setup journals
reet setup health --probe-versions --inspect-installation
reet setup support
reet setup support --json
```

The default checks path metadata and executable availability only. Opt into
`--components` to read bounded, known configuration files (JSON, Codex TOML and
OpenCode JSONC) and summarise settings, MCP declarations and credential requirements
without returning values. Unsupported formats and incomplete reads are explicit.
Neither of these modes runs agents. Separately opt into `--probe-versions` to invoke
discovered executables with `--version`, with a three-second timeout each. Reported
application versions are separate from reet's scanner/server version and do not
verify installation provenance. `--inspect-installation` independently reads bounded
local Node package metadata and checks its declared executable against the discovered
file. It runs no commands; a match is local evidence, not authenticated provenance
or proof of which package manager was used. `--export-policy` declares the
selection rules for configuration sources, settings fields, MCP declarations,
credential references and excluded classes in a future encrypted snapshot. It reads
no configuration contents and is a policy declaration, not an export.
`reet setup backup --preview` applies those policies in memory and reports included,
encrypted-only, reference and excluded fields, MCP declaration counts, installed skill
folders with file counts, unknown fields and omissions without printing values or
writing an archive. Without `--preview`,
`reet setup backup` prompts for a passphrase in a terminal (or takes
`--password-file FILE`/`-`) and writes one encrypted local snapshot under
`REET_SETUP_DIR` or the user config `reet/setup` directory; source paths, selected
values, discovered instruction text and whole skill folders stay inside the encrypted
payload. Skill folders are limited to 256 files and 8 MiB each, with a 64 MiB snapshot
budget; a symlinked or special file makes that skill an explicit omission rather than
a partial copy. Source provenance is read from the skills CLI lock files when present,
sanitised and recorded. Restore creates a missing global or project lock file from those
entries and merges missing entries into an existing one; an existing source conflict is
left unchanged and reported.
`--include-credentials` explicitly includes literal credential values from URLs,
environment and header fields; it is rejected with `--preview`. Optional
`--probe-versions` and `--inspect-installation` record application/package evidence.
`--s3` uploads the sealed snapshot to the configured `REET_SETUP_S3_*` destination and
verifies the read-back; `reet setup fetch --s3` downloads it, optionally by profile;
`reet setup remote list` reads remote object metadata.

`reet setup list` reads clear headers without a passphrase; `reet setup inspect` opens
the encrypted preview and source summaries only with a passphrase and never prints
values. `reet setup restore` with no arguments runs a local wizard (profile, optional S3 fetch,
passphrase, plan, confirmation, conflict choice, verification); the flag form previews a
destination plan and can add software and cross-OS compatibility warnings. `--apply` creates new files or handles conflicts with
`--on-conflict skip|replace` and repeatable `--conflict PATH=skip|replace` overrides,
keeping mode-0600 rollback copies. A running apply journal can be continued with
`restore --resume JOURNAL`; already-applied files are checked against the snapshot and
only pending actions are written. `reet setup verify` compares selected fields without
repairing or running agents. `reet setup rollback` reverses a completed apply journal
after snapshot, digest and current-file checks; `reet setup journals` lists records and
`--last` picks the newest completed one. `reet setup health` gives conservative local
evidence and reauthentication guidance without repairing anything. `reet setup support`
prints the per-agent component and restore support matrix; it is a limitation statement,
not runtime verification.

`reet setup profile` runs an interactive wizard (create/choose snapshot, optional
preview, profile name, optional push using `REET_URL`/`REET_TOKEN`, saved defaults or
`.env`; a saved token is retried before prompting). `reet setup profile save NAME` uses the newest local snapshot
without a passphrase, or
add `--password-file` to record preview/software evidence; it keeps a named local revision
pointing at an immutable snapshot. `reet setup profile save` continues to accept an
explicit snapshot ID.
`restore`, `verify`, `inspect` and `rollback` accept `--profile NAME` and optional
`--revision N`; profiles can exclude component kinds or exact source paths globally or
for named machines/projects, selected with `--machine NAME`/`--project PATH`. `profile rename` keeps history and `profile remove --yes` keeps snapshots;
`profile push`/`pull` sync the profile (not the snapshot) with a reet server. The
**Profiles** page lists synced profiles, their latest revision, overrides and revision
history, and can rename or delete the server copy, or add a server revision with changed
global exclusions. These edits affect the server copy only; local profiles change after a
pull, and renaming does not rename the local profile. For revisions with a recorded preview it also
shows each agent's stored components: settings field names, MCP server names, instruction
sources, installed skill folders with file counts and recorded source, encrypted-field
names, omissions and software evidence. Credential values and skill file contents are never shown. Profiles are
not synced to an account or another machine. `reet setup prune --keep N` previews local
snapshot deletion and `--apply` removes old unprotected snapshots; profile and journal
references are protected.

This is still not complete setup backup/restore: memory databases, conversation/session
history and skill dependency resolution are not implemented; runtime health
verification and verified cross-OS restore remain unproven. Discovered global and
project instruction files (`CLAUDE.md`, `AGENTS.md`, `.cursorrules`) are
included as encrypted text; other instruction locations are not inventoried. Existing
instance and shelf backups below remain separate.
See [setup discovery and limits](docs/setup-discovery.md) and the
[handoff log](docs/handoffs/log/).

### Instance and personal shelf backups

There are two kinds: a one-off export, and sealed copies taken on a schedule.

**Library export and restore.** Under **Library tools** on the Skills page, **JSON (list of skills, no files) → Download** and **Restore from JSON** (or `GET /api/export` and `POST /api/restore`) carry which skills you have, whether each is Active or Archived, likes, notes, tags and attached environment reports; tick **Include local history** to add the event log. JSON holds no files: after a restore reet fetches each skill again from its link, and skills you wrote or kept from a machine are not in it. **Archive with files (.tar.gz) → Download** and **Restore from an archive** (or `GET /api/v2/skills/export` and `POST /api/v2/skills/import`, the body the archive itself as `application/gzip` with an `X-Reet-Import` header) also carry each skill's current files, with their executable bits, so every skill reet holds a copy of comes back, on this reet or another, without fetching. An import takes archives up to 256 MiB, checks every file as any save does, and leaves out a skill whose name your library already has or whose files reet will not hold, saying which and why. A skill already in your library keeps its own files, status and page; only one still waiting for its files takes them from the archive. Neither includes accounts, shared lists, teams, sync references, earlier versions of a skill or public pages; use an instance backup for those. **Markdown** and **CSV** downloads follow the current search, stage, tag and environment filters.

**Moving a controller.** To take a controller to a new machine or hand it to a new operator without a terminal on it, the owner uses **Admin → Move**: **Move this controller away** fences the old controller, takes a final copy sealed with a password typed for that copy, and gives the command each machine runs afterwards; **Move a controller in** on the new one imports that copy with the address it now answers at. [docs/backups.md](docs/backups.md#moving-a-controller-from-the-web-page) has the steps.

**Sealed, scheduled backups.** The instance owner configures the schedule, retention and off-site destinations under **Admin → Backups**; each person can back up their own shelf under **Account → Backups**, to their own destination. Every copy is verified after it is taken, then kept on this machine, copied to each enabled S3-compatible destination, or both, as the owner chooses. The overview shows separate counts for copies on this machine and off-site, using the current saved destinations and schedule. With **Off-site only**, a successful upload removes the local copy; if every upload fails, a recovery copy stays here. Changing the policy does not delete older local copies. Copies are gzip-compressed by default; an owner can protect them with a password instead of the instance key and open a downloaded copy with `reet backup open`. **Download** hands over the sealed `.reetbackup` file; **Export JSON** is the unsealed snapshot. The key is separate from the database: keep a copy of `data/backup.key` (or `REET_BACKUP_KEY`) somewhere else, or an off-site copy cannot be opened after the machine is lost.

```sh
reet backup keygen                     # print a key for REET_BACKUP_KEY
reet backup list                      # instance copies on this machine
reet backup run                       # take one now, and ship it; --password-file F seals that copy alone with the password in F
reet backup open --password-file p f  # open a downloaded copy to stdout
reet backup escrow --out f --passphrase-file p   # key and destinations, sealed
reet backup fence --moved-to URL     # stop this controller acting before the final copy; --lift undoes it
reet backup restore --yes <id>        # with the server stopped; without --yes it only checks and reports. --drop-sessions, --drop-tokens, --owner-email ADDR, --allow-live-source, --public-url URL
reet backup import --server URL --token-file F COPY   # REET_AUTH=token only: into a running controller; applied at its next start
```

An instance restore replaces the live database, so the admin page tells you the command rather than doing it behind a running server; the database in place is moved aside, not deleted. A restore keeps browser sign-ins and personal tokens working unless you ask for `--drop-sessions` or `--drop-tokens`, always drops the private-connection identity, refuses a copy from a newer reet and a copy of a controller that was not stopped (unless `--allow-live-source`), and reports what came across and which stored secrets the new backup key cannot open. To move a controller without shell access to its machine, the owner uploads a copy from a signed-in browser under **Admin → Move → Move a controller in** (`POST /api/v2/admin/backups/import`), which stages it and applies it at the next start. With accounts, a personal API token cannot import; `reet backup import` works only against a controller in token mode. A person's restore runs from their own page and only ever touches their own shelf. See [backups](docs/backups.md) for the full runbook, including a machine rebuilt from nothing.

## Shelf tools and admin

- **Select** in the toolbar turns cards into checkboxes. Shift-click selects a range; the floating bar can tag, move, like or remove the selection, and a bulk remove gets the same Undo toast as a single remove.
- Metadata for the 50 oldest skills is refreshed every six hours (two seconds apart) and the card shows the weekly install sparkline and change. **Refresh** on a card checks immediately and says when nothing changed.
- **Admin** in the header opens `/admin` for the owner and admins: version, database size, skills.sh reachability, topic seed status, counts, environments, users and invites, the team rollup, the refresh/topic/link-sharing switches, instance name and recent activity. Only the owner can change instance settings or transfer ownership.
- **Team rollup** on `/admin` shows adoption by skill across active accounts, the people behind each count, environment chips, and drift: skills in use outside any list and list skills nobody uses. Filter by list or tag, sort by adoption, and download exactly the visible rows as CSV. The owner can turn off per-person usage and leave counts only.

## Development

```sh
cd web && npm ci && npm run build   # builds the UI into web/dist, which the Go binary embeds
cd .. && go test ./... && go run ./cmd/reet serve
```

For UI work, run `npm run dev` in `web/` (it proxies the API to `localhost:8080`).

The whole UI design studies compare Library, Workbench and Focus across the signed-out pages, shelf, lists, account and admin. Open `web/concepts/controller.html` directly, or visit `/concepts/controller.html` on the Vite dev server. The app implements Library throughout: shared account forms, page headings, bordered shelf cards, list and account panels, grouped tools, and spacious admin tables. The other two directions remain concepts for reference.

Version tags also publish checksummed Linux and macOS binaries through the [binary release workflow](.github/workflows/release.yml).

The `Dockerfile` builds the UI and the binary and cross-compiles for `linux/amd64` and `linux/arm64`. The GitHub Actions workflow tests every push and publishes `ghcr.io/eyupio/reet.sh`: `dev` and `sha-<short>` from `main`, and `vX.Y.Z` and `latest` from a version tag. `latest` moves only on a stable release, so a routine `docker compose pull` never runs unreleased code.


## Project layout

| Path | What is there |
| --- | --- |
| `cmd/reet` | The one binary: `serve` runs the server, `scan` imports installed skills, `backup` takes and restores copies. |
| `internal/api` | HTTP API and the embedded UI handler. |
| `internal/auth` | Accounts, sessions, passwords and tokens. |
| `internal/backup` | Sealed copies, S3 destinations, schedules, retention and restores. |
| `internal/store` | SQLite storage and migrations. |
| `internal/meta` | Fetches skills.sh metadata. |
| `internal/ref` | Parses skill install commands, skills.sh URLs and slugs. |
| `internal/scan` | Finds skills installed on a machine. |
| `web/` | The Svelte UI, built into `web/dist` and embedded in the binary. |
| `brand/` | Logo set, colours and usage rules. |

## Contributing

Bug reports, ideas and pull requests are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) first; it covers the dev loop, tests and what makes a good change. Please follow the [Code of Conduct](CODE_OF_CONDUCT.md). Found a vulnerability? See [SECURITY.md](SECURITY.md) and do not open a public issue.

## Licence

reet.sh is free software under the [GNU Affero General Public License v3.0](LICENSE). In short: use it, change it, run it for yourself or your team; if you offer a modified version to others over a network, share your changes under the same licence.

reet.sh is an independent project and is not affiliated with or endorsed by skills.sh or Vercel.

---

<div align="center">

<img src="brand/logo/tile-ink.svg" alt="" width="28" height="28">

**reet.sh** · Your shelf for everything AI<br>
Developed by [EyUp.io](https://eyup.io)

</div>

For scan authentication, export `REET_TOKEN`, use `reet scan --env-file .env`, or
enter a personal API token at the hidden interactive prompt. Tokens entered at
the prompt are not saved. On a machine enrolled with `reet agent enroll` and no personal token anywhere,
`reet scan` reports with the machine's own enrolment instead (`--agent-config`
names another enrolment file): only to the controller it was enrolled with and
only under its own name, so `--server` and `--env` may be left out and a
different one is refused before anything is sent. `--reconcile` is then skipped
with one line, since merging machine names needs a personal token or **Merge** on
the Machines page; the inventory still goes. A token, when there is one, wins.
The running agent scans by itself as soon as `reet agent run` starts and every
minute after, so an enrolled machine needs no manual scan. See [scanner authentication](docs/binary-installation.md#scanner-authentication).

Interactive commands also ask for missing sync targets, restore identifiers,
backup paths, passwords and keys when needed. Saved values are used first;
secrets stay hidden, and noninteractive commands report missing required inputs.
See [missing command inputs](docs/binary-installation.md#missing-command-inputs).

### Setups and machines

The workspace separates **Skills**, **Lists**, **Setups** and **Machines**. Use a list's
**Prepare a machine** action to review its skills against a target inventory. Setup
profiles show captured coverage, exclusions and revision comparisons, with a guided
local recovery flow. Syncing a profile transfers metadata, not its encrypted snapshot.
See [binary installation](docs/binary-installation.md).

Remote Linux/macOS terminals have a dedicated **Terminals** workspace. The active-session
band on **Control** links directly back to each existing shell. The screen fills the
remaining viewport; session navigation, Disconnect/Reconnect and Manage actions stay
close by, with machine health and setup under **Details & help**. Legacy Machines
terminal links still work. **Find** searches machines by host or shell user, and
phone screens keep the selected user/host visible. Unconfirmed creation retries
stay with their original machine and title while you work elsewhere.

Ctrl+C interrupts (or copies selected output on Windows/Linux); the **Interrupt**
button always sends Ctrl+C. Ctrl+V/Cmd+V pastes, Ctrl+X stays a shell/editor key,
and right-click opens Copy/Paste. Shift+right-click keeps the browser menu. Multiple
lines, control characters and large pastes require review before sending.
Disconnect leaves the shell running; **End session** stops its work. A session whose
agent has exited can be continued from **Manage → Continue session…**: reet starts a
new terminal in the same folder and asks the agent to resume its last conversation
there, on a machine that reports resume support. Removing a closed session from history
is available under **Manage → Remove from history**. This hides its record without
deleting machine files, and works while remote terminal execution is disabled. Active
or pending sessions must be ended first.
Terminals require controller opt-in (`reet terminal start` with HTTPS/accounts)
and explicit host-local consent, including for root-owned enrollments. Sessions
survive browser/agent disconnects while tmux remains running. See the
[remote machine runbook](docs/remote-machine-operations.md) for setup and rollback.
