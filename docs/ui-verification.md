# UI verification — 4 November 2026

## A Factory outcome's start (26 December 2026)

What changed is in [the handoff entry](handoffs/log/FACTORY-START-1.md) (FACTORY-START-1); what a person sees is in
[Factory](factory.md#while-a-pipeline-starts). After **Approve and start** the Factory opens on the outcome's first
pipeline, where the form had a page of results. That page is left for an outcome that an agent controls and for a work
order that did more than add pipelines.

`web/tests/gaffer-factory.e2e.mjs` draws an outcome of four that is starting: one works, one's microVM is cloning, one
waits for its turn to make one, and one starts on the machine itself. At 1440 and 390 px, light and dark, it checks the
bar and its sentence in the list, the four steps and the brief in the detail, a step that failed, a microVM that is kept,
a stop that is refused, a clock that never goes back, bars that stand still with reduced motion, and that each step is
said once to a screen reader. `gaffer-outcome.e2e.mjs`, `factory-templates.e2e.mjs` and `work-order.e2e.mjs` check where
Start leads, and where Back goes from there.

![A pipeline's start in its detail](images/ui/factory-start-1440-light.png)
![The same on a phone, dark](images/ui/factory-start-390-dark.png)

## A Factory decision in its session (20 November 2026)

What changed is in [handoff.md](../handoff.md) (FACTORY-DECISION-1); what a person sees is in
[Factory](factory.md#gaffer-decides).

The fixture in `web/tests/factory-decision.e2e.mjs`: a code stage whose review recommends telling the agent, at 1440
light and 390 dark. Checked: the card names the stage and why it stopped, **Gaffer recommends** with its reason,
**Gaffer's latest review** opening in place, the note that says **You decide this outcome's decisions** and how to
hand them to Gaffer, and the choices. At 390 with a long recommendation the block scrolls and the last choice can be
brought into view and pressed; the choices stay at its foot while the review scrolls.

Seen and fixed while looking: the long card was taller than the fixed-height workspace and its buttons were clipped
with nothing to scroll; the block now keeps a bounded height and scrolls itself. The session card also repeated the
dead end "Read its latest review" without showing it, and said nothing about who was deciding.

Commands run in this container: `npm --prefix web run check` (unit tests and svelte-check: zero errors and warnings),
`npm --prefix web run build`, `go vet ./...`, `go test -race ./...`, and `factory-decision.e2e.mjs`,
`gaffer-factory.e2e.mjs`, `gaffer-factory-session.e2e.mjs`, `factory-pieces.e2e.mjs` and `session-workspace.e2e.mjs`
against `vite preview` with the container's Chromium. Fixtures only; no real controller, machine or paid AI provider
was contacted.

![A Factory decision at 390, dark](images/ui/factory-decision-390-dark.png)
![A long Factory decision at 390, light](images/ui/factory-decision-long-390.png)

## Retire the old skill-sync web controls (20 November 2026, PR #850)

The continuation removes Advanced sync, per-machine selections, preview/approve
controls, the job activity dock and private pin/adoption screens. Legacy plan
addresses lead to `/sync`. Machine cards, Home and session details use current
reconcile reports; inventory and old jobs cannot establish sync. Add a machine
waits for its first reconcile result. Write a skill saves the library version
and links to current progress without a Sync all action.

New pure regressions cover missing reports, paused/offline/failed states,
protocol mismatches, pending work and redirects. The browser regression
`node web/tests/library-machine-flow.e2e.mjs` covers retained connector updates,
pause, removal of old actions, failed status reads, legacy URLs and layout at
1440 and 390 in light and dark. It passed locally using a headless Chromium
build; the earlier Unix-socket startup limitation below was resolved for these
checks. No real machine or paid AI provider was contacted.

`npm run check --prefix web` passed (unit tests and svelte-check: zero errors and
warnings). `npm run build --prefix web` passed. All 17 affected browser specs passed locally: `library-machine-flow`,
`sync-page`, `machines-fleet`, `machines-search`, `first-machine`, `add-machine`,
`first-skills`, `written-skill-record`, `home`, `sessions`, `control`,
`machine-import`, `skill-open`, `skill-card`, `skills-new`, `skills-prune` and
`empty-states` (each run with `node web/tests/<name>.e2e.mjs` against Vite preview).
These cover updates and connection flows retained from the old Control suite,
plus the existing skill lifecycle and version-history checks. Tests whose only
subject was the removed plan/pin engine were deleted with that engine.

The strict documentation build and rendered-site checks passed (59 pages).
`git diff --check` passed. Local Go vet/race checks cannot run because this
computer has no Go language toolchain; final Go and integration CI remains a
required gate on the PR.

Captures show a successful inventory read alongside a failed reconcile-status
read: the card correctly says **Skill sync not confirmed** while retaining the
connector update control. The desktop light and phone dark images were visually
inspected; all four captures are retained:

- [1440, light](images/ui/machines-library-1440-light.png)
- [1440, dark](images/ui/machines-library-1440-dark.png)
- [390, light](images/ui/machines-library-390-light.png)
- [390, dark](images/ui/machines-library-390-dark.png)

## Skills lifecycle documentation continuation (20 November 2026)

Reviewed merged PR #845 at `820631e74001eec6e2b8d2dcf4198384f213f060`.
Its final head `7f9b297a` has successful test, web, benchmark comparison,
CodeQL and both real-agent checks. The archived foreign published-skill review
thread is resolved; its fix is `9caf1cf7` and the query optimisation is `5a1bba96`.
Those are GitHub CI results, not new local Go test runs.

The continuation changes documentation only: README, changelog, library/sync
and machine guides, and retirement notices at the five old skill-content guide
URLs. Controller-move identity and recovery instructions remain available.

Local checks on this continuation:

- `npm ci --prefix web` — passed.
- `npm run check --prefix web` — passed, including unit tests; svelte-check
  reported zero errors and zero warnings.
- `npm run build --prefix web` — passed.
- `mkdocs build --strict` (using `docs/requirements.txt` in a virtual environment)
  — passed.
- `python scripts/check-docs.py` — passed: 59 pages, including links, anchors,
  assets, metadata, schema, search, sitemap and crawler files.
- `git diff --check` — passed.
- `node web/tests/skill-open.e2e.mjs` and
  `node web/tests/sync-page.e2e.mjs`, with Vite preview running — blocked before
  any page assertions: Chromium cannot create its process singleton Unix socket
  in this execution environment (`socket() failed: Operation not permitted`).
  No fresh captures or successful local browser checks are claimed.

Remaining: Task 17's legacy web engine removal and its affected browser checks,
then Task 18's full Go/browser verification and 1440/390 light/dark captures.
The plan is not complete merely because PR #845 was merged.

## Usage page, and plan limits always on (18 November 2026)

What was checked: the new page at **More → Usage** (`web/src/lib/UsagePage.svelte`, words in `web/src/lib/usage.ts`),
the **See all usage** link in the plan chips' **Plan limits** panel, and **Settings → Agents**, where the Plan limits
switch is replaced by a sentence under **Usage** and the same link. Fixtures only; no real controller or machine.

- `node src/lib/usage.test.mjs` (in `npm run test`): ranges from a named time zone, including across the clock
  changes in London (25 October 2026) and New York (8 March 2026); the totals line with and without "counted since";
  each agent's tokens line; each plan sentence; the remembered period with storage that throws.
- `node web/tests/usage.e2e.mjs` (job `phone-chat` in `terminal-browser.yml`): the More item and its landing at 1440
  and 390; every agent block in the catalogue's order, tokens first, with plans drawn for any agent that has windows
  (Claude Code session and week; OpenCode session, week and month; Copilot three monthly scoped windows; Antigravity a
  scoped "Other models" window kept from a slowed-down read, dimmed with its line) and the right sentence for an
  API-key sign-in, no sign-in, an expired sign-in, an agent no machine answers for (Cline), a terminal-only agent's
  tokens, a failed read, terminal access off and no machine; the
  period switch changing the request's range and the totals, remembered across a reload; the sessions table, and its
  cards at 390 with 44 px links; the Factory and removed-from-history marks; the empty account; a quiet refresh that
  fails keeping the last figures, then **Try again**; a refused read signing out; **See all usage** from Home's chips;
  the Settings link; and at 320, 390, 834 and 1440 in light and dark: no sideways scroll, nothing under 14 px (the
  agents' decorative marks aside), 44 px period buttons on touch, a visible focus ring.
- `account.e2e.mjs` and `agent-accounts.e2e.mjs`: the switch is gone, the note and link are there, and a machine's
  sign-ins never tell the person to turn plan limits on, even when an older controller's answer says `planLimits:false`.

Captures, at device scale 2, each looked at:

- ![Usage at 1440, light](images/ui/usage-1440-light.png) — six agent blocks in three columns, each led by its token
  figure; plans for Claude Code, OpenCode, Antigravity and Copilot with their scoped and monthly windows, low windows in
  the warning colour and the Antigravity figures dimmed; the sessions table with numbers right-aligned.
- ![Usage at 834, dark](images/ui/usage-834-dark.png) — two columns of agents; the table fits without scrolling. The
  first capture broke model names at their hyphens over three lines; the model column now keeps one line and the
  last-activity column wraps instead.
- ![Usage at 390, light](images/ui/usage-390-light.png) — one column; sessions as cards. The bottom bar shows mid-page
  because a full-page capture draws fixed bars where the window was.

Also fixed after looking: an agent's sentence once read "Google Antigravity (AGY)'s plan"; it now says "this
agent's plan". A reset 2 h 59.6 min away read "resets in 2 h 60 min"; `resetsIn` now rounds to the minute before
splitting (a unit case in `agentAccounts.test.mjs`). Not checked: a screen reader, a real tablet, and a real account's figures.

## Your Factory crew: choices from the machines (17 November 2026)

What changed is in [handoff.md](../handoff.md) (CREW-CHOICES-1) and the [changelog](../CHANGELOG.md); what a person
sees is in [Gaffer AI](gaffer-ai.md#settings-for-the-whole-account) and [Factory](factory.md#your-factory-crew).

The fixture in `web/tests/gaffer-settings.e2e.mjs`: two machines, Claude Code on both with different efforts, OpenCode
on one with none, Codex and the others on neither. Heavy is saved on Claude Code with a model and an effort the
machines offer, a backup on OpenCode, and a further backup on a model no machine lists at an effort none offers.

Checked at 1440 in light and dark and at 390 in light and dark (emulated, a touch phone at 390): the agent, model and
effort selects of a row are 44 px high and line up (within 1 px) at 1440, and stack at 390 at the row's full width;
neither the page nor the crew scrolls sideways; the model note and the effort hint sit under their own select. Seen
and fixed while looking: the model select had the outcome dialog's field colours, not this form's, so a row read as
two kinds of field (it now takes the form's); the effort hint ran across the model's column under the model's note
(it now sits under the effort select); and on a phone the tab bar and the Gaffer button covered the bottom of a
capture of the crew (they are hidden for the capture only).

![Your Factory crew at 1440, light](images/ui/crew-choices-1440-light.png)
![Your Factory crew at 390, dark](images/ui/crew-choices-390-dark.png)

## Desks (16 November 2026)

What changed is in [handoff.md](../handoff.md) (DESKS-1) and the [changelog](../CHANGELOG.md); what a person sees is
[Desks](desks.md). Checked on the branch head with the final fixes (docs commit 542f998 on top of 910df48).

Commands run in this container:

- `npm --prefix web run check`: exit 0; svelte-check 506 files, 0 errors, 0 warnings; the unit tests 1266 of 1266
  passing (106 files, the desk tree, autosave, pane states, keys and Type in all gate among them).
- `npm --prefix web run build`: exit 0.
- `npm --prefix web run preview -- --host 127.0.0.1 --port 4391 --strictPort`, then each browser file with
  `--trace off` and the container's Chromium. All thirteen exited 0; the last line of each:
  - `desks.e2e.mjs`: "Desks passed: top bar, empty list, last desk, … templates listed, an ended pane forgotten, a
    session cleared from its pane, delete and its shells, another browser’s change, a refused save, the controller’s
    refusals, a server-adjusted save, the save on pagehide, one start per press and the limits, nothing carried over,
    Try again, a retried save after leaving, one instruction elsewhere, Zoom focuses, the query answers, a held paste,
    the source pane."
  - `desks-phone.e2e.mjs`: "Desks on a phone passed: one pane and chips, the tree kept, 44 px targets."
  - `sessions.e2e.mjs`: "Sessions: groups shared with Home, … and the YOLO decisions line."
  - `sessions-phone.e2e.mjs`: "Sessions on a phone: the session screen with the keyboard open at 320 and 390 px, …"
  - `terminal-workspace.e2e.mjs`: "Terminal workspace passed: viewport bounds, … responsive layouts and role
    isolation."
  - `terminal-lifecycle.e2e.mjs`: "Terminal lifecycle passed: machine search/context, … and a lost shell counted once
    until seen."
  - `terminal-organisation.e2e.mjs`: "Session organisation passed: immutable cross-machine context actions, … themes
    and guarded command insertion."
  - `terminal-phone.e2e.mjs`: "Terminal phone layout passed: 11 px default, … desktop and tablet unchanged."
  - `home.e2e.mjs`: "Home: fleet strip with sessions running, … and the width, theme, target, focus and motion
    matrix."
  - `navigation.e2e.mjs`: "Navigation: four desktop tabs with Home current, … same-origin fonts."
  - `phone-zoom.e2e.mjs`: "Phone zoom: 46 screens at 320, 360, 390, 412px keep the device width with every control
    reachable (35.0s)."
  - `shell-fidelity.e2e.mjs`: "PASS shell fidelity: 1440 / 1239 / 1100 / 834 / 651 / 390 / 320, dark and light"
  - `empty-states.e2e.mjs`: "Empty states: Sync asks for a machine first, …"
- `go vet ./...` and `go build ./...`: exit 0.
- `go test -count=1 -race ./internal/desk/ ./internal/terminalhost/ ./internal/terminalproto/
  ./internal/terminalagent/ ./internal/terminalbroker/`: all `ok` (terminalhost 78 s, terminalbroker 104 s). zsh 5.9 is
  installed here, and `-v -run Zsh` showed the zsh wrapper tests run and pass, not skip:
  `TestZshWrapperKeepsHistoryAcrossShells`, `TestZshWrapperSourcesUserRc`, `TestZshWrapperHonoursXDGZdotdir`.
- `go test -count=1 -race -run 'Desk|Reopen|LiveDir|Revoke|Archive' ./internal/store/` and the same pattern in
  `./internal/api/`: `ok` (48 s and 38 s). `-v -run TestDeskPaneRestoredAfterTmuxServerEnds ./internal/api/` passed:
  a private tmux server ended and restarted, the pane's shell reported lost, and a reopen in its last folder with its
  history.
- The whole `internal/store` and `internal/api` suites were not run here (10 to 25 minutes each); CI runs them in the
  `test` job.

What CI showed: on commit f776e4f, before the final fix wave, all 31 checks finished: 27 passed and 4 were skipped by
design (deploy, verify and two publish jobs). They include the full Go `test` job, `terminal-browser` running
`desks.e2e.mjs` and `desks-phone.e2e.mjs` for the first time, `native service` on macOS and Ubuntu, and `phone-zoom`.
On the final code head (910df48) the run had not finished when this was written: 23 passed, 3 skipped by design, and
`test`, `terminal-browser`, `native service (macos-latest)` and `compare` still running. The two docs commits after it
change no code.

Screenshots, taken with the built app and the desk browser test's own synthetic answers (a throwaway script outside the
repository) at 1440 × 900, 820 × 1180 (touch) and 390 × 844 (touch), light and dark, and looked at one by one: the
Desks list with a Templates group, a 2 + 1 tab (at 390 px, the single pane with chips), a grid of four, Type in all
panes on with three receivers, the pane states (lost, folder gone, agent ended, not started; on a phone one per chip),
the close dialog in both wordings, the start-up command bar, and a template's own page. Three are kept:

![The Desks list, desktop dark](design/desks/built-list.png)
![A 2 + 1 tab, desktop light](design/desks/built-2plus1-light.png)
![One pane with chips on a phone, dark](design/desks/built-phone.png)

What was seen:

- No page scrolled sideways at any of the three widths, and no heading or label was cut short in either theme.
- The list shows the desks, the New desk card, then **Templates** with its cards in the same style. The template cards
  carry no live or reopen pills.
- Pane cards: each state's tag, heading, sentence and buttons as in `PANE_CARDS`; on a phone the buttons fill the
  width. A template's panes show Not started with no button, under "This is a template. Make a desk from it to start
  shells." and **New desk from this template**; its tab bar has no **+** and its toolbar no split or zoom.
- The close dialog says "The session stays in Sessions as ended, …" with the history setting off and "The session
  leaves Sessions, …" with it on, End the shell chosen; on a phone it is a bottom sheet.
- Type in all panes: the stripe says "Typing in 4 panes on this tab. Turns off when you change tab." and all four pane
  headers, the focused one included, say **Receiving**. The button is not on the page at 390 px. The stub terminal does
  not echo, so the typed text does not show in the panes.
- Things that look wrong or could be better, none fixed here:
  - On touch at 820 and 390 px a tab named "db" is 43 × 44 px, one pixel under the 44 px rule in width.
  - At 820 px the right end of the shared toolbar is cut: in the 2 + 1 tab the Theatre view button shows only its
    left edge, and in the pane-state and start-up shots it is out of view. Whether the toolbar scrolls to it was not
    checked.
  - On touch every pane carries its own on-screen key bar; in a half-width pane at 820 px the bar is cut after "Ctrl".
    The key bar's 40 px keys are the terminal's existing phone size (asserted in `terminal-phone.e2e.mjs`).
  - The floating Gaffer button sits over pane content at every width (over the beta pane at 820 px, over a card's tab
    strip on the phone list).
  - The close dialog is a little narrower with the shorter "leaves Sessions" sentence than with "stays in Sessions".
  - A desk card counts never-started panes in "N to reopen" (the split desk's nine empty panes show as "9 to reopen"),
    and an empty desk's card draws one empty tab in its strip.

Not checked:

- A real machine reboot, with reet's service starting again (restore is tested by ending the test's own tmux server).
- zsh on macOS (zsh ran on Linux 5.9 only), and a `ZDOTDIR` exported before the shell starts or set in `/etc/zshenv`.
- A real second browser on another device (another browser's change is checked with synthetic answers only).
- A real machine running a desk-shell reet older than this branch.
- The whole `internal/store` and `internal/api` suites locally.
- Any width other than 1440, 820 and 390 px; Safari and Firefox; a real phone or tablet; a screen reader.
- Real machines and real shells in the browser tests: every browser file runs on synthetic answers and a stub
  terminal socket.
- Any browser file not listed above.
## A pull request appears in the stages while the agent works (16 November 2026)

What changed is in [handoff.md](../handoff.md) and the [changelog](../CHANGELOG.md).

Commands run in this container:

- `cd web && npm run check`: 0 errors, 0 warnings (including the new
  `pullFacts.test.mjs` cases for the two GitHub clocks and their boundary).
- `npm run build`, `npx vite preview --port 4188 --strictPort`, then
  `node tests/session-workspace.e2e.mjs`: passes in full, both themes and
  widths. A new case opens with `no_pr`, changes the fixture to answer with a
  pull request, advances the page clock 25 seconds and checks the **Pull
  request** card and the **PR** stage turn Done — it fails on the old
  two-minute cadence.

## Overlays within the safe area, and dictation in a chat (15 November 2026)

What changed is in [handoff.md](../handoff.md) (MOBILE-3) and the [changelog](../CHANGELOG.md).

Commands run in this container:

- `cd web && npm run check`: 0 errors, 0 warnings.
- `npm run build`, `npx vite preview --port 4173 --strictPort`, then:
  - **New sections** in `terminal-focus.e2e.mjs`, passing, and each seen failing against a build of `main`:
    - `overlays and insets`: Start an agent, the sessions drawer, Compose, the Appearance drawer, Session actions and
      the Gaffer panel, each held inside the safe area at 390 × 844 (47 px top, 34 px bottom) and 844 × 390 (47 px
      sides, 21 px bottom). On `main` Start an agent's foot is at 389 px of 390, under the 21 px inset.
    - `chat dictation`: the 44 px Dictate button in a chat's composer, a phrase joining the draft, where the audio
      goes said while it listens, sending stopping it, a refusal, and no button without speech recognition.
  - **Existing suites**, all passing on the final build: `phone-dialogs` (26 dialogs at six phone sizes, with the
    shared shell's styles changed), `terminal-compose` (with Dictate now its own component), `chat`, `chat-controls`,
    `gaffer-chat`, `gaffer-widget-ux`, `gaffer-layout`, `home`, `sessions`, `sessions-phone`, `terminal-phone`,
    `terminal-workspace`, `phone-zoom`, `phone-layout`, `inbox`, `navigation`, `projects`, `add-project`,
    `start-agent`, `session-workspace`, `lists`, `loading`, `question-card`, `terminal-lifecycle`,
    `terminal-clipboard`, `add-machine` and `machines-fleet`.
- The real browser, broker and tmux shell (`TestTerminalPrivateLifecyclePreservesActualShell`) and `go test ./web`:
  pass.
- A separate audit opened the bell's panel as well, upright and sideways with the insets on: inside the safe area.

Not checked: a real phone, notch or microphone; Safari and Firefox; the save dock, the sync dock, the project rail's
drawer and a maximised pane with the insets on (changed by the same one-line rule as the others, not opened); popover
menus placed at the pointer; the light theme; the rest of the browser suites and the full `go test -race ./...`
(left to CI).

## Compose, attention grouping, chat-turn notifications, safe areas (15 November 2026)

What changed is in [handoff.md](../handoff.md) (MOBILE-2) and the [changelog](../CHANGELOG.md).

Commands run in this container:

- `cd web && npm run check`: 0 errors, 0 warnings. New: `terminal/compose.test.mjs` (4 cases) and a grouping case in
  `home.test.mjs`.
- `npm run build`, `npx vite preview --port 4173 --strictPort`, then:
  - **New**, passing: `terminal-compose.e2e.mjs` (the toolbar entry in view at 390 px, the message field's
    attributes and 16 px text, Send and Insert as one paste, the kept draft, the several-lines warning, bracketed
    paste, dictation through a stand-in recogniser and its refusal, a browser with no speech recognition, Ctrl+Enter,
    a dropped connection).
  - **New sections** in `terminal-focus.e2e.mjs`, passing: an approval said twice and not three times at 390 px and
    kept at 820 px; safe areas at 390 × 844 with a 34 px home indicator and at 844 × 390 with 47 px side notches,
    made real with `Emulation.setSafeAreaInsetsOverride`; the four groupings at 360 px with Needs you first.
  - Each new section, and every section of the compose test, was run against a build of `main` and seen to fail.
  - **Existing suites**, all passing on the final build: `terminal-phone`, `sessions-phone`, `home`, `sessions`,
    `phone-zoom`, `device-push`, `chat`, `gaffer-layout`, `gaffer-widget-ux`, `terminal-workspace`, `phone-layout`,
    `calm-session`, `loading`, `loading-width`, `phone-dialogs`, `terminal-lifecycle`, `terminal-organisation`,
    `start-agent`, `session-workspace`, `question-card`, `terminal-clipboard`, `terminal-upload`, `navigation`,
    `supporting-nav`, `gaffer-chat`, `chat-controls` and `inbox`. `terminal-phone` now expects `viewport-fit=cover`
    in the viewport tag.
- The real browser, broker and tmux shell:
  `LANG=C.UTF-8 REET_BROWSER_TESTS=1 go test -count=1 ./internal/api -run '^TestTerminalPrivateLifecyclePreservesActualShell$'`
  passes.
- `go vet ./internal/api`; `go test ./internal/api -run 'Push|Attention'` (new:
  `TestPushTellsAChatTurnThatFinishedWhileTheSessionRunsOn`) and `go test ./web`: pass.
- Screenshots were looked at in the dark theme: the compose sheet at 390 and 820 px, the Attention grouping at 360
  and 390 px, and a focused terminal with the insets on, upright and sideways.

Measured with the insets on: a focused terminal at 390 × 844 has 46 rows above a 34 px home indicator (49 without);
sideways with 47 px notches it has 109 columns (124 without).

Seen and changed on the way: Compose was first the key row's leading key, which left Ctrl half out of view at
390 px. It moved to the terminal toolbar, and the key row is as it was (Esc, Tab and Ctrl in view).

Not checked: a real phone, notch or home indicator; a real microphone or speech service; Safari and Firefox; the
light theme for these screens; the rest of the browser suites and the full `go test -race ./...` (left to CI); the new
Go test against `main`.

## Sessions on phones and tablets, and notifications on a device (15 November 2026)

What changed is in [handoff.md](../handoff.md) (MOBILE-1), the [changelog](../CHANGELOG.md),
[Terminal workspace](terminal-workspace.md) and [Notifications on a device](push-notifications.md).

Sizes used throughout, touch emulated in Chromium: 390 × 844, 360 × 640 and 320 × 568 (phones), 844 × 390
(sideways), 820 × 1180 and 1180 × 820 (tablets).

Rows the terminal is given, before and after, from a fixture socket that repaints for its size:

| Screen | Before | After |
| --- | --- | --- |
| 390 × 844 | 28 | 49 |
| 390 × 844, keyboard up | 21 | 26 |
| 360 × 640 | 13 | 33 |
| 320 × 568 | not measured | 28 |
| 844 × 390 | 9 | 21 |
| 820 × 1180, keyboard up | 13 | 30 |

Commands run in this container:

- `cd web && npm run check`: 0 errors, 0 warnings. New: `pushSupport.test.mjs` (6 cases).
- `npm run build`, `npx vite preview --port 4173 --strictPort`, then:
  - **New**, passing: `terminal-focus.e2e.mjs` and `device-push.e2e.mjs`. Each section of both was run against a
    build of `main` and seen to fail there.
  - **Changed and passing**: `terminal-phone`, `sessions-phone`, `sessions`, `terminal-workspace`, `terminal-start`,
    `terminal-lifecycle`, `terminal-organisation`, `start-agent`, `gaffer-widget-ux`, `gaffer-layout`, and
    `phone-zoom` (now with the device card and a long device name at 320 to 412 px). `loading-workspace` changed
    too; see below.
  - **Every other suite** in `web/tests` was run once on this branch while it was being finished, and 21 that a
    later change could touch were run again on the final build. All pass except the three below.
- `go vet ./...`; `go test` for `internal/webpush`, `internal/store`, `web`, and `internal/api` with
  `-run 'Push|Notification|Attention|Yolo'`: pass.
- Screenshots were looked at in the dark theme at every size above, before and after, and in the light theme for
  the focused terminal, the Sessions tab, the drawer and the Notifications page at 390 and 820 px.

What the existing suites caught, each fixed:

- `terminal-workspace` at 390 × 420: the 8-row floor's last row was 1/16 px past its host's foot once the Gaffer
  strip was gone. `clientHeight` had rounded the host's height.
- `loading-workspace`: the skeleton and the focused screen differed by the 8 px inset and the toolbar. The skeleton
  and the static boot shell now draw a phone session as focus mode does.
- `gaffer-chat` at 800 px: closing Gaffer left focus on nothing, because it went to the hidden floating launcher.
  The circle also appeared for about 150 ms while a session loaded (traced frame by frame), and no longer does.
- `phone-dialogs`: Session actions were out of reach in a focused terminal. They stay in its header; all five
  header controls fit at 320 px with no sideways scroll.

Suites whose phone-width steps are about the full session chrome (the workspace toolbar, the pane header) now start
with focus off, as Exit focus leaves it: `terminal-phone`, `sessions-phone`, `sessions`, `terminal-workspace`,
`terminal-lifecycle`, `terminal-organisation` and `start-agent`. Without that, `start-agent` waited for ever on a
toolbar button that focus mode hides.

Not passing, and why:

- `loading-workspace.e2e.mjs` fails on `main` too: at 390 px the skeleton's toolbar sits 1 px from the real one. On
  this branch the session case passes (a focused phone session has no toolbar in either) and the bare `/sessions`
  case still shows that 1 px.
- `stage5-acceptance.e2e.mjs` only runs through its Go fixture, and `session-board.e2e.mjs` needs the dev server on
  port 5173. Neither was run.

`terminal.e2e.mjs`, the real browser, broker and tmux shell, failed in CI (`terminal-browser`) on this branch: at
390 px it presses the footer's **Focus terminal**, which focus mode hides. It now presses **Exit focus** first, as a
person wanting the full chrome would. Run here afterwards through its fixture, it passes:
`LANG=C.UTF-8 REET_BROWSER_TESTS=1 go test -count=1 ./internal/api -run '^TestTerminalPrivateLifecyclePreservesActualShell$'`
(without a UTF-8 locale this container fails its emoji step, on any branch).

Not checked: a real phone or tablet; Safari and Firefox; a real push through a push service; the full
`go test -race ./...` (left to CI); momentum scrolling, pinch zoom and text selection in the terminal; a notch held
sideways.

## Start in a GitHub repository without adding a project (14 November 2026)

Four changes to the From GitHub path:

- **Add a project → From GitHub** lists the repositories the chosen machine's gh sign-in reaches, as a searchable
  combobox (`RepoField.svelte`).
- **Start an agent** and Factory's **Give Gaffer an outcome** gain **A repository from GitHub…** in their Project field.
  The repository is cloned and saved as a project as you start, or the existing project is reused.
- The Sessions screen's desktop **Add a project** now offers From GitHub.
- A project from GitHub shows its `owner/name` on its rail card, in the Sessions list and in Manage projects.

Commands run in this container:

- `cd web && npm run check`: 0 errors, 0 warnings. `typeScale.test.mjs` caught a 13 px option line, which was raised
  to 14 px.
- `npm run build`, `npx vite preview --port 4173 --strictPort`, then each of these passes in full:
  - `add-project-github.e2e.mjs`. New sections cover: the list at 1280 and 390 px (filter, arrows, Enter, Escape that
    leaves the dialog open, tap, a typed repository that isn't listed, a refusal said under the field, an older machine
    that is never asked); From GitHub through the Sessions screen's Add at both widths (the 1280 px section was seen
    failing on main: no tabs); the source on the rail card.
  - `start-agent.e2e.mjs`. It picks a repository from the list and Start clones it. The create goes to the new project
    with a worktree, `base: "main"` and `projectId`. Picked again, the project is reused and nothing is cloned.
  - `gaffer-outcome.e2e.mjs`. At 1440 and 390 px only a machine that can clone is offered. Ask Gaffer for a plan clones
    first and plans in the new project. A repository already cloned is used as it is.
  - `add-project.e2e.mjs`, `add-project-edit.e2e.mjs`, `sessions.e2e.mjs`, `sessions-phone.e2e.mjs`, `home.e2e.mjs`,
    `phone-dialogs.e2e.mjs`, `loading-width.e2e.mjs` and `phone-zoom.e2e.mjs`.
- Screenshots were looked at. The open list at 390 dark and 1280 light: on desktop the list first floated over the
  dialog body and was clipped, so it now sits in the form's flow. The rail at 301 px and the phone Sessions screen: the
  source first shared the details line and cut the machine and branch to "stu…" and "ma…", so it has a line of its own.

## Repository picker: a filter with no matches (15 November 2026)

Typing something the loaded list does not contain closed the list but left "Choose from studio's GitHub repositories…"
under the field, as if the options were still there. The field now says `No repository in studio's list matches "…"`
and still accepts the typed name, so a repository that is not listed (no access, fresh, or beyond the 200 most
recently pushed) can still be used. The filter itself is one local pass over the list already read, so no request is
made while typing.

Commands run in this container:

- `cd web && npm run check`: 0 errors, 0 warnings; the new `filterRepositories` cases in
  `src/lib/githubRepo.test.mjs` pass (empty query, owner or repository alone, letter case and edge space, no match).
- `npm run build`, `npx vite preview --port 4321 --strictPort`, then each passes in full:
  `node tests/add-project-github.e2e.mjs`, `node tests/start-agent.e2e.mjs` and
  `node tests/gaffer-outcome.e2e.mjs` (the last two cover the two entry points picking a repository and cloning or
  reusing it).

- `go test -race` for `terminalproto`, `terminalhost`, `terminalagent`, `agenthealth`, `terminalbroker` and `api`:
  passes.
- Real `gh` output for the listing's `--jq` (compact JSON, RFC 3339 times) parses through `ListRepos`. Real `gh` run
  with reet's clean environment and no login answers `not_signed_in`.

Not checked: a real list from a signed-in account (this container's GitHub access cannot call `user/repos`), a real
clone started from Start an agent or Factory, and a tablet-width screenshot.

Then **temporary projects**. A repository picked in Start an agent or Factory is saved as a temporary project. The
controller removes it and deletes its clone once nothing uses it and nothing would be lost. Otherwise the card says
why it stays, and **Keep this project** keeps it for good.

- `go test -race ./internal/store ./internal/api` passes. The new tests cover:
  - removal when safe;
  - no action while the project is new, has a session open in it, or has a Factory outcome running;
  - staying with the Remove dialog's sentence while work would be lost, then going once nothing would be;
  - a machine that cannot be asked;
  - Keep;
  - `from-github` with `temporary`.
  The saved-Projects import test caught the migration's own scan missing the new columns, which was fixed.
- `start-agent`, `gaffer-outcome`, `add-project-github` (new section: "· temporary", the kept sentence and Keep this
  project, at 1280 and 390 px), `home` and `sessions-phone` e2e pass. The section first showed "eyupio/reet.sh·
  temporary": Svelte drops a leading space inside an element, so the space is now an expression.
- A screenshot of a temporary card at 1280 px was looked at.
- `terminal-phone.e2e.mjs` failed once in CI and once in nine local runs. It read the inputs as soon as the held Esc
  was released, before the key reached the test's socket. It now waits for the key and then for any repeat, and passed
  6/6. The same file on main passed 6/6 before the change: the race was in the test, not in this branch.

Not checked: a real temporary clone removed on a machine.

## Machines follow a move with nothing run on them (14 November 2026)

The Move page's step 4 was a `reet agent set-server` command to copy. It is now **Machines follow on their own**: a
list of every enrolled machine and where it is in the move, polled every ten seconds while the fence stands. A fence
raised with no address asks for one, and **Change the address** corrects it, without lifting the fence.

Commands run in this container:

- `cd web && npm run check`: 0 errors, 0 warnings; `controllerMove.test.mjs` covers the states, the tally and the
  `http://` warning.
- `npm run build`, `npx vite preview --port 4173 --strictPort` and `node tests/admin-backups.e2e.mjs`: passes. It now
  checks that no `set-server` command is on the page, the four machine states with their words, the `http://`
  warning, giving and changing the address while fenced (PATCH sent, nothing lifted), and at 390 and 320 px in both
  themes no sideways scroll and 44 px buttons. Screenshots at 390 dark and 320 light were looked at; the list first
  inherited the steps' list padding and was fixed.
- A live run with no fixtures: one controller and one enrolled agent (built as `v99.0.0`, because the controller's
  automatic update otherwise replaces a `dev` binary with the published release mid-test). Fenced with no address,
  the agent said so and the fence recorded it as told. A second controller was started from a copy of the database,
  the address was given with PATCH, and the agent moved to it on its own within a minute; the old controller listed
  it as moved to that address. Then the second controller was fenced naming a third, switched off, and the agent
  restarted before the third was up: it kept the address, was refused once, and moved on the next try.

Not checked: a tablet-width screenshot, a real HTTPS address, more than one machine for real.
## The on-screen terminal keys (14 November 2026)

The terminal's on-screen keys were rebuilt: shown on every touch screen, a row that leads with Esc, Tab and the
modifiers with the arrows fixed at its end, modifiers that lock, keys that repeat when held, and a second row in place
of the floating pad.

Commands run in this container:

- `cd web && npm ci --no-audit --no-fund`, `npm run check`, `npm run build`.
- `npm run dev -- --host 127.0.0.1 --port 4175` and, with `REET_UI_URL` and `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH` set,
  `node tests/terminal-phone.e2e.mjs`: passes. The same test run against main's code fails at the first new check (the
  arrows are not in the fixed part of the row). Five behaviours were each broken in turn and the test seen to fail.
- The existing suites `sessions`, `phone-layout`, `phone-zoom`, `terminal-workspace`, `terminal-lifecycle`,
  `terminal-clipboard`, `terminal-upload`, `calm-session` and `sessions-phone`: pass.
- Screenshots of both rows at 320, 390, 625 and 1000 px wide on an emulated touch screen were looked at, with one
  modifier on for the next key and one locked.

Not checked: a physical phone or tablet (touch is emulated and holds are mouse presses), Firefox, Safari.

## Agent sign-ins and plan limits (14 November 2026)

A machine's **Settings → Agents** gained a **Sign-ins** row with **Check sign-ins**, a sign-in line per agent the machine
can read, and that plan's limits when the account has them on. The Start dialog says when no sign-in was found, and
**Settings → Agents** gained the **Plan limits** switch.

Commands run in this container:

- `cd web && npm ci --no-audit --no-fund`, `npm run check`, `npm run build`.
- `npm run dev -- --host 127.0.0.1 --port 4174` and, with `REET_UI_URL` and `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH` set,
  `node tests/agent-accounts.e2e.mjs`: passes. Against fixtures it checks the sign-in lines with plan limits off, the
  hint that says where to turn them on, **Check sign-ins** replacing the answer; with limits on, each window as what is
  left with its reset, the low mark at 8%, a sign-in that needs renewing keeping the last figures and saying so, and a
  failed read with no figures; a machine that turned terminal access off keeping what was read, and a machine on an
  older reet not being asked at all; the Start dialog's hint for an agent with no sign-in and none for a signed-in one,
  without changing whether the dialog can start; and at 390 and 320 px in both themes that nothing is wider than the
  dialog, the page does not scroll sideways and the button is at least 44 px tall.
- `node tests/account.e2e.mjs`: passes, with three new cases (the switch starts clear and sends only its own setting, a
  refused save puts it back, a viewer cannot change it).
- The existing suites `control`, `launch`, `launch-base`, `launch-options`, `add-machine`, `machines-search` and
  `phone-dialogs` (machine settings and start agent, all six phone sizes): pass. `phone-dialogs` failed twice before
  two fixes described in the handoff.
- Screenshots of the machine dialog at 1280 px and of the Claude Code row at 390 px in the dark theme were looked at.

Not checked: a real controller and machine with a real signed-in agent, Firefox, Safari, a physical phone.

## A chat's usage line (14 November 2026)

The status line above a chat's message box now ends with what the agent reports using: **Context 55% left** with a
meter, or the chat's tokens when the agent never said how large its window is.

Commands run in this container:

- `cd web && npm ci --no-audit --no-fund`, `npm run check`, `npm run build`.
- `npm run dev -- --host 127.0.0.1 --port 4173` and, with `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH` pointing at the
  installed Chromium, `node tests/chat-usage.e2e.mjs`: passes. Against fixtures it checks that a quiet agent shows no
  figure, that the figure appears when a turn ends without a reload, that a failed read keeps the last figures, the low
  mark at 10%, tokens with no window and no meter, and at 1360, 390 and 320 px in both themes that the page does not
  scroll sideways, the figure stays inside the status line and nothing floats over it. The last check failed with the
  clearance for the floating Ask Gaffer circle removed.
- The existing suites `chat`, `chat-controls`, `chat-codex`, `chat-claude`, `chat-cline`, `chat-cline-source`,
  `chat-antigravity`, `chat-recovery`, `chat-previews`, `calm-session`, `gaffer-layout` and `session-workspace`: pass.
- Screenshots at 1360 px (light and dark) and 390 px (dark) were looked at.

Not checked: a real controller with a real agent reporting usage, Firefox, Safari, a physical phone.

## Moving a controller from the Backups page (13 November 2026)

**Admin → Backups** gained **Move this controller away** (fence, final copy
with its own password, download, the `set-server` command, lift) and the import
form became **Move a controller in** (the controller's address, and the
live-source tick only after the controller asks for it). A fenced controller
says so in a banner on Backups and in one line under the header elsewhere.

Commands run in this container:

- `cd web && npm ci --no-audit --no-fund`
- `cd web && npm run check`: 0 errors, 0 warnings; every unit test passes,
  `controllerMove.test.mjs` among them.
- `cd web && npm run build`
- `npx vite preview --port 4173 --strictPort` and, with
  `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH` pointing at the installed Chromium,
  `node tests/admin-backups.e2e.mjs`: passes. Against fixtures it walks fence
  (bad address refused beside the field, the dialog, cancel, confirm), the copy
  password rule, the run's body, **taken fenced**, the download link, a reload,
  and the lift; a copy the fence did not hold for; a controller with no
  `features`, one with `fence` alone, and an admin who is not the owner; the
  import's address, refusal, kept values and tick, and the multipart fields
  sent; the shell line for an admin and, after a refused write, for a member;
  and 390 and 320 px in both themes with no sideways scroll and 44 px targets.
- Two real controllers (`REET_AUTH=none`, empty data folders, built from this
  tree with the UI embedded) driven in Chromium: on the old one fence with an
  address, a skill add refused with the controller's 423 message and the shell
  line, the final copy with a password, the real download (a `.zip`), the copy
  listed as fenced and password-protected, then the lift at 320 px; on the new
  one an unfenced copy refused with the controller's own text and nothing
  staged, then the final copy staged with the address prefilled, and after a
  restart the new controller running on the imported database and not fenced.
  Each page was opened at 320 and 1280 px in light and dark and the captures
  were looked at.

Not run here: Firefox, Safari, physical devices, a controller in accounts mode
with a real second role (the admin and member cases are fixture-backed), and
`reet agent set-server` on a machine.

The four pictures below were retaken after the Backups page was split into sections, with the cards in its **Move**
section, against two controllers in accounts mode built from this branch.

![Move away, desktop light](images/ui/controller-move-away-1280-light.png)
![Move away, phone dark](images/ui/controller-move-away-320-dark.png)
![Move in, refused, phone light](images/ui/controller-move-in-refused-320-light.png)
![Move in, staged, desktop dark](images/ui/controller-move-in-staged-1280-dark.png)

## Session workspace: valuable facts first (8 November 2026)

The Overview no longer spends its first screen on the "Since your last visit"
block, tool tally or a calm notice. It leads with the status line, then
**Progress** and the **Pull request**, then **You asked** and the agent activity.
The removed return marker also deleted its `sessionStorage` writes. The Gaffer
floating circle no longer reserves an 88 px column beside the terminal workspace;
with the session panel open the panel header carries **Ask Gaffer** instead, so
the circle cannot sit on the panel's footer. The selected tab is saved in
`localStorage` (`reet.workspace.context-tab`), so opening another session keeps
**Changes**, **Files** or **GitHub** selected; `panelTab.test.mjs` covers the
saved value falling back to Overview when it is missing or unknown.

Commands run in this container:

- `cd web && npm ci --no-audit --no-fund`
- `cd web && npm run check` — 0 errors, 0 warnings; all unit tests pass.
- `cd web && npm run build`
- `npx vite preview` (port 4177 here; 4173 was taken) and, with
  `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH` pointing at the cached Chromium:
  - `node tests/session-workspace.e2e.mjs` — passes both themes and widths,
    including the revised stability block that now pins the fixed-height
    `.status-line`, checks **Ask Gaffer** is in the panel while the floating
    launcher is hidden, and keeps **GitHub** selected after switching sessions
    and after a reload.
  - `node tests/gaffer-layout.e2e.mjs` — passes all eight theme/width views.
  - `node tests/sessions.e2e.mjs` — passes.
  - `node tests/chat-controls.e2e.mjs`, `node tests/sessions-phone.e2e.mjs` — pass
    after the launcher was made to lift clear of composer and queue docks
    (`keepLauncherClear`) now that the reserved column is gone.

Not run here: Firefox, Safari, physical devices, and the Go-backed terminal
suite. Screenshots were not captured; the layout was exercised through the
browser contracts above.

## Gaffer panel header tools (7 November 2026)

The floating companion's desktop header now carries the reviewed reference tools
in one row. The mascot identity drags the panel from anywhere in its header
(arrow keys nudge, Shift jumps 40 px, double-click snaps back). **New
conversation** asks for confirmation before clearing this chat's saved messages,
shared context and goal, then returns focus to the composer; an empty chat keeps
it disabled. **Conversation history**, **Chat options**, **Full screen/Restore**
and **Close** keep their names and focus return. The preset row shows left/right
dock icons plus **Snap Gaffer back to its corner**, which also clears a temporary
native resize without changing the saved preset. Phones keep the modal sheet and
hide the preset row.

`web/tests/gaffer-widget-ux.e2e.mjs` passes twelve theme/width views, including a
landscape phone and 320 px, and adds a pointer drag, snap-back click,
double-click reset, keyboard movement and a fake-backed fresh-chat round trip
that deletes the saved chat and focuses the composer. The narrative geometry
contract (messages keep over 60% of the panel) still passes in
`web/tests/gaffer-chat.e2e.mjs`. Its fake-backed conversation now types with
Enter: an empty Enter does nothing and adds no line, Shift+Enter adds a line
without sending, and Enter sends and clears the box. A composing IME key never
sends; Ctrl/Cmd+Enter still sends and the button remains for touch. Captures
below are synthetic and were visually inspected.

![Gaffer header desktop light](images/ui/gaffer-header-1440-light.png)
![Gaffer header desktop dark](images/ui/gaffer-header-1440-dark.png)
![Gaffer header phone light](images/ui/gaffer-header-390-light.png)
![Gaffer header phone dark](images/ui/gaffer-header-390-dark.png)

## Gaffer offline integration (6 November 2026)

PR #626 exercises real HTTP, the production scheduler/store/provider transport,
authenticated private WebSocket and broker. Only the external provider and worker
are fake. The browser intercepts no API. Native/race and non-root Docker runtime
flows pass reviewed setup, scoped goals, browser-free queued delivery after actual
database reopen, approval waits without model calls, preserved resume budgets,
hard limits, user completion, queued-grant revocation and uncertain delivery
without replay. The final overview distinguishes reports from delivery evidence.

These inspected captures are synthetic: desktop light setup and retained overview,
plus phone dark overview from the container flow. The container runs the API test
harness in the production runtime base/user; it does not validate CLI packaging or
service installation. See the [acceptance contract](handoffs/gaffer-offline-acceptance.md).

![Reviewed session setup](images/ui/gaffer-session-setup-native.png)
![Native offline overview](images/ui/gaffer-offline-native.png)
![Docker offline overview](images/ui/gaffer-offline-docker.png)

## Gaffer floating companion and one-step setup (6 November 2026)

PR #625 uses one 56 px mascot launcher in the account's saved bottom corner.
The workspace viewport and page action docks reserve that space. Compact
(24 × 32 rem), Default (28 × 42 rem) and Expanded (46 × 52 rem) presets, saved
left/right placement, temporary desktop drag/resize, keyboard movement and modal
Full screen match the reference. Phones use a viewport-aware sheet. The warm
flat-capped mascot, welcome illustration and reply avatars honour reduced motion
and the user's animation setting. History remains in the header and model choice
at the composer; the narrative keeps the main area.

**Look after this session** opens one review for the selected provider/model,
recent session conversation including code/logs, worker messaging and the bounded
goal. The default 12 reviews / 24 hours stays visible; Change limits and detailed
permissions are optional. A single confirmed browser action commits access and
the goal together. Resume retains its existing budget/deadline.

The twelve-view widget matrix covers 1440, 800, 767, 390 and 320 px plus an
844 × 390 landscape phone in light/dark,
including presets, resetting temporary geometry, corner persistence, focus,
drafts and launcher clearance. Existing chat geometry requires over 60% narrative
space, including the supplied 800 × 1280 tablet shape. Landscape drawer geometry
now measures modal dialogs in the browser's top layer, without clipping them to
the terminal behind them; the save-dock check verifies its new clearance above
the stable launcher. Captures below were visually inspected with synthetic data.
The launcher steps aside while typing into a worker with the phone keyboard open,
then restores its saved corner. Wider workspaces and landscape terminals reserve width instead of rows. Theatre
checks use the available workspace width, keeping its reserved corner clear.
Final-head CI/review and the separate real-controller native/Docker acceptance
remain the delivery gates. No physical-phone or real-provider claim is made.

![Floating Gaffer desktop light](images/ui/gaffer-widget-1440-light.png)
![Floating Gaffer desktop dark](images/ui/gaffer-widget-1440-dark.png)
![Floating Gaffer phone light](images/ui/gaffer-widget-390-light.png)
![Floating Gaffer phone dark](images/ui/gaffer-widget-390-dark.png)

## The Factory page (10 November 2026)

`/factory` draws each outcome as pipelines: a rail of stages (done, in hand, to
come, waiting on you), the controller's line, Gaffer's report, and the numbers
(who is doing the stage, reviews, deadline, tokens, how merge is decided). Four
tiles lead the page. A new installation sees a three-step setup. Phones compress
the rail so all eight stages fit. `gaffer-factory.e2e.mjs` passes at 1440 px light
and dark and 390 px with no sideways scroll; `navigation` and `shell-fidelity`
pass with the fifth tab.

![Factory desktop light](images/ui/gaffer-factory-1440-light.png)
![Factory desktop dark](images/ui/gaffer-factory-1440-dark.png)

Decisions are clickable choices with the recommended one first, at the head of an outcome's card and in the
pipeline's session; the head also holds the You decide / Gaffer decides switch and what Gaffer decided
(`gaffer-factory.e2e.mjs`, `factory-decision.e2e.mjs`).

![Decisions at the head of an outcome](images/ui/gaffer-factory-decisions-1440-light.png)
![Decisions at the head of an outcome, phone](images/ui/gaffer-factory-decisions-390-light.png)
![A decision in the pipeline's session](images/ui/factory-decision-1440-light.png)
![A decision in the pipeline's session, phone dark](images/ui/factory-decision-390-dark.png)
![Factory phone](images/ui/gaffer-factory-390-light.png)

## Gaffer alignment and polish (10 November 2026)

One audit across the widget, the factory floor, the outcome dialog and Home, at
1440 px light and dark and 390 px. The floor is wider on desktop with a hero
action and headed sections; cards are compact with the full record under **Review
& evidence**; an empty general chat leads with **Give Gaffer an outcome**; Home's
Gaffer entry is a pill; the outcome dialog shows its steps and calm guidance.
`gaffer-floor`, `gaffer-outcome`, `gaffer-followed`, `home-followups`,
`session-end-gaffer`, `gaffer-widget-ux`, `gaffer-chat`, `gaffer-goal`, `home` and
`attention-contract` pass; no view scrolls sideways.

![Floor desktop light](images/ui/gaffer-floor-1440-light.png)
![Floor desktop dark](images/ui/gaffer-floor-1440-dark.png)
![Floor phone](images/ui/gaffer-floor-390-light.png)
![Widget and Home entries](images/ui/gaffer-floor-entry-1280-light.png)
![Outcome steps on a phone](images/ui/gaffer-outcome-objective-390-light.png)

## Gaffer factory floor (9 November 2026)

**Chat options → Factory floor** replaces the Followed sessions name. The same
job sheet now also lists running structured chats nobody asked Gaffer to look
after, under **Not looked after**, with checkboxes, **Select all** and **Look after
selected**. One review (**Look after these sessions**) names the sessions, the
default provider/model, what starting shares, one goal with **Use a prompt** and
one set of limits, then reports each session as Following or Not started.

`web/tests/gaffer-floor.e2e.mjs` passes at 1440 and 390 px in light/dark. It
checks that plain terminals, ended chats and already-followed sessions are not
offered, the filters, that ticking, opening and cancelling the review write
nothing, the per-session conversation and reviewed-setup requests, a partial
failure that leaves its session ticked, the saved starting point, a failed
session read and the ten-goal limit. `gaffer-followed`, `home-followups`,
`gaffer-goal`, `gaffer-widget-ux`, `session-end-gaffer` and `stage-follow` pass
unchanged apart from the dialog name. Captures use synthetic sessions only.

The 10 November usability pass puts the floor one click from general chat (header
link and welcome button) and from Home, replaces the separate session picker with
**Open** on each Not-followed row, and moves the counts into the filter chips.

**Give Gaffer an outcome** (10 November) is a three-step dialog from the floor:
the objective with project, agent and size; Gaffer's editable plan with the access
statement and limits; and per-session results. `web/tests/gaffer-outcome.e2e.mjs`
passes at 1440 px light and 390 px dark with no sideways scroll at each step.

Later the same day the start moved to the controller: after **Approve and start**
the dialog reads the outcome record ("Starting session 1 of 3…", **Close and let
it run**, **Stop starting sessions**) and the floor shows the record's planned
sessions. The objective gained **Choose a model**, the plan a plugin-trust tick for
OpenCode and Antigravity, and the floor **Pause all following** / **Stop all
goals**. `gaffer-outcome.e2e.mjs` and `gaffer-floor.e2e.mjs` cover these.
Since 26 December the Factory opens in place of these results, except as said [above](#a-factory-outcomes-start-26-december-2026).

![Outcome objective](images/ui/gaffer-outcome-objective-1440-light.png)
![Outcome results read from the controller](images/ui/gaffer-outcome-results-1440-light.png)
![Outcome plan review](images/ui/gaffer-outcome-plan-1440-light.png)

Each stage of a proposed pipeline carries its tier and the agent that tier means. A stage Gaffer rated off its
usual tier is marked with the reason and a button that puts it back (`gaffer-outcome.e2e.mjs`).

![Stage tiers with Gaffer's assessment](images/ui/gaffer-outcome-tiers-1440-light.png)
![Stage tiers, phone dark](images/ui/gaffer-outcome-tiers-390-dark.png)

A tier's backup, used when the first choice's plan is running low (`gaffer-outcome.e2e.mjs`); a stage that ran on
its backup says so on the pipeline's card (`gaffer-factory.e2e.mjs`).

![The crew with a backup and the threshold](images/ui/gaffer-outcome-backup-1440-light.png)
![The crew on a phone, dark](images/ui/gaffer-outcome-backup-390-dark.png)

A stage Gaffer split into parts, in the plan review (`gaffer-outcome.e2e.mjs`), and the account's crew in Gaffer
settings (`gaffer-factory.e2e.mjs`).

![A split stage's parts](images/ui/gaffer-outcome-parts-1440-light.png)
![A split stage's parts, phone dark](images/ui/gaffer-outcome-parts-390-dark.png)
![The crew in Gaffer settings](images/ui/gaffer-crew-settings-1280-light.png)
![Outcome grouped on the floor, phone dark](images/ui/gaffer-outcome-floor-390-dark.png)
![Factory floor entry from general chat and Home](images/ui/gaffer-floor-entry-1280-light.png)
![Factory floor desktop light](images/ui/gaffer-floor-1440-light.png)
![Factory floor review phone light](images/ui/gaffer-floor-review-390-light.png)

## Gaffer followed-session overview (6 November 2026)

**Chat options → Followed sessions** opens a secondary job sheet from general or
session chat. Decisions come first; All, Needs you, Following and Finished filters
keep saved goals readable. Cards separate the agreed goal, Gaffer's reported
progress, actual observation/review times, remaining review bounds and controller
handoff. Details expand the full retained report/instruction and usage. Archived
scopes offer history cleanup, with no unavailable worker control.

`web/tests/gaffer-followed.e2e.mjs` passes at 1440, 800, 390 and 320 px in light/dark.
It checks general-chat entry, decision filters, escaping, queued/handoff semantics,
archived availability, nested goal pause, stale-read retry, empty state, scoped
draft preservation and focus return even when a paused row leaves the filter.
The existing goal and chat browser regressions also pass. Opening/refreshing makes
no model or worker write. The four captures were visually inspected and contain
only synthetic sessions, goals and reports.

![Followed sessions desktop light](images/ui/gaffer-followed-1440-light.png)
![Followed sessions desktop dark](images/ui/gaffer-followed-1440-dark.png)
![Followed sessions phone light](images/ui/gaffer-followed-390-light.png)
![Followed sessions phone dark](images/ui/gaffer-followed-390-dark.png)

## Gaffer saved session goals (6 November 2026)

**Chat options → Look after this session** opens a secondary native dialog for an
explicit goal and budget. Defaults are 12 reviews over 24 hours. Existing goals
show their current state, used reviews, deadline, latest review, source event/time
and review finish time; the editor is collapsed behind **Edit goal or start a new
budget**. Normal chat keeps its narrative, compact model/context controls and the
current dock. Automatic turns say **Goal review**. Pausing is immediate; resuming,
replacing, stopping and marking complete use their stated confirmation paths.

`web/tests/gaffer-goal.e2e.mjs` passes at 1440, 800, 390 and 320 px in light/dark.
It checks reviewed setup eligibility, the selected defaults, UTF-8 bounds, goal storage
across close/reload, automatic review labels, escaped summaries, preserved budget
on resume, explicit confirmation, no direct worker writes, width and focus return.
The four captures below were visually inspected. The HTML-looking summary is an
escaping probe rendered as text. All API/model/worker evidence is synthetic; no
physical phone, real provider, live PR or deployment is claimed.

![Gaffer goal desktop light](images/ui/gaffer-goal-1440-light.png)
![Gaffer goal desktop dark](images/ui/gaffer-goal-1440-dark.png)
![Gaffer goal phone light](images/ui/gaffer-goal-390-light.png)
![Gaffer goal phone dark](images/ui/gaffer-goal-390-dark.png)


## Gaffer worker messages (6 November 2026)

**Chat options → Worker messages** keeps permission and receipts in a secondary
native dialog. The conversation remains the widget's main area. A grant starts
off; saving it sends no instruction. **Enable one worker message for next request**
adds a cancellable composer notice, consumed by that one request. The next normal
message returns to read-only chat. Replies show a collapsed instruction receipt;
accepted means worker acceptance rather than completed work.

`web/tests/gaffer-worker.e2e.mjs` passes at 1440, 800, 390 and 320 px in light/dark,
with touch pointers on smaller views. It checks default-off permission, saving the
fresh conversation revision, explicit per-request relay, no automatic instruction,
read-only subsequent chat, escaped instruction text, bounded dialog width,
separate interrupt confirmation, updated receipts, revocation, Escape and focus
return. Independent MCP/client and browser grants are also checked at desktop and
phone widths. The
existing chat, context and settings browser suites pass. Only synthetic worker
and provider data are used; there is no live model, PR or device claim.

The four captures below were visually inspected: touch-sized controls, wrapping
instruction text, readable light/dark colours and a scrollable phone dialog. The
HTML-looking receipt is an escaping probe rendered as text.

![Worker messages desktop light](images/ui/gaffer-worker-1440-light.png)
![Worker messages desktop dark](images/ui/gaffer-worker-1440-dark.png)
![Worker messages phone light](images/ui/gaffer-worker-390-light.png)
![Worker messages phone dark](images/ui/gaffer-worker-390-dark.png)

## Gaffer: give the conversation the room (5 November 2026)

The user's 800×1280 tablet screenshot showed scope, worker identity, inline model
settings and footer guidance consuming most of the widget. The header now has a
compact current-conversation title and a **Conversation history** button. The
bottom composer has one **Model** control and a compact Context state. Model
settings open in a separate dialog; **Chat options** holds secondary identity,
settings and removal. **Reply details** expands usage and context receipts.
Paragraphs, lists, inline/fenced code and safe links use the existing escaped
text parser. No HTML rendering or new dependency is introduced.

`web/tests/gaffer-chat.e2e.mjs` passes at 1440, 800, 560, 390 and 320 px in both
themes. Geometry assertions require over 60% of the normal panel for messages and
place the model control below them; opening its picker leaves that area unchanged.
The 800 px case uses a long session title/model and a touch pointer. Phone targets,
430 px short screens, Escape and model focus return are checked. History switches
preserve per-scope drafts; opening another session uses the existing workspace
selector, with ordinary workspace navigation/reopening from elsewhere. Cancelling
model edits restores the previous choice. Existing receipt/reconnect/cancel tests
still pass, and formatted model text is checked for escaped HTML/unsafe links.

Context-sharing and provider-settings browser suites pass. Web check/build and
Go vet pass; local full race verification retains only the same five terminal-host
environment failures (three missing-tmux and two process-group tests). Backend
packages pass. Final-head CI is recorded on PR #608. Captures below were visually
inspected; all provider/worker data are synthetic, with no physical-device or
paid-provider claim.

![Gaffer tablet, dark](images/ui/gaffer-chat-focused-tablet-dark.png)
![Gaffer tablet, light](images/ui/gaffer-chat-focused-tablet-light.png)
![Gaffer phone, dark](images/ui/gaffer-chat-focused-phone-dark.png)
![Gaffer phone, light](images/ui/gaffer-chat-focused-phone-light.png)


## Gaffer retained-context sharing (5 November 2026)

The shared **Context** dialog starts with sharing off, names the Gaffer destination,
and requires a preview before enabling selected categories. Provider maxima disable
unavailable categories. MCP connection and browser grants use their own scope
picker and do not inherit Gaffer sharing. Stop sharing needs no preview. This
slice makes no worker writes and does not start offline supervision.

`web/tests/gaffer-context.e2e.mjs` passes at 1440, 390 and 320 px in light/dark.
It checks default-off, preview gating, provider policy, revision refresh before
send, retained-context receipts, stop sharing, isolated MCP grants, escaped worker
text and no worker queue writes. The four captures below were visually inspected:
no horizontal overflow; the native modal scrolls on phone, keeps Close accessible
and supports Escape. Synthetic data and fake providers only; no physical phone,
real credentials or live PR checks were exercised.

![Context sharing desktop light](images/ui/gaffer-context-1440-light.png)
![Context sharing desktop dark](images/ui/gaffer-context-1440-dark.png)
![Context sharing phone light](images/ui/gaffer-context-390-light.png)
![Context sharing phone dark](images/ui/gaffer-context-390-dark.png)


## Gaffer floating companion chat (5 November 2026)

**Ask Gaffer** now opens a modeless desktop panel or a modal phone sheet, with the
existing cap-and-brew portrait, Yorkshire copy and light/dark tokens. General and
active-session conversations have separate messages/drafts. The panel names both
models, exposes live model discovery/overrides, streams replies, distinguishes
cancellation from closure, and shows partial/error/interrupted/usage states.
Saved-chat metadata supports cleanup even after the worker session is archived.
The UI explicitly limits this slice to typed companion messages; session context,
worker instructions and offline follow-up remain subsequent work.

- **Unit/type/build.** Receipt helpers cover account/scope keys, metadata-only
  storage, blocked/malformed storage, request IDs, UTF-8 limits, terminal-state
  monotonicity and stream identity. Web unit/type checks and production build
  pass; two existing unused-selector warnings remain.
- **Browser.** `web/tests/gaffer-chat.e2e.mjs` covers first send, partial/final
  streaming, close/reopen without another send, exact-receipt retry, lost reply
  acknowledgement/gateway failure across reload, preserving newer drafts during
  exact-receipt retry, provider/model override, cancellation, removal,
  archived-chat cleanup, separate drafts, late session-A responses after switching
  to B, worker-history exclusion, plain-terminal guidance, native EventSource,
  no-provider/access states, UTF-8 limits and Escape/focus return. It exercises
  1440, 390 and 320 px in both themes and a 390×430 short screen. The existing
  settings, session-workspace, navigation and phone-layout browser suites pass.
  The dedicated Gaffer workflow includes this suite; the terminal job is unchanged.
- **Seen.** Inspected the actual rendered panel and phone sheet with synthetic
  data: readable portrait/text, bounded panels, scrollable history, independent
  model labels and touch-sized actions. Captures:
  [desktop light](images/ui/gaffer-chat-1440-light.png),
  [desktop dark](images/ui/gaffer-chat-1440-dark.png),
  [phone light](images/ui/gaffer-chat-390-light.png),
  [phone dark](images/ui/gaffer-chat-390-dark.png).
- **Limits.** Chromium fixtures and a synthetic native SSE response do not prove
  a live LLM deployment or physical phone keyboard. Safari, Firefox, paid model
  calls and controller/Docker rollout were not exercised. No backend authority
  changed in this UI slice.

Follow-up: final-head browser CI found the launcher covering **Save draft** and
worker **Queue**. The launcher now measures the actual composer, work-update card and fixed save
dock, including their changing height, rather than using a fixed session offset.
The previously failing sync-vocabulary/live-controls flows pass, with geometry
assertions for the save dock and multi-line worker composer in desktop/phone and
both themes. The companion browser matrix and web check/build also pass. No
worker/provider authority or model interaction changed in this layout fix.
The complete phone run also found **Focus terminal** blocked. The terminal footer
and bottom extra-key row now supply clearance; the sideways top key row does not.
The launcher stays above the visual keyboard. Phone sessions (320/390 px, keyboard
open, and sideways), clipboard and uploads pass after this follow-up. Provider
settings now points to Ask Gaffer; live context and offline follow-up remain ahead.

## Gaffer AI provider settings (5 November 2026)

Account → Gaffer AI now has account-owned provider cards, default/pause/remove
controls, a shared-shell editor and an explicit connection test. The existing tea
portrait, warm palette and short Yorkshire copy carry Gaffer's personality through
setup. The page clearly identifies chat and session follow-up as forthcoming.

- **Go.** Fake HTTP backends exercise model discovery and connection tests. Tests
  cover ownership, browser-only writes, encrypted/address-bound keys, stale edits
  and replies, probe cancellation, request/concurrency limits and unreadable-key
  restore. No live credentials or paid provider calls are used.
- **Browser.** `web/tests/gaffer-settings.e2e.mjs` exercises create/edit/remove,
  search and model selection, discovery failure/manual entry, failed-save draft
  preservation, stale discovery, dependent context permissions, empty password on
  edit/reopen and a viewer's unavailable settings. It checks 1440, 390 and 320 px
  in both themes, page/dialog width and phone input height. It has its own CI job,
  leaving the terminal browser job's budget unchanged.
- **Seen.** Chromium screenshots with synthetic data were inspected at desktop
  and phone width: readable cards, wrapped addresses, visible defaults and paused
  state, a bounded scrolling editor and existing light/dark artwork. Images:
  [desktop light](images/ui/gaffer-settings-1440-light.png),
  [desktop dark](images/ui/gaffer-settings-1440-dark.png),
  [phone light](images/ui/gaffer-settings-390-light.png),
  [phone dark](images/ui/gaffer-settings-390-dark.png),
  [phone editor](images/ui/gaffer-provider-form-390-light.png) and
  [desktop editor](images/ui/gaffer-provider-form-1440-dark.png).
- **Limits.** Browser fixtures do not prove a live provider or network deployment.
  Physical phones, Safari, Firefox and subscription CLI backends were not tested.
  These settings do not yet start companion conversations or follow sessions.

## Session reference image preview (5 November 2026)

A home session card's reference-image badge now opens a polished preview on hover or keyboard focus instead of
the browser's plain title text. The preview is placed below the badge, flips above when the foot of the window is
near, and is clamped inside every viewport edge. Thumbnails load lazily from the draft detail read, are cached for
the visit, and keep their filenames. Clicking the badge opens the existing full-size lightbox; a coarse pointer
goes straight to it. Motion is removed when the person prefers reduced motion.

- **Unit.** `home/imagePreview.test.mjs` covers the below, flip-above, horizontal clamp and tall-card cases.
- **Browser.** `tests/session-board.e2e.mjs` checks hover and focus previews, both thumbnails, the placement
  against the badge and viewport, the full-size lightbox by click, and Escape closing each layer.
- **Seen.** The preview at 1440×1000 in the light theme: names read cleanly, the 14px floor holds and no page
  errors were logged. The dark theme, phone width and physical devices were not exercised, and no screenshots
  are kept in the repository.

## The Overview made compact at 14px (5 November 2026)

The 14px round had made the narrow Overview long. It is compact again, still at 14px. At the default 360 px panel the five
steps sit in one row (92 px; a state word may take two lines), the Next sentence and both its buttons fit 110 px with the
fix note's line, and the pull request card is a 178 px summary with a **Details** fold for the secondary facts and actions.
Before, at 360 px, these were 128, 176 and 427 px. A review fix round then made the card's summary row two lines below about
388 px of panel (it is 158 px from there), so the review word is never cut even beside two-digit check counts; gave a
terminal session's merged row the height of its two-row Next slot (it had been 38 px shorter, so merging moved the blocks
below at 340 to 392 px); moved a terminal's one-row buttons from about 386 to 393 px; and gave the fix note two lines under
about 338 px, where "Could not copy the message. Try again." had been cut. New checks for each were seen failing first: a
terminal merging at 340, 360 px and the phone, the review word with 12, 13 and 32 checks at five widths, and a failed copy's
note at 300 px; the cut check also covers the note, the review word and Copy link. The thresholds come from measured 14px words and are in the comments of
`StageTracker.svelte` and `PullCard.svelte`; the 300 px panel sets the steps three over two.

`session-workspace.e2e.mjs` now checks, in both themes at 300, 340, 360 and 520 px and the 375 px phone sheet: that the steps
are one row from 340 px up (three over two at 300), that the Next buttons share a row from 340 px, that no fixed word is cut
across or down with the fold closed and open, that the folded card keeps one height across ten pull request states, and that
the no pull request and GitHub not available placeholders are 76 px. The card test checks that the fold starts closed, opens
with the keyboard, reveals "not read on this machine" and "100+ threads", and stays open across a refresh and the Overview's
own GitHub poll; the 14px block opens the fold first. Against the components before this change, a check script with these
assertions failed 19 of 25 (one row, Plan at 340 px, the shared button row, the fold, the heights).

Run from `web/` against `npx vite preview --port 4173` (stopped afterwards), Chromium from `/opt/pw-browsers/chromium`:
`npm test` (834 tests, 0 failures), `npm run check` (0 errors, the 2 existing warnings), `npm run build`; browser, all
passing: `session-workspace`, `sessions`, `chat`, `chat-controls`, `chat-previews`, `sessions-phone`, `phone-layout`,
`phone-zoom`, `phone-dialogs` and `start-agent`. Not run: the axe audits (`REET_AXE_PATH` unset), the other browser files,
the Go tests (no Go file changed), Firefox, Safari and physical devices.

## The Overview at the 14px floor (5 November 2026)

(Superseded for the tracker and pull request card layout by "The Overview made compact at 14px" above: the one-step-per-row
list and the stacked Next slot described here are gone.)

After `main`'s change that keeps all web UI text at 14px or larger, the Overview's cards and the prompt dialog were
brought up to the same floor; quiet labels keep their colour and weight. At 14px five steps with their words do not fit
side by side in a panel under about 450 px, so there the tracker lists the steps one per row, and the Next button, the fix
button and its note stack beneath the sentence. Under about 380 px the pull request card puts its buttons one per row and
lets its chips and fact rows take a second line. The pull request placeholder is now 76 px, the height `main` gave the
changes card. Every slot still has one fixed height per width.

A new block in `session-workspace.e2e.mjs` walks every visible text node in the panel and the prompt dialog at 1600 px and
at 375 px with a coarse pointer (loaded, Last known, merged, the agent asking, the dialog, and a terminal's "Copied" note)
and fails on a computed size under 14px. Against the components before this change it failed with 77 elements. The
tracker stability block also now fails when a step label, state word, Next or fix button or card button is cut; with the
card's narrow rule removed it failed at 300 px on "Open pull request" and "Open failing check".

Run from `web/` against `npx vite preview --port 4173` (stopped afterwards), Chromium from `/opt/pw-browsers/chromium`:
`npm test` (833 tests, 0 failures), `npm run check` (0 errors, the 2 existing warnings), `npm run build`; browser, all
passing: `session-workspace`, `sessions`, `chat`, `chat-controls`, `chat-previews`, `sessions-phone`, `phone-layout`,
`phone-dialogs`, `phone-zoom` and `start-agent`. `GOTOOLCHAIN=auto go vet ./...` is clean and the `terminalproto`,
`terminalhost`, `store` and `api` packages pass. Not run: the axe audits (`REET_AXE_PATH` unset), the other browser files,
Firefox, Safari and physical devices.

## Session workspace: the Overview (5 November 2026)

The Overview now has a run clock, a prompt card and dialog, a five-step tracker with one Next line, a pull request
card, a Where card and a status dot on the GitHub tab; GitHub is read on one shared cadence that respects Live
updates. The contents and rules are in [Session workspace details](terminal-workspace.md#session-workspace-details).

Commands run on the final tree, from `web/` unless stated, with `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH=/opt/pw-browsers/chromium`
and `npm run build` followed by `npx vite preview --port 4173` (stopped afterwards):

- `npm test`: 66 suites, 828 tests, 0 failures. `npm run check`: 392 files, 0 errors, 2 warnings (unused CSS
  selectors in `LaunchBar.svelte` and `SessionHoverCard.svelte`, not touched here). `npm run build`: succeeds.
- `GOTOOLCHAIN=auto go vet ./...`: clean. `GOTOOLCHAIN=auto go test ./internal/terminalproto/ ./internal/terminalhost/
  ./internal/store/ ./internal/api/ -count=1`: all four packages pass.
- Browser, all passing: `session-workspace`, `sessions`, `chat`, `chat-controls`, `chat-previews`, `chat-recovery`,
  `chat-claude`, `sessions-phone`, `phone-layout`, `phone-dialogs` (259 s), `phone-zoom`, `terminal-clipboard`.
  `session-board` needs the Vite dev server on port 5173, so it was run once against `npx vite --port 5173`
  (stopped afterwards) and passes.
- **Not passing here.** `terminal.e2e.mjs` refuses to start without the Go terminal fixture. Run through it
  (`REET_BROWSER_TESTS=1 go test ./internal/api -run TestTerminalPrivateLifecyclePreservesActualShell`) it fails in this
  container at `.xterm-accessibility-tree` not containing `💥 __split_utf8__`, the same failure the entry below records on
  the original code; it was not re-run on the original code for this change, and the later stages were not reached.
- Not run: the other browser files that do not open a session screen or the panel, Firefox, Safari and physical
  devices. No screenshots were captured.

Layout stability. The Overview's existing check moved the headline, notice, activity and pull request state one at a time
at 1600 and 375 px. A new block in `session-workspace.e2e.mjs` now changes all of them in one run (a long task title, a
long agent update, a permission request, a chat error, then conflicts with a long base branch, failing checks with long
names, a merged pull request, a machine that cannot read the extra fields, and no pull request) and, after each change,
compares the top of the run line, notice, activity, latest update, prompt card, tracker, pull request card, changes card,
Where card and details fold with where they started. It runs in both themes at panel widths 300, 340 and 520 px and in the
phone sheet at 340 px, and also fails on a slot that scrolls sideways or a page that does. In the phone sheet it checks that
the pointer is coarse and that every button and link in the prompt, tracker, pull request and Where cards, and the
notice button, is at least 43 px tall. It passed first time; no shift was found in the new components. The
`.latest-text` height and the notice height were each removed to see it fail: both runs stopped in the older stability
block first (`1600px: sections moved after a long agent update` and `... after the agent asks permission`), so that
the new block catches them is not shown by those runs. The same pass tightened the Branch assertion in `sessions.e2e.mjs`
from `toContainText` back to `toHaveText` on the monospace branch element, for both the recorded branch and `Not recorded`.

Final review fix wave (commit `72a41c36`), on that tree with the same set-up: `npm test` 833 tests, 0 failures; `npm run
check` 0 errors and the same 2 warnings; `npm run build` succeeds; browser, all passing: `session-workspace`, `sessions`,
`chat`, `chat-controls`, `chat-previews`, `sessions-phone`, `phone-layout`, `phone-dialogs` (255 s) and `phone-zoom`. The
axe audits in `session-workspace.e2e.mjs` were not run, because `REET_AXE_PATH` is unset and axe-core is not installed. Seen
failing against a build without the fix: the prompt dialog closing on a session-list refresh (1600 and 375 px), the
`githubStale` unit tests and both Last known browser cases, the phone sheet staying over a filled composer, the missing
Copy pull request link, `aria-current` on the first attention step, `runLine` with no real start time, and the Plan label
at a 300 px panel (the label did not actually truncate in this Chromium, so the test asserts the short word). The check that
every stability baseline found its blocks is a guard and was not shown failing.

Seen failing with the rule removed, from the task reports (only what they record):

- Run clock: `runClock.test.mjs` and the pull request verdict tests were first run before their modules existed
  (`ENOENT`); the verdict tests are characterisation tests of the moved text, so they were not made to fail by a rule.
- Stage rules: disabling the empty-checks guard fails `stage table: Checks unknown: none reported` and the named
  no-checks case. After a review round four tests failed before the change (the no-review Ready line, truncated
  threads, unread reason and the replaced Next case) and 55 pass after.
- Prompt dialog: without the key handling, `panelKey` closed the sheet on Escape (`expect(panel).toBeVisible() ... element(s)
  not found`). In `promptLoader.test.mjs`, removing the abort check fails tests 3, 4, 7 and 8, removing the id comparison
  fails 1 and 2, and removing the per-call abort fails 7 and 8. A mutation of the in-component abort, id comparison and
  reset still passed the browser check, because the session screen remounts per session; the guards are defence in depth.
- Pull request card: the merged row's height without its fix-row margin fails `merging moved the blocks below`; removing the
  in-flight and cadence guards fails `the panel and the navigation share the first read` (Expected 1, Received 2).
- GitHub read cadence: removing the `auto` clause fails `Live updates off is never due...`; replacing the stored-age clause
  fails `a warm store within the cadence is not read again...`; making `hasStored` local-only fails `opening a session whose
  pull request was read moments ago makes no extra read` (Expected 2, Received 3). Before that extraction, removing the Live
  updates guard in `backgroundGitHub()` alone did not fail a test, and the mount-effect path cannot be exercised end to end
  (Live updates is on at mount).
- Fix shortcut: the composer test failed first on `expect(.composer-input).toHaveValue(MESSAGE)` (received an empty
  string); before the second round, `fixDelivery.test.mjs` had two failing tests and the e2e failed `two clicks: the message
  is there once` (the message doubled). The nothing-is-sent check asserts only GET requests are made.
- Not mutation-tested rule by rule, as Task 7's report says: the fix message wording and cleaning rules.

## Automatic session names (5 November 2026)

A session started without a title is named from what its prompt asks for, or from its agent and folder; the
plain-terminal dialog's **New session name** is now optional, with the name it would get as its placeholder and a
one-line hint that follows the folder. The rules and their cases are in
[Launch requests](terminal-launch.md#session-titles).

- **Unit.** `agentLaunch.test.mjs` and `launchBar.test.mjs` read the controller's own cases
  (`internal/terminalproto/testdata/autotitle.json`, 38 prompt and 14 whole-title cases) and agree on every one.
  The new tests failed against a stub first (`expected 'Terminal'`, `actual ''`). The whole web unit suite passes
  and `svelte-check` reports no errors; its one warning, an unused selector in `SessionHoverCard.svelte`, was
  already there.
- **Browser, red then green.** With the two Svelte files put back to their old state and the updated
  expectations in place, `home`, `start-agent` and `terminal-organisation` failed on `Expected "Terminal"` /
  `Received "Shell"` and `terminal-start` on the name field (`Expected ""`, `Received "Shell"`). With the new
  code all four pass. `terminal-start` gained the folder case: the field is empty, its placeholder and hint read
  `Terminal · project with spaces`, and New terminal is enabled without typing a name.
- **Whole e2e set.** All 82 files ran against `vite preview` in Chromium. 78 passed first time. `chat` failed
  once under load (the hosted-skill Approve button detached) and passes in isolation, twice on the original code
  and twice on this change. `launch` hit my own 180-second limit while the machine was busy and passes in 37
  seconds on both. `phone-dialogs` takes 244 seconds on both, so it also outran that limit. `terminal` needs the
  Go terminal fixture and cannot run on its own.
- **Real controller, tmux and browser.** `REET_BROWSER_TESTS=1 go test ./internal/api` passes the launch,
  worktree and browse/branches tests. `TestTerminalPrivateLifecyclePreservesActualShell` fails in this container
  on `.xterm-accessibility-tree` not containing the emoji line `💥 __split_utf8__`, on the original code as well
  as on this change, so the later stages of `terminal.e2e.mjs` were not reached in either run.
- **Seen.** The real dialog at 1360×900 and 390×844 in the light theme: the hint wraps cleanly on the phone, the
  page does not scroll sideways and no page errors were logged. The dark theme, Firefox, Safari and physical
  devices were not exercised, and no screenshots are kept in the repository.

## Gaffer: transparent artwork and smoother state changes

The approved Grid/Phosphor drawings now render as transparent ink in the app's actual palette:
pale in dark mode and dark in light mode, including the system theme and live theme changes. An SVG
filter extracts the luminous drawing and discards its baked black screen; the original WebP assets
remain unchanged. There is no added dependency or runtime image request to a provider.

State changes keep the same avatar wrapper and blend over 220 ms. Interrupted blends preserve the
current opacity, retain at most four layers and remove outgoing layers when the transition finishes.
The work card keeps the Phosphor bust and the same button size when work finishes, and the gesture
framing now matches its resting head size. Errors and requests for input remain immediate. Pause,
the account preference, reduced motion and hidden tabs remove blends and stop decorative motion.
The six performances, click replies, bounded queue and retained handovers remain available.

Checked with `npm run check`, `npm run build`, and all five Gaffer browser suites: artwork, theme,
return, interaction and progress. The new theme suite samples the rendered SVG pixels for transparency
and matching ink across all six performances in both themes, checks live/system theme changes,
interrupted fades, stable wrappers, layer bounds and cleanup, immediate errors, motion controls, and
consistent work-card dimensions at desktop and phone widths. The progress suite retains its
320/390/768 px theme matrix. Against unchanged main in an isolated worktree, the new transparency
test fails with opaque background alpha 255 where transparent alpha 0 is required. Chromium was
exercised; physical devices, Firefox and Safari were not.

From `web/`, `node tests/gaffer-capture.mjs` reproduces these screenshots and, with FFmpeg installed,
recordings of the actual components:

- [Live state transitions, dark and light side by side](images/ui/gaffer-theme-transitions.gif)
- [Six performances](images/ui/gaffer-theme-animation.gif)
- [Artwork and state review](images/ui/gaffer-theme-review.png)
- [Desktop dark](images/ui/gaffer-theme-desktop-dark.png) / [desktop light](images/ui/gaffer-theme-desktop-light.png)
- [Phone dark](images/ui/gaffer-theme-phone-dark.png) / [phone light](images/ui/gaffer-theme-phone-light.png)

## Gaffer: more Yorkshire, more eyebrow

The follow-up to the selected Grid/Phosphor artwork adds biscuit inspection, a palms-up shrug and a
deadpan double take alongside the cap-tip, reading and tea-sip strips. Performances last 3.8–5.6 seconds,
with an anticipation beat, a held expression, gentle continuous body movement and a still final frame.
The production welcome lifetime and gesture cleanup use those same durations. Each performance gets
time to finish and settle before the next one starts; ambient gestures retain long, irregular rests.

Deliberate nudges now count as a short run. The first gets a greeting, later nudges get more eyebrow and
different Yorkshire patter, and a quiet spell resets the teasing. Accidental double clicks are ignored.
The quip replies immediately; only the latest pending gesture waits, so repeated clicks cannot build
an animation backlog or restart the current performance. Clicking during the return-to-session tea
scene also lets the sip finish. Phase changes, errors, approvals, pause, hidden tabs and unmount cancel
stale queued reactions. A poke is decoration and never sends a command or approval to the agent.

Explicit click replies use polite live announcements, which switch off after the reply expires.
Finished sessions show the reply alongside the retained handover. Reduced motion and the account
preference keep the quips available with still artwork. New art is packaged locally as lossless WebP;
no dependency or runtime provider call is added.

Checked with `npm run check`, `npm run build`, and the artwork, return, interaction and progress browser
suites. The interaction suite covers the real work card: keyboard/touch, immediate quips, a bounded
reply queue, uninterrupted gestures, quiet-spell reset, status priority, no agent actions, the retained
handover, and 390 px in both themes with reduced motion. The existing progress suite retains its
320/390/768 px theme matrix. Source-frame checks cover all six strips and their resting poses.

Original captures of the variety implementation, before the transparent theme treatment above:

- [Six longer performances](images/ui/gaffer-variety-animation.gif)
- [Nine-state review](images/ui/gaffer-variety-review.png)
- [Desktop dark](images/ui/gaffer-variety-desktop-dark.png) / [desktop light](images/ui/gaffer-variety-desktop-light.png)
- [Phone dark](images/ui/gaffer-variety-phone-dark.png) / [phone light](images/ui/gaffer-variety-phone-light.png)

Chromium was exercised. Physical devices, Firefox and Safari were not.

## Gaffer: selected Grid and Phosphor artwork

The owner selected the pale tiled flat cap, grid-filled face, dashed white silhouette and soft CRT glow,
plus the Ey up, On the job and Strategic brew gestures. Those approved drawings now replace the colour
portrait in the real `GafferAvatar` component. Compact stopped cards use the Grid portrait; active cards
use the Phosphor bust, with the approved four-frame strips for cap-tips, reading and tea sips. The dark
screen belongs to the illustration and remains legible in both app themes. Source art is locally packaged
as lossless WebP; there is no image service or provider request at runtime.

Gestures play once and return to the first frame. The work card still schedules long rests, pauses on
hidden tabs, honours the account animation preference, local pause and reduced motion. Snags and
requests for input override decorative greetings and tea breaks. Clicking a working Gaffer now plays
the selected cap-tip; pause continues to leave quotes, observed time, approvals and summaries live.

Validation:

- `node tests/gaffer-artwork.e2e.mjs`: both original portraits decode; all three source rows and all four
  frames are selected correctly, the one-shot returns to rest, pause/account preference/reduced motion
  stop CSS motion, and error/approval states override intentionally conflicting decorations.
- `node tests/gaffer-progress.e2e.mjs`: the existing work-card matrix passes, including summaries,
  reconnection/replay, keyboard controls, return reactions and 320/390/768 px in both themes.
- `node tests/gaffer-return.e2e.mjs`: returning to an active session preserves the tea scene through
  its last frame and rest before the startled reaction. Errors, approvals and pause still cancel
  the pending welcome. This regression failed against the original 900 ms welcome timer; playback
  and the welcome lifetime now share the same duration constant.
- `npm run check`: web unit tests and Svelte/TypeScript diagnostics pass. Refreshing `origin/main`
  resolved the initial theme-test git-output buffer error caused by the stale local base reference.
- `npm run build`: production build passes. This UI-only change does not modify the Go runtime.

Original captures of the selected-art implementation:

- [Selected artwork and states](images/ui/gaffer-phosphor-review.png)
- [Desktop dark](images/ui/gaffer-phosphor-desktop-dark.png) / [desktop light](images/ui/gaffer-phosphor-desktop-light.png)
- [Phone dark](images/ui/gaffer-phosphor-phone-dark.png) / [phone light](images/ui/gaffer-phosphor-phone-light.png)

Reviewed in Chromium. Physical devices, Firefox and Safari were not exercised.

## Account card headline (3 November 2026)

The card on the sign-in, sign-up and first-run setup pages now says "Your whole AI setup. Ready to control." The
`authfit` section of `first-run.e2e.mjs` holds the words and failed against the old card ("On every machine.") before the
change. Checked in Chromium against `vite preview` at 1280 and 390 px: the line break is kept, the headline fits and
nothing scrolls sideways on the three pages. The dark scheme was not confirmed visually: the screenshot helper rendered
the light palette at 390 px, so that colour pairing is unchanged and unchecked here.

## Landing page: the control room (3 November 2026)

The signed-out page now leads with what reet.sh is for. Checked in Chromium against a production build with the
auth endpoint faked, at 1280, 820, 390 and 320 px in light and dark, with nothing scrolling sideways at any of them.

- The hero diagram shows a controller, three machines in sync and an empty `fresh-vps` that is enrolled, filled
  and brought into sync, above the product's own `enrollCommands` lines. Below 600 px a second drawing stacks the
  machines above and below the controller, so the words stay at 11 px or more instead of shrinking with the picture.
- `public-workspace.e2e.mjs` gained checks that failed on the old page: the new h1 and lede, the copy chip, the four
  tiles and their captions, the new steps, the slider (labelled, keyboard-driven, `data-position`, clipped overlay),
  the OpenCode sentence, no word of orchestration, text at 11 px or more in the diagram, tiles and slider, and every
  word fitting inside its machine box while the machine fills. A reduced-motion run at 1440, 390 and 320 px shows
  the final state at once (no running wire, no progress bar, no Replay button); a motion run passes through
  waiting, restoring and in sync, and Replay starts again.
- `first-run.e2e.mjs` holds the crawler copy (new h1, lede and the new section) and `web/embed_test.go` the served page.

Not run: a physical phone, Safari, Firefox, a screen reader, the axe scan.

## Session workspace: the Overview holds still while the agent works

Reproduced in Chromium at 1600x1000 with a synthetic chat stream: across seven task updates (a short task, a title
long enough to wrap to four lines, a first and then a long agent update, three tools at once, a failure) the top of
**Workspace changes** moved from 494 px to 1037 px, because the headline wrapped (24 → 96 px) and the In progress,
Latest agent update and failure blocks appeared and grew above it.

After: the headline is one line (ellipsis, full text on hover), and the notice (request waiting, chat error, return
summary or a calm line), In progress, failures and Latest agent update are slots of fixed height. The same seven
updates leave **Workspace changes** at 854 px every time. The cost is that the idle Overview is about 360 px taller
than before, so on a short window Where it's working is reached by scrolling the panel.

Validation on the updated source:

- `session-workspace.e2e.mjs` gained two checks that failed before the fix: ten task updates (long title, long agent
  update, three tools, a failure, a permission request and its answer, a chat error, work resuming) at 1600 and 375 px
  leave Workspace changes, Where it's working and the details toggle where they were; and the first status read
  (held, then released) does not move Where it's working. It caught one bug in the first fix, a 12 px shift on touch
  where the failure toggle is 44 px tall.
- `sessions` and `terminal-workspace` browser suites pass. `npm run check`: all unit suites, svelte-check 0 errors
  and 0 warnings.
- Close-ups in dark at 1600 and 375 px: idle, busy with a long title and update, and a request waiting (two-line
  message and Review button).

Not run: the axe scan (axe-core is not installed here), `terminal.e2e.mjs` (needs the Go terminal fixture), light
theme close-ups, a physical phone, Safari, Firefox or a screen reader.

## Chat history recovery (3 November 2026)

(Superseded for lost and crashed chats on machines with `chat-reattach-v1`, which reconnect in place; this is the older-connector and ended-chat path.)

The ended-chat notice offers **Continue with history** for OpenCode conversations with a saved native id and a machine
that advertises history support. Losing a process no longer claims the native history could not be restored. The notice
explains that recovery opens a new session and an interrupted reply needs a new prompt.

`web/tests/chat-recovery.e2e.mjs` passes against the production build: lost, exited and ended states; exact conversation,
folder and model; no automatic opening prompt; uncertain-reply retry with the same operation id; reload refusal leaving
the old row and both choices visible; missing ids, unsupported agents/history and offline machines. Layout checks cover
1360 px light/dark, 390 px dark and 320 px light. The existing OpenCode chat browser contract also passes with both legacy
capabilities and explicit descriptors, alongside the Claude and Codex browser contracts.

Captures: [desktop, light](images/ui/chat-recovery-desktop.png) and [phone, dark](images/ui/chat-recovery-phone.png).
These use synthetic API responses. Connector tests separately cover the retained native id after failed restore, replacement
of the failed row's restart record and refusal of concurrent loads. They do not establish recovery of any production chat
or restoration of a running reply after the connector process dies.

## Loading: compressed assets, progress bar and skeletons

Filmed with Playwright on a throttled connection (1.6 Mbit/s down, 150 ms latency) against a built binary
with one owner account: before, the first paint of every route waited about five seconds for the
uncompressed bundle; after, every route paints within 400 ms and the machines page shows two card
skeletons inside the inventory frame until `/api/v2/sync` answers.

Validation on the updated source:

- `go test ./web/`: compressed and immutably cached `/assets/*.js` and `.css`, the plain body for a client
  that sends `gzip;q=0`, fonts neither compressed nor immutable, `index.html` compressed and `no-cache`.
- `npm run check`: all unit suites pass, including the new `inflight.test.mjs`; svelte-check 0 errors, 0 warnings.
- `npm run build`: pass. The main chunk is 383 KB over the wire with gzip.
- Browser suites against `vite preview`: `first-run`, `first-skills` (the shelf skeleton is the shared
  component, three `data-skeleton` cards), `navigation`, `home`, `empty-states`, `first-machine`.
- Close-ups at 2x in dark: the progress bar along the top edge, and a busy sign-in button with its ring.

No physical phone, Safari, Firefox or screen reader was tested.

# UI verification — 21 October 2026

## UX follow-up: board and connection flow

The first review implementation builds on `216b3aa` (merged PR #27). It adds an optional, browser-persisted Board/List switch; desktop board columns follow On the shelf → To test → In use and stack below 900px. Stage buttons retain keyboard/touch operation and focus after moving a card. Board cards group History, metadata refresh and removal under More; Escape closes that disclosure and returns focus. Stage changes update shelf flags, not installed files. The existing list layout remains the default.

List settings now clone the saved audience into an independent draft and discard it on Cancel, closing Settings, or switching to People. Publishing an existing non-public list opens a confirmation with the actual description, skills and shared notes before a write. JSON is labelled as a personal shelf backup, with its exclusions described beside the export control and in the README.

Account creates named tokens inside Connect a machine, includes the fresh token in a copyable connection command, and acknowledges a complete recent scan for the chosen machine name. Tokens remain in memory only and disappear on reload. Token revocation requires confirmation. First-run shelf guidance and advanced tools are simplified. Shell installation now prints a safely quoted PATH command and the next steps for connecting or hosting; binary help describes the two journeys and server environment settings.

Validation on the updated source:

- `npm run check`: four machine tests pass; zero Svelte errors or warnings.
- `npm run build`: pass.
- `go test ./...`: all packages pass. Installer fixtures also ran uncached; a copied PATH command resolves the correct binary with spaces, an apostrophe and shell substitution characters in its path.
- 48 browser layout checks: first shelf, List, Board, publication confirmation, account connection, and viewer account × light/dark × 320/375/768/1440px. No document overflow.
- 24 axe scans across those states at 375/1440px: no reported WCAG 2/2.1/2.2 A/AA rule violations.
- Ten additional interactions pass: token creation/copy without local storage, complete-scan acknowledgement, token disappearance/revocation, draft cancellation including nested collaborators, publication preview/Escape, explicit publication, persisted board and keyboard stage moves, More-menu Escape/focus, empty search recovery, and accurate backup coverage. No browser runtime errors.

Browser tests used isolated SQLite fixtures and local Chromium with reduced motion. No production instance, native service installation or deployment was changed. Physical touch, screen readers, Safari/Firefox and native macOS lifecycle behaviour remain outside these checks. Consolidating Sharing & access, team administration, and the mobile navigation are subsequent review work.

This records the initial concepts and shared foundation. The selected production design and its follow-up checks are described below and in the feature docs.

## Collapsible skill cards

Shelf cards in both List and Board now start collapsed. Their overview keeps the skill name and source link, explicit stage, available install counts/weekly trend, deduplicated machine count, tag/list counts and a personal-note indicator. Long names are limited to two lines and long sources are ellipsised in the collapsed view; expanding reveals their full text. Stage moves, Like, Copy install and Copy prompt remain available while collapsed, subject to the account's write permissions. Source links open the original repository/site in a new tab; local-only skills show Unlinked source until linked. Detailed descriptions, tag editors, machine/list chips, history and notes are only rendered when expanded. These detailed actions replace the initial board's More menu. Desktop List cards use a denser two-column row for the overview and actions.

Per-skill expansion is held by the shelf during the current visit, so it survives card moves, filters and switching layouts. An explicit Expand all / Collapse all control operates on the visible shelf. Folding a note editor retains its unsaved draft until reopened on the same card. Native disclosure buttons expose expanded state and reference stable detail containers. Contextual copy-button labels also retain the visible Copied text after activation for speech-input compatibility.

Environment badges remain visible in both card states. They aggregate agent inventories per machine: green Installed means at least one complete, recent agent scan includes the skill; amber Missing requires all reported agent scans to be complete and recent with no occurrence. Neutral Not confirmed covers stale, partial or heartbeat-only inventories. Recent uses the same 14-day window as machine comparison. Status text accompanies the colour, and report freshness updates every minute while the page is open. The shelf indexes each machine's confirmed skill IDs once and shares that index across cards.

## Backup/profile integration (PR #28)

Integrated main through `2676376` (PR #29 destination testing/storage controls), preserving the sealed personal/instance backup service and new Account sections. List/Board and default card expansion now persist in the existing account profile. The toolbar saves layout changes; individual and bulk expansion overrides last for the visit. Read-only users may change display preferences, while name changes and backup writes remain restricted. Migration preserves existing profile preferences and defaults existing users to List with collapsed cards.

Tools links to Account and Admin backups instead of recommending manual database copies. Personal restore wording describes its merge behaviour: matching saved flags, notes and tags are replaced, later-added skills remain, and lists/teams/account settings are excluded. Local-copy and destination removal use keyboard-accessible confirmation dialogs. Backup tables expose labelled, focusable horizontal scrolling regions.

Validation covers profile migration/reopen persistence and invalid layouts, defaults across browser contexts, temporary expansion overrides, toolbar persistence, personal backup creation/verification/download/restore/deletion, instance creation/verification, and viewer preference isolation/write restrictions. Backup pages are checked at 375/1440px with axe. S3 tests use the project's test fixture; no real off-site destination or production restore was exercised.

## Scope and method

The requested Web Design Builder skill was run and its complete output read. Playwright MCP is unavailable, so its MCP-specific phase was skipped. Separate local Playwright tests drove the installed Chromium browser, and axe-core checked rendered pages against its WCAG 2 A/AA and WCAG 2.1 A/AA rules.

The real app was tested against Go servers using isolated SQLite databases under the temporary work directory. Test accounts, invitations, API tokens, skills, lists, and settings were created only in those databases. No existing instance or data was changed. Browser tooling was installed outside the app; the app package manifest and lockfile are unchanged.

## Results

| Check | Result |
| --- | --- |
| `npm run check` | Pass; zero errors and zero warnings |
| `npm run build` | Pass |
| `go vet ./...` | Pass |
| `go test -race ./...` | Pass; all Go packages |
| `git diff --check` | Pass |
| Concept layout matrix | 342 passes: 19 views × 3 directions × 2 themes × 3 widths |
| Concept axe scans | 114 scans; no reported violations: 19 views × 3 directions × 2 themes at desktop width |
| Real app layout and axe matrix | 114 passes: 19 rendered states × 2 themes × 3 widths; no document overflow or reported violations |
| Browser runtime errors | None in completed concept and app runs |

Widths were 375, 768, and 1440 CSS pixels. Desktop captures used a 1000-pixel viewport height; phone captures used 812 pixels. Reduced motion was enabled for the main runs. Wide tables scroll within their labelled regions.

The 19 app states were account sign-in, token sign-in, owner setup with bootstrap, first-run token shelf, populated shelf, tools expanded, tag management dialog, account, shared list, list people, list settings, confirmation dialog, admin with users/rollup/settings, public list, unavailable public link, invitation acceptance, expired invitation, bookmarklet success, and bookmarklet error. Owner setup without bootstrap and a first-run account shelf also passed in the initial integration run.

## Interaction evidence

The explorer passed password mismatch handling, password visibility, sample sign-in navigation, search, likes, notes, removal confirmation, Escape to close the dialog, undo, state switching, and keyboard tab navigation. Phones use a labelled screen selector.

Real server-backed checks passed:

- Owner setup rejects mismatched passwords and creates a session after valid input.
- Show/hide password preserves the bound value.
- Shelf search changes server-backed results.
- Restore from JSON opens the file chooser from a focused button using Enter.
- A personal token is shown once; reloading removes its secret from the page.
- A public list excludes member identity.
- An invitation creates the intended account; a member cannot open admin.
- Failed account sign-in is announced; valid credentials open the shelf.
- Legacy token sign-in rejects a wrong token and accepts the temporary valid token.
- A configured bootstrap credential remains required for owner setup.

## Issues corrected

- Orange selection text measured 4.36:1. It now uses ink with the brand tint.
- Adoption badges measured 4.49:1. The success colour was darkened.
- Public-list primary button text was overridden by a generic action rule. Primary buttons now retain their foreground colour.
- A hidden username input inherited full width and caused token sign-in overflow. The width rule now applies only to visible inputs.
- Admin role selects now have accessible names identifying their user.
- Restore now uses a keyboard-operable button to activate its file input.

Screenshots in `docs/images/ui/` show the final concepts and implemented form. The explorer is `web/concepts/controller.html`.

## Limits

Automated axe results are not a WCAG certification. Screen-reader behaviour, physical touch interaction, high zoom, long translated content, Safari, and Firefox still need manual validation. Checks exercised representative data and roles, not every permission combination or every control on every page. Explorer failure states demonstrate designs rather than real network recovery.

The explorer has no external asset dependencies. The production build emits roughly 62.4 kB of CSS and 177.1 kB of JavaScript (10.5 kB and 54.5 kB gzip). These are build sizes, not measured load times. The explorer is outside the production entry graph.

No deployment was performed. The three directions remain concepts; the app contains the shared Library foundation and improvements (the design notes were removed in the docs tidy-up; see git history).

## Screenshot follow-up: navigation, density and reports

Built on main `8351479` after PR #30, then integrated `4b5a6ff` (PR #31 backup compression/password support) before opening the follow-up PR. The navbar has Account/Admin dropdowns on desktop and a nested Menu on phone/tablet widths, with native links, Escape/focus return and outside dismissal. Each section has its own refreshable URL and section menu:

- Admin: `/admin/overview`, `/admin/environments`, `/admin/users`, `/admin/team`, `/admin/backups`, `/admin/settings`, `/admin/activity`.
- Account: `/account/profile`, `/account/security`, `/account/sessions`, `/account/machines`, `/account/sync`, `/account/tokens`, `/account/backups`, `/account/activity`.

Old Account/Admin hash links resolve to their equivalent page. The old Connect a machine link opens setup on Machines. Navigation uses normal links so Back/Forward and open-in-new-tab work; profile edits and fresh tokens belong to the page and are discarded on navigation. Tokens have a standalone creation/copy/revocation page; setup can also create a token inline. Machine inventory, comparison/reference controls and token lists no longer share one long page. User/rollup data is fetched on the appropriate Admin page.

The shelf puts advanced filters/lists behind a disclosure, removes redundant heading counts/help, uses a compact capture row and stops pinning a tall toolbar on smaller screens. Empty Board stages are hidden below 900px, with their zero counts retained in the stage controls. Collapsed cards prioritise Installed/Missing before unknown reports and show up to three environment badges; +N more expands the card. Copy install, Copy prompt and source links remain visible.

Server-only heartbeat records are excluded from shelf filters/badges and machine comparison, while empty/stale agent inventories remain visible. Reports are retained: Admin Environments and Account Machines have separate collapsed heartbeat diagnostics. Machine/agent inventories are grouped into disclosures. Team usage uses cards at widths up to 1000px, keeping the skill identity with its metrics and expanding person/agent detail on demand. Desktop tables retain the skill/user column when scrolled. The former misleading Machines count is labelled Agent reports. User management actions fold behind Manage.

Validation used an isolated 64-skill fixture with all skills In use, multiple agent inventories and repeated container heartbeat IDs, plus a viewer account:

- Eight pure inventory/status tests pass, including exclusion of heartbeat-only machines without losing empty, stale or server-with-agent inventories.
- `npm run check`: zero errors/warnings; production build passes. `go vet ./...` and `go test -race ./...` pass.
- All seven Admin and eight Account routes load directly. Legacy links, Back, refresh, nested navbar/submenu navigation, collapsed setup, inventory separation and token creation/copy/revocation pass.
- 48 layouts: eight pages × 375/800/1440px × light/dark; no document overflow. Sixteen axe scans cover phone/tablet pages; three additional scans cover open menus at phone/tablet/desktop widths. Final team copy was checked again with axe.
- Menu keyboard opening, Escape/focus return, outside dismissal, bounded badges/reveal, collapsed prompt/source actions, viewer menus and write restrictions pass. No browser runtime errors.

Review captures (fixture data):

![Tablet shelf](images/ui/responsive-shelf-tablet.png)
![Phone shelf, dark theme](images/ui/responsive-shelf-phone.png)
![Tablet team usage](images/ui/responsive-team-tablet.png)
![Phone navigation](images/ui/responsive-navigation-phone.png)

These are Chromium checks, not physical Android/iOS, Safari/Firefox or screen-reader certification. No production data was changed or removed.

## Yorkshire voice follow-up

Based on main `f53fe91` (PR #32). Restored Yorkshire character to populated, everyday pages: the shelf introduction and stage hints, sign-in, community, lists, teams, profile, admin and successful saves. Navigation, actions, installation states, privacy statements and destructive/error language retain their precise labels. `docs/voice-and-copy.md` records the approach for future changes. Existing installer/CLI completion copy already carries the voice and was retained.

Validation used a separate copy of the isolated 64-skill fixture:

- `npm run check`: eight inventory/status tests pass, zero Svelte errors/warnings; production build passes. `go vet ./...` and `go test -race ./...` pass.
- Six populated/representative pages at 375/800/1440px in light/dark: 36 layouts without document overflow. Seven axe scans cover these pages and signed-out sign-in at phone width, with no violations of the selected WCAG A/AA rules.
- Populated shelf heading and stage hint render; collapsed Copy prompt copies the real command, source remains available, and the new empty-search message recovers through Clear filters. Signed-out welcome checked; no browser runtime errors.
- Reviewed tablet light and phone dark captures below. Static wording changes have browser verification rather than unit tests that mirror strings. No dependencies added, production data changed or deployment performed. Physical device, other browser and screen-reader checks remain outside this verification.

![Yorkshire shelf, tablet light](images/ui/yorkshire-shelf-tablet.png)
![Yorkshire shelf, phone dark](images/ui/yorkshire-shelf-phone.png)

## Machine alias repair and self maintenance

Built on main `f53fe91`. Account → Machines now supports reviewing a merge/rename, forgetting a whole machine, and generating inventory-only fleet refresh commands. Matching agent/project reports keep the newest scan without unioning stale installs; distinct groups remain. Account-scoped aliases survive restarts and redirect ordinary old-name imports, pruning, heartbeat registration, machine filters and restores. Saved reference snapshots are retargeted without changing their desired contents/revisions; conflicting references abort the entire transaction. Updated sync binaries accept historical host/target aliases.

`reet scan --prune --reconcile --env NAME` explicitly associates the actual hostname with the preferred name before importing a fresh scan. Dry runs send neither repair nor inventory writes. The fleet check counts only complete reports received after its start; it requires running the command on each physical machine and from each tracked project. No install/remove commands are issued. Offline or unscanned scopes are not claimed as refreshed.

Validation:

- `go vet ./...`, `go test -race ./...`, frontend check and production build pass. Zero Svelte errors/warnings; eight existing frontend inventory/status tests remain passing.
- Store/API tests cover duplicate groups, latest inventory selection, preserving reference snapshots/legacy IDs, conflict rollback, account isolation, rename chains/back-to-old-name, restart persistence, alias-aware restore/filtering/heartbeats, whole-machine forget and shelf retention. Viewer writes and anonymous requests are denied.
- CLI tests cover actual-hostname reconciliation before import, preserving installed files, dry-run/no-name/conflict handling, no credential output, old host/target sync aliases and rejection of unrelated hosts.
- Chromium with real CLI execution against isolated fixtures: two machine names/eight agent reports become one preferred name/four agent groups. A refresh prunes five stale reported skill links, updates all four complete reports, moves progress from 0/4 to 4/4, and retains the saved reference. Rename survives reload and old-hostname imports; forgetting removes reports while keeping both shelf skills. Merge cancellation and forget Escape work.
- Six maintenance layouts at 375/800/1440px in light/dark, three axe scans, no document overflow or runtime errors.

![Merged machine with aliases and maintenance controls](images/ui/machine-aliases-tablet.png)

This does not alter production records until deployed and used. The repair tests use temporary databases and fake skill folders; physical device/browser and screen-reader checks remain manual.

## Private skills dialog: layout, focus and motion matrix — 25 October 2026

Built on main `e5399b6` plus the fix round `d75b873`. This records what the browser fixture
`web/tests/skill-content.e2e.mjs` now checks for the [Private skills dialog](skill-content-review-ui.md),
what an accessibility scan found, and what was not checked. It adds no component change: the
matrix found no layout or focus defect.

**Layout matrix.** Ten states, each at 1360, 768, 390 and 320px wide in light and dark (eight
size and theme pairs per state): the Pin step with two pins (one with a very long unbroken name)
and two ownership records (one damaged); the Check step before a check, while waiting for the
machine, and with a found folder of 60 long unicode file names; the Adopt step with nothing chosen
and with the 256-file breakdown including a very long unicode path; the record confirmation; the
read-only "Up to date" result with three ownership records; the release confirmation; and the same result after the release, with two records. For each
state the page has no horizontal overflow, the dialog sits inside the window with **Close** in the
header and **Done** in the footer in view, no scrolling table or file list overflows sideways, each
primary action is scrolled to inside the dialog's own body and a hit test at its centre lands on it
(nothing covers it), and a confirmation sits inside the window with both its buttons reachable. The
primary actions are in the scrolling body (**Save pin**, **Check this machine** or **Check again**,
**Record ownership**, **Release ownership**) and in the confirmations; the fixed footer holds **Done**.

**Focus and Escape.** One walk through the dialog is made at 1360 light, 768 dark, 390 light and 320
dark, opened by a real click on the scope's button. Escape in the record confirmation closes only that
confirmation, returns focus to **Record ownership** and sends nothing; **Cancel** does the same;
**Confirm and record** sends one request and focus moves to the Check step's heading because the
button has gone. The same three ways out of the release confirmation leave focus on **Release
ownership** (cancelled) or the records heading (released). Escape on the dialog closes it, writes
nothing and returns focus to the opener, and so does **Done** on a second opening.

**Reduced motion.** The 320px walk runs with `prefers-reduced-motion: reduce`. In every state, and with
both confirmations open, no animation in any open dialog is running and no element in an open
dialog has an animation or a non-zero transition in its computed style. Without the preference the
buttons do transition, so the check is not vacuous; removing the no-preference guard from the
confirmation's entrance animation, as a deliberate break, made the fixture fail.

**Runs.** Four consecutive local runs of the fixture passed against the production build (126, 120,
127 and 123 seconds; the file took about 80 seconds before the matrix). An earlier run of the first
version of the matrix hit a race in an older check, the one that moves the browser clock on by a
minute while the tab is hidden: a read that was already under way landed after the clock had moved
and was stamped as fresh. The fixture now waits for that read before moving the clock
(`settleReads`), and the four runs above are after that fix. The machine-import, control and
public-workspace fixtures also passed.

**Accessibility scan.** `axe-core` 4.10.2 was installed with `npm` in a temporary directory outside
the repository (nothing was added to `package.json` or the lock file) and run through Playwright over a
copy of the same walk, scoped to the topmost open dialog, with the `wcag2a`, `wcag2aa`, `wcag21a`,
`wcag21aa` and `wcag22aa` rule tags. That is 40 scans: the ten states above at 375 and 1440px in light
and dark. With transitions off (reduced motion) there were no violations, and the same with
transitions on and a 600 millisecond wait before each scan. A first pass without that wait reported
`color-contrast` on buttons in 17 of the 40 scans, which disappeared once the transitions had
finished; axe was reading colours part-way through a 150 millisecond transition, so I treat those as
a timing artefact of the scan and not as a contrast defect, though I did not measure the contrast
ratios by hand. Axe also reported `color-contrast` as "incomplete" (it could not decide) in 34 to 36 of the 40
scans and `th-has-data-cells` in 4, and these were not reviewed further. The scan is not a
CI gate and the script is not part of the repository.

**Not checked.** No physical phone or tablet, no screen reader, no Safari or Firefox: only Chromium,
driven by a fixture that answers every API call with synthetic data. The fixture proves what the page
does with those answers, not what a connector or the server would send. Touch target sizes were not
measured. No production data, machine, terminal session or deployment was involved.

## Add a machine in context: layout, focus and motion matrix — 25 October 2026

Built on main `6675d2d` plus the Private skills entry and landing commit `186bbe9`. This records what
the browser fixture `web/tests/add-machine.e2e.mjs` checks for the
[Add a machine dialog](add-machine-in-context.md), what an accessibility scan found, and what was not
checked. The matrix found no layout or focus defect. Three small fixes from earlier reviews went in
first, each with a fixture assertion that failed before the change: the landing now judges the folder
again at the instant it opens the Private skills dialog (a folder that has stopped qualifying opens
nothing and the page says "Private skills can't open on that folder right now."); focus falls back to
the **Add a machine** button when the folder's own button is not drawn; and the landing note goes into
a status region that is already on the page. Two comments (why a context with neither a skill nor an
agent is a Machines-page context, and why the automatic-continue timer is tagged) and two unit
assertion on that context were added too.

**Layout matrix.** Ten states of the dialog, each at 1360, 768, 390 and 320px wide in light and dark
(eight size and theme pairs per state), and the sign-in card the page shows when the sign-in is lost
mid-watch (the dialog's own signed-out sentence is replaced by that card, so the card is what is
checked): loading; the name's validation message; waiting; connected with a paused connector;
waiting for the first scan; ready; still waiting at the 15-minute cap; already here, with the note
that says what an alias was saved under; ready from the Private skills dialog with the three-second
continue notice and its **Cancel**; and the Private skills dialog's landing note. A name of about 100
unbroken characters is used wherever the command block shows. For each state the page does not scroll
sideways, the dialog sits inside the window with neither it nor its body scrolling sideways, the
command block wraps inside its container, and each primary action (**Use**, **Check again**,
**Cancel**, **Copy commands**, the name field or the close button, whichever the state offers) is
scrolled into view and a hit test at its centre lands on it. The dark surface is checked to differ
from the light one, so the scheme change is real. Breaking the block's wrapping on purpose made the
fixture fail at the first size.

**Focus and Escape.** At each of the eight size and theme pairs the dialog is opened by a script
click (no focus moves, as on Safari and Firefox on a Mac), the name is typed and Escape is pressed:
the dialog closes, focus is on **Add a machine**, and no request other than a read was sent. The
same is done from the Private skills dialog through **Not listed? Add a machine**: Escape returns focus to
the folder's button. Closing with the button and the Use landings are checked in the earlier parts of
the file.

**Reduced motion.** With `prefers-reduced-motion: reduce`, no element in the open dialog has an
animation or a transform transition with a non-zero duration, and no animation or transform
transition in it is running (the copy button still fades its opacity over 100 milliseconds, which is
allowed). Landing a new machine from Machines then scrolls with `auto` instead of `smooth` (the same
landing without the preference scrolls `smooth`), and the card keeps its highlight as a still ring
and a changed border colour, with no animation on it.

**Runs.** Four consecutive local runs of the fixture passed against the production build (53, 52, 56
and 52 seconds; the file took about 34 seconds before the matrix), with
`PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH=/opt/pw-browsers/chromium` and the preview server on port 4173.
The skill-content, machine-import, control and public-workspace fixtures also passed. Full validation
results are recorded in the pull request.

**Accessibility scan.** `axe-core` 4.10.2 was installed with `npm` in a temporary directory outside
the repository (nothing was added to `package.json` or the lock file) and run through Playwright over
a copy of the same walk, scoped to the topmost open dialog (the page for the sign-in card), with the
`wcag2a`, `wcag2aa`, `wcag21a`, `wcag21aa` and `wcag22aa` rule tags and a 700 millisecond wait before
each scan so that transitions had finished. That is 44 scans: the eleven surfaces above at 375 and
1440px in light and dark. There were no violations. Axe reported `color-contrast` as "incomplete" (it
could not decide) in 40 of the 44 scans, and I did not review those or measure the contrast ratios by
hand. The scan is not a CI gate and the script is not part of the repository.

**Not checked.** No physical phone or tablet, no screen reader, no Safari or Firefox: only Chromium,
driven by a fixture that answers every API call with synthetic data. That a screen reader announces
the landing note was not heard; the note is only shown to arrive after its region exists. The landing's
second look is exercised by moving the browser clock on past the 14-day window between pressing
**Use** and the page drawing the landing, not by pausing a connector in the same instant. Touch target
sizes were not measured. No production data, machine, terminal session or deployment was involved.

## Start an agent session: layout, focus and motion matrix — 25 October 2026

This section was built on `f7e47ae` plus the hardening commit `0d09906` and the matrix commit
`721988a`. It records three things for the [Start an agent dialog](start-agent-session.md):

- what the browser fixture `web/tests/start-agent.e2e.mjs` checks;
- what an accessibility scan found;
- what was not checked.

**Defects found and fixed.** The matrix and the scan found three defects. Each fix has a fixture
assertion that failed before the change.

1. **The footer covered fields on narrow screens.** The footer with the status line and **Start**
   was sticky inside the scrolling form. At 390 and 320px, a field scrolled into view (the Folder
   select first) sat underneath it, so a hit test at its centre landed on **Start**. The footer now
   sits below the scrolling fields, outside the scrolling part.
2. **The "Not installed on this machine." reason failed contrast.** It sat in a row faded to 75%
   opacity, and axe reported a `color-contrast` violation in 21 of the dialog scans. Now only the
   agent's name is dimmed, and the reason keeps full contrast.
3. **The locked form couldn't be scrolled by keyboard.** While a request was held or its outcome
   unknown, every field in the scrolling part was disabled, so a keyboard user couldn't reach it to
   scroll (axe `scrollable-region-focusable`, 12 dialog scans). While locked, it is now a focusable
   region named "Your choices".

An earlier review had also found that a validation message stayed in the status line after the
field was fixed. It is now cleared as soon as a field is edited, and replaced on the next attempt.

**Layout matrix.** 24 states, each at 1360, 768, 390 and 320px wide in light and dark (eight size
and theme pairs per state):

- both closed entry points (the Terminals sidebar's **New agent session**, and the machine cards'
  **Start an agent**, including a disabled one);
- the dialog as it opens, with OpenCode not installed;
- a machine with a 60-character unbroken name and a project folder of about 130 characters, with
  three agents not installed;
- the sentence line with a prompt (the process-list line);
- the machine you came from not ready;
- no machine ready;
- an old machine;
- **Other…** with its message;
- a typed relative path with its message;
- a 2,001-byte prompt with its counter;
- the leading-dash rule in the status line;
- **Starting…** while held;
- the lost reply with **Try the same request again**;
- the landing on the new session;
- the nine refusals: folder, agent not installed, one-word prompt, update reet, session limit,
  request changed, access refused, terminals switched off on the server, and reconnecting (kept for
  retry).

For each state:

- the page does not scroll sideways;
- the dialog sits inside the window;
- neither the dialog, its scrolling part, nor any element inside it reaches past the dialog's edges;
- each primary action for that state is scrolled into view, and a hit test at its centre lands on
  it. The primary actions are **Start**, **Try the same request again**, **Starting…**, **Close**,
  the field the message is about, the status line, the entry buttons, or the session pane.

For the long names, the machine and folder selects show what fits. The fixture checks that the
whole value is the selected option's text and that the sentence line, which wraps, holds both in
full. The dark surface is checked to differ from the light one, so the scheme change is real.

Three mutants made the fixture fail:

- `white-space: pre` on the sentence line;
- a fixed `min-width: 640px` on the dialog;
- putting the sticky footer back.

Removing only the `min(…)` cap did not make it fail, because the browser's own dialog style still
caps the width.

**Focus and Escape.** At each of the eight size and theme pairs, the dialog is opened from the
Terminals sidebar and then from the long-named machine's card. A prompt is typed and Escape pressed.
The dialog closes, focus returns to the button that opened it, and no request is sent. Earlier parts
of the file check **Close**, Escape on a held first **Start** and on a held retry (both wait), and
focus after each refusal.

**Reduced motion.** Without the preference, the dialog's buttons have a press (transform)
transition, so the check is not empty. With `prefers-reduced-motion: reduce`, no element in the
open dialog has an animation or a transform transition, and none is running.

**Storage.** During the matrix, nothing was written to browser storage under a key that hadn't
already been written before it: only the workspace's layout preference and the sign-in token's
clean-up. Nothing about a prompt, model or folder was written. The whole file also records IndexedDB
opens, deletes and store writes, and finds none apart from its own recorder self-check.

**Runs.** Four consecutive local runs of the fixture passed against the production build (50, 50,
47 and 49 seconds; the file took about 8 seconds before the matrix), with
`PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH=/opt/pw-browsers/chromium` and the preview server on port 4173.
The public-workspace, control, machine-import, skill-content, add-machine, terminal-workspace,
terminal-lifecycle and terminal-organisation fixtures also passed. Full validation results are
recorded in the pull request.

**Accessibility scan.**
- **Setup.** `axe-core` 4.10.2 was installed with `npm` in a temporary directory outside the
  repository. Nothing was added to `package.json` or the lock file.
- **How it ran.** It ran through Playwright over a copy of the same walk, with the `wcag2a`,
  `wcag2aa`, `wcag21a`, `wcag21aa` and `wcag22aa` rule tags. Each scan waited 700 milliseconds
  first and covered the open dialog, or the whole page for the closed entry points and the landing.
- **Scope.** 96 scans: the 24 states at 375 and 1440px in light and dark.
- **The dialog, after the fixes.** 84 dialog scans, no violations.
- **The page.**
  - In 4 of the 12 page scans (the Terminals page and the landing, at 375px), axe reported
    `scrollable-region-focusable` on the terminal pane's mobile key row, `.mobile-keys`. That is
    outside this dialog and was not changed.
  - Axe reported `aria-prohibited-attr` as "incomplete" in all 12 page scans: on the terminal
    toolbar and the machine cards' agent chips. I did not review those.
- **Contrast.** Axe reported `color-contrast` as "incomplete" (it couldn't decide) in all 96 scans.
  I did not review those or measure the contrast ratios by hand, so contrast is not shown to pass.
- **Status.** The scan is not a CI gate, and the script is not part of the repository.

**Not checked.**
- No physical phone or tablet, no screen reader, no Safari or Firefox. Only Chromium, driven by a
  fixture that answers every API call with synthetic data.
- Whether a screen reader announces the status line or the locked region's name was not heard.
- Touch target sizes were not measured.
- Landscape phone sizes were not in the matrix.
- No live machine, agent CLI, production service or deployment was involved, so nothing here shows
  an agent starting.

## Phone terminal: keyboard, size and repaint — 26 October 2026

This section was built on main `188236e`. It records what the new browser fixture
`web/tests/terminal-phone.e2e.mjs` checks for the [phone terminal rules](terminal-workspace.md#phones),
how the rules were mutation-checked, and what was not checked.

**Starting point (same synthetic fixture, 390 × 844, keyboard shrinking the visual viewport to 464).**
41 × 10 sent with the keyboard open, 42 × 14 maximised; 14 px text. Every keyboard animation frame
sent a resize, identical sizes were resent, and the size could drop to 1 row.

**What the fixture checks.**
- **Phone (390 × 844, touch).**
  - No stored font gives 11 px and a ticket of at least 50 columns (53 here); a stored 16 still wins.
  - The pane header, terminal toolbar and key row are each at most 42 px tall. Every toolbar button
    and extra key is at least 40 × 40 px (fix round; at first only the heights were 40 px), and the
    header controls are 40 px tall. The user/host stays in the header.
  - Both sideways rows overflow, carry the end fade, fade at the start once scrolled, and have
    `overflow-x: auto`. The key row takes focus and scrolls with the arrow keys.
  - The Alt+Shift+M advice is in the DOM but hidden when maximised; Show sessions stays in the
    terminal toolbar.
  - Keyboard open while typing in the terminal: the site header, the workspace toolbar and the pane
    footer are hidden, and Show sessions is visible. A ten-step keyboard animation sends exactly one
    resize (53 × 24 here, at least 15 rows asserted); the pane ends 0–10 px above the keyboard; the
    same height again sends nothing; closing the keyboard brings everything back.
  - Maximised with the keyboard open: at least 15 rows (55 × 25 here), the pane ends within 2 px of the
    keyboard, and the renderer fits.
  - The page shrunk for the keyboard (`resizes-content`) while the visual viewport reports 91 px less:
    the pane still ends at the keyboard.
  - A 330 px tall screen sends 53 × 8: every frame is at least 20 × 8 and the last row (the agent's
    input line) stays visible.
  - Returning to the page sends exactly two frames on the same socket, one row shorter and then the
    real size. A reattach does the same, ending on the fitted size. The first attach sends no nudge.
  - Fix round: a shrinking viewport with the focus outside the terminal keeps the header; at the
    floor the return nudge sends 9 then 8 rows; a second return within 5 s sends nothing; the
    viewport meta has `interactive-widget=resizes-content` on the terminal page only (`/`,
    `/hosting` and `/machines` keep the default).
- **Viewport readout (`?viewport-debug=1`).** Shows `innerHeight 844` and `keyboard closed`, then the
  shrunk `visualViewport.height`, the used height and `keyboard open` while the terminal keeps the
  focus; `pointer-events: none`; nothing in browser storage; absent without the parameter.
- **Sideways phones (844 × 390 and 915 × 412, touch).** 11 px; the toolbar and extra keys share a row
  and the footer is hidden; the toolbar fades and scrolls to its last control (Maximise). Visible
  rows: 13 and 15 with the keyboard closed (at least 12 asserted), 8 and 8 with it open (at least 6),
  9 and 10 maximised with it open; the site header and pane header step aside while typing; the pane
  ends at the keyboard; every frame is at least 20 × 8.
- **1360 × 900 and 768 × 900 (mouse).** 14 px text; the pane header, toolbar and screen frame keep
  their padding (`7px 12px`, `5px 8px`, `12px 10px 8px 14px`); no fade; the key row stays hidden; the
  footer is visible; the maximised pane sits 12 px from each edge; the Alt+Shift+M advice shows. A
  shrinking visual viewport while typing does not start the keyboard layout. A 390 × 844 window
  without touch keeps its header too. At 1360 × 900 a quick return to the page sends no frame; a
  return after 31 s (simulated clock) sends the two-frame nudge.
- **Before and after, measured.** A separate probe measured the site header, workspace toolbar, pane,
  pane header, toolbar, screen frame, screen, footer and the size sent, normal and maximised. At
  1360 × 900 and 768 × 900 every number was identical before and after. A 768 × 1024 touch tablet
  differed only by the hidden Alt+Shift+M advice (31 px), which gave the maximised screen two more rows.

**Mutation checks.** Each rule was broken in the source, the bundle rebuilt and the fixture run
against it; the unit tests in `web/tests/terminal-sizing.test.mjs` were run too. All 14 mutants were
caught by the fixture; 6 were also caught by the unit tests.

| Rule broken | Caught by |
| --- | --- |
| Floor at 1 row, 2 columns | unit, fixture (8-row floor) |
| No debounce | fixture (one frame per keyboard animation) |
| Identical sizes resent | unit, fixture (same height sends nothing) |
| No repaint on return | fixture (two frames on return) |
| Nudge on the first attach too | fixture (first attach) |
| Visual viewport height always used | unit, fixture (under-reported viewport) |
| Advice shown on touch | fixture |
| 14 px on phones | unit, fixture |
| Site header not hidden / workspace toolbar not hidden | fixture (each) |
| Keyboard layout without touch | unit, fixture (narrow window without touch) |
| Rows keep their padding | fixture (row height) |
| No fade | fixture |
| Floored grid not shifted to show its last rows | fixture (last row visible) |

**Fix-round mutation checks.** 13 more mutants, all caught by the fixture (4 also by the unit tests):
nudge below the floor; return gate ignoring touch; return always nudging on desktop; no cooldown;
keyboard layout without terminal focus; no sideways compact rules; no shared tool row; pane header
kept while typing sideways; keyboard layout portrait-only; 30 px toolbar buttons; readout taking
touches; readout always on; viewport meta global again. Resizing the grid once at the floor
(`proposeDimensions`) has no visible effect and was not mutation-checked.

**Runs.** The full fixture list of `.github/workflows/terminal-browser.yml` ran twice against the
production build, including the terminal workspace, lifecycle, organisation and phone fixtures. The
existing terminal-workspace bounds held: 390 × 844 now has a 576 px screen (was 529) and 390 × 420
has 152 px (was 105). The real browser, broker and tmux test
(`TestTerminalPrivateLifecyclePreservesActualShell`) passed twice with a UTF-8 locale; it now counts
the attachment ticket as a sent size and waits for the debounced phone resize. Without a UTF-8 locale
its emoji step fails in this container on main as well. After the fix round, the 20 fixtures again
passed twice each (one pass took 532 s locally, the phone fixture 23 s of it) and the real test passed
twice.

**Not checked.**
- No physical phone. The keyboard is simulated by replacing `visualViewport` or resizing the page;
  whether a given Android browser honours `interactive-widget=resizes-content`, and the toolbar
  under-report itself, need the device check in `handoff.md`.
- No real agent: the repaint nudge was checked on the wire and, through the existing real tmux
  fixture, against a shell; whether a particular agent repaints in full after it is a device check.
- Sideways phones: only the terminal is covered; dialogs and other pages are not.
- The viewport meta is restored when the workspace unmounts, but the app loads each page in full, so
  that path is not reached by the fixture.
- No accessibility scan was run for this change; no Safari, Firefox or screen reader.

## Projects: layout, focus and motion matrix — 26 October 2026

*Historical: the Projects page and its dialogs were retired in PR B (task B6). `projects.e2e.mjs` now checks the
redirects and the read-only runs in Activity; the rail that replaced the page is recorded under "Folder-project rail"
below.*

This section was built on main `cfde296` (Projects PR 3) plus the matrix commit `7d95f48`. It
records what the browser fixture `web/tests/projects.e2e.mjs` checks for [Projects](projects.md)
beyond the behaviour already in it, what an accessibility scan found, and what was not checked.

**Defects found and fixed.**

1. **The Remove worktree details couldn't be scrolled by keyboard.** The dialog's middle part (the
   folder, counts and up to 20 changed paths) scrolls on a small screen but held nothing focusable,
   so a keyboard user couldn't reach it to scroll (axe `scrollable-region-focusable`, 6 dialog
   scans). While it scrolls it is now a focusable region named "Worktree details", with its focus
   ring drawn inside it (outside, the dialog clipped its sides and the footer covered its bottom, a
   review found; the locked Start all and Project forms had the same ring and got the same fix). When
   everything fits it is no tab stop. The fixture presses Tab from **Close** at 320px and expects
   that region focused (it failed before the change), checks the ring's computed offset is inside,
   and checks there is no region or tab stop when the confirmation fits at 1360px. A rerun of the axe
   scan after this change found the same results as below.
2. **The fixture's dark scheme was not dark.** Its synthetic profile saved the theme `light`, which
   pins the light colours whatever the system scheme says, so the earlier "320px in light and dark"
   check ran in light twice. The profile now follows the system scheme, and the matrix checks that the
   page and dialog surfaces differ between the two schemes.

**Layout matrix.** 19 states, each at 1360, 768, 390 and 320px wide in light and dark (eight size
and theme pairs per state), changed under the open page or dialog without a reload:

- the Projects list empty, and loaded with an 80-character unbroken Project name;
- **New project** as it opens, and with a repository on a machine with a 60-character unbroken name
  and a 130-character folder, a typed relative path and the refusal Save gives;
- the Project page with a run whose five repositories are started (one with that long machine and
  folder), failed (attempt 3), removed and pending, with **Open**, **Retry** and **Remove worktree**;
- **Change** with five repositories (one on a machine no longer on the account), and its 409
  `project_changed` with **Reload the Project**;
- **Start all** with every reason shown and **Add a machine**, a lost reply with **Try the same
  request again**, and a 409 `run_in_progress` refusal;
- **Remove worktree** blocked by every check at once (23 changed files with 20 long paths shown,
  commits on no branch, hidden edits, a nested repository, an incomplete check), its confirmation, and
  git refusing the check with its detail line;
- **Delete** and its 409 `project_changed`;
- a Project page that couldn't be read (503), one not on the account, one just deleted, and the
  read-only account's notice.

For each state and pair:

- the page does not scroll sideways;
- an open dialog sits inside the window, and neither it, its scrolling part, nor any element inside
  it reaches past its edges;
- each primary action for that state is scrolled into view and a hit test at its centre lands on it
  (for a link that wraps, the centre of its first line). The primary actions are **New project**, the
  Project link, **Start all**, **Change**, **Delete**, **Retry**, **Remove worktree**, **Open**, the
  dialogs' Save, Start, Remove, Check again, Reload, Close and Keep it buttons, **Add a repository**,
  **Add a machine**, the field a message is about, the status line, the error notice and **Back to
  Projects**, whichever the state has. A box may sit up to 1px past the window's edge after
  scrolling.

Five mutants each made the fixture fail: no `overflow-wrap` on a run member's lines, no
`overflow-wrap` on a Project card, a `min-width: 640px` on the Start all sheet, an entrance
animation on that sheet without the reduced-motion guard, and the Delete dialog not returning focus
on close. The first three were also caught by the fixture's earlier 320px checks; with those switched
off in a copy, the matrix caught each of them.

**Focus and Escape.** At each of the eight size and theme pairs, **New project** (with a name typed),
**Change**, **Start all**, **Delete** and **Remove worktree** (once its check has answered) are opened
and closed with Escape. Each dialog closes, focus returns to the button that opened it, and nothing
but reads is sent. The openers are pressed by a script click with nothing focused, as a click on
Safari, or on Firefox on a Mac, focuses no button, so the returned focus is the dialog's own doing:
Chromium returns focus to what was focused before a modal opened, which hid the focus mutant above
until the click was changed.

**Reduced motion.** Without the preference, the buttons have a press (transform) transition, so the
check is not empty. With `prefers-reduced-motion: reduce`, nothing on the Project page (with a run
open) and nothing in any of the five dialogs has an animation or a transform transition, and no
animation is running.

**Storage.** During the matrix nothing was written to browser storage under a key not written before
it, and nothing holding the long Project name, a folder or a Project id.

**Runs.** Four consecutive local runs of the fixture passed against the production build (131, 129,
128 and 130 seconds; the file took about 98 seconds before the matrix, most of it two deliberate
15-second read timeouts), with `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH=/opt/pw-browsers/chromium` and
the preview server on port 4173. The navigation and start-agent fixtures also passed.

**Accessibility scan.**
- **Setup.** `axe-core` 4.10.2 was installed with `npm` in a temporary directory outside the
  repository. Nothing was added to `package.json` or the lock file.
- **How it ran.** Through Playwright over a copy of the same walk, with the `wcag2a`, `wcag2aa`,
  `wcag21a`, `wcag21aa` and `wcag22aa` rule tags, at 375 and 1440px in light and dark. Each scan
  waited 700 milliseconds first and covered the topmost open dialog, or the whole page.
- **Scope.** 76 scans: the 19 states at those four pairs (48 dialog scans, 28 page scans).
- **Before the fix.** 6 violations, all `scrollable-region-focusable` on the Remove worktree
  dialog's details (blocked at 375 and 1440px, and the confirmation at 375px), fixed as above.
- **After the fix.** No violations.
- **Incomplete.** Axe reported `color-contrast` as "incomplete" (it couldn't decide) in 62 of the 76
  scans, 298 element results in all: the element's background "partially overlaps other elements"
  (108) or is "partially obscured by another element" (176), or its text is "too short to
  determine" (14).
  I did not review those or measure the contrast ratios by hand, so contrast is not shown to pass.
  Nothing else was incomplete.
- **Status.** The scan is not a CI gate, and the script is not part of the repository.

**Not checked.**
- No physical phone or tablet, no screen reader, no Safari or Firefox. Only Chromium, driven by a
  fixture that answers every API call with synthetic data that imitates the Go handlers; it proves
  what the pages do with those answers, not what a server or machine would send.
- Whether a screen reader announces the status lines, the run summary or the region's name was not
  heard.
- Touch target sizes were not measured. Landscape phone sizes were not in the matrix.
- A Project with 12 repositories, or 50 Projects, was not in the matrix.
- No live machine, agent CLI, git repository, production service or deployment was involved, so
  nothing here shows an agent starting or a worktree being removed.

## Phones: long names and page zoom — 26 October 2026

Built on main `a97b28c`. A phone audit found that one long host, path or skill name made the
browser lay a page out wider than the screen and zoom the whole page out. The document then reports
`scrollWidth == innerWidth`, so a plain "no horizontal overflow" check passes. Only a mobile browser
context (`isMobile`, which honours the viewport meta tag) shows it.

**Before (same fixture, Chromium mobile emulation).** The list page was laid out 581 px wide (0.55
scale at 320 px, 0.71 at 412). Machines and every dialog opened from it: 401 px, 511 px with
"Agents on this machine" open. Admin environments with a machine open: about 491 px (0.65–0.84).
Sync cut off "Review local & web changes", "Preview" and "Stop tracking" with `overflow: clip`.

**What the fixture checks.** `web/tests/phone-zoom.e2e.mjs`, with the fake API in
`web/tests/helpers/longtext.mjs`: a 57-character host and a 70-character path, plus long skill,
session, token and tag names. None contains a hyphen, because a browser may break a line after
one. 36 screens: control, machines and its start-agent, settings and commands dialogs, a machine's
own page, sync, skills, setups, lists and a list, projects and a project, hosting, spaces, support
and a ticket, notifications, eight account pages and ten admin pages. Each runs at 320, 360, 390 and
412 px with `isMobile` and `hasTouch`, first with every `<details>` closed and then open. It asserts:
- `innerWidth` is the device width and `visualViewport.scale` is 1;
- every control is on the screen, or inside a sideways scroller that shows there is more (an item
  peeking past its edge, or a fade mask);
- no control is cut off by an `overflow: hidden` or `clip` box, runs out of the bordered box around
  it, or has a label more than 8 px wider than itself;
- the long skill name fits its heading once its card is expanded.

It takes about 30–40 s and runs as its own `phone-zoom` job in `terminal-browser.yml`.

**Fixes.** List page add-skill form (grid column `minmax(0, 1fr)`); machines agent chips, scan-only
agent names, setup steps, setup card and command box clipping, upgrade and refresh copy buttons;
sync target card (no clip, wrapping names, shrinkable column); admin environments scope rows; shelf
filter chips; account token form and token names; active session cards on the control page (at
most 85% of the strip, so the next one peeks in at 320 px).

**Mutation check.** Each fix was put back as it was, the app rebuilt and the fixture run on the
affected screens. All 15 mutants below failed the fixture except one:
- list form column; machines agent chip; scan-only agent name; refresh copy label; setup steps;
  upgrade copy button; sync card (clip, column and name together); sync scope name alone; admin
  environments rows; active sessions peek; skill heading wrap; shelf filter chip; account token row
  column; account form column — all failed it.
- Token names wrapping (`.rows strong`) did not: without it the name overflows its row as text, and
  the fixture checks controls, not text.

**Global default not added.** An `overflow-wrap: anywhere` default for headings, `code`, `kbd` and
badges in `app.css` was tried. Comparing every element's box at 1360 and 768 px with and without it,
table columns moved by 1–5 px and two small notes changed height on the account and admin backup,
email, users, sessions and tokens pages. No screen in the fixture needed it, so it was left out.

**Desktop.** Element boxes on the same 36 screens at 1360 and 768 px, before and after, differ only
where a long name used to run out of its box: the shelf filter chip (its label ran over the next
chip; it now wraps inside it), admin environment scope rows and the machine cards' scope names (now
wrap). Other differences were within the 1 px noise seen between two runs of the same build.

**Not checked.** No physical phone, Safari or Firefox; Chromium only, with synthetic API answers.
Terminals, project dialogs, sign-in pages and sideways phones are not in the matrix. Text that
overflows without a control in it (as with the token name above) is not detected.

## Phones: dialogs — 26 October 2026

Phone audit slice 2, on `8c4fa56`. Every modal dialog now uses one shared shell
(`web/src/lib/dialogShell.ts` and `web/src/dialog-shell.css`, loaded from `main.ts`).

**Before (Chromium mobile emulation, same fixture).** Scrolling inside a dialog scrolled the page
behind it (scrollY 0 → 2479 at 360 px), so pull-to-refresh could fire. With the keyboard open, the
pinned footer covered the field being typed into (New list name, Start an agent prompt, project
name). Held sideways (844 × 390, 915 × 412) a dialog left 122–190 px for its content. Dialogs were
centred cards on a 320 px phone, and close buttons were 38 px. The new contract, run against the
old build, failed in every category: among others, at least 118 unlocked pages, 61 page scrolls
(0 → 3231 behind New project at 844 × 390), 89 scroll chains, 118 non-sheets, 41 hidden focused
fields, 28 dialogs taller than the part above the keyboard, 18 unreachable main actions and 21
close buttons under 44 px; sideways, New project and Start an agent had 122 px of content. After,
the smallest content area sideways is 206 px (terminal workspace at 915 × 412).

**The shell, for a new dialog.** A dialog keeps its own markup, frame, focus return, Escape
handling, in-flight guard and labelling. To adopt the shell:
1. `import { shell } from './dialogShell'` and put `use:shell` on the `<dialog>`. The default is a
   full-screen sheet on an upright phone; pass `use:shell={{ sheet: 'bottom' }}` for a short
   confirmation, which sits on the bottom edge instead.
2. Mark its parts with attributes (all optional):
   - `data-shell-head` — a header that carries its own padding (slimmed on a short screen);
   - `data-shell-body` — the part that scrolls;
   - `data-shell-foot` — the footer with the main action (one row on a short screen; pinned to the
     bottom edge when it is `position: sticky`);
   - `data-shell-card` — the visible card, when the `<dialog>` itself is transparent around it;
   - `data-shell-aside` — helper text that a short screen hides (eyebrows, ledes, reassurance);
   - `data-shell-close` — the close control.
3. Add the dialog to `DIALOGS` in `web/tests/phone-dialogs.e2e.mjs`, with `field` if it has a
   text field and `sheet` (`'full'` or `'bottom'`).

What it guarantees, on a phone or touch screen (`pointer: coarse`, or narrower than 560 px):
- the page behind does not scroll while any dialog is open (`html:has(dialog[data-shell][open])`
  gets `overflow: hidden`), and scrolling inside a dialog never chains to the page
  (`overscroll-behavior: contain` on the dialog and its body);
- under 560 px wide the dialog is a full-screen sheet (or a bottom sheet), with the safe-area
  insets as a border in the card's colour (0 until the page sets `viewport-fit=cover`);
- the close control is at least 44 × 44 px;
- with the keyboard open, the dialog fits the part of the screen above it (the visual viewport, for
  a browser that only shrinks that), and the focused field is scrolled into the visible part of
  each scrolling region: below a pinned header, above a pinned footer and above the keyboard, on
  focus and whenever the visible area changes size;
- on a short screen (500 px tall or less, or the keyboard open, whether the browser shrank the
  visual viewport or resized the page) the header and padding are slimmer, `data-shell-aside` text
  is hidden, and the footer is one row (a status line takes its own row when there are two
  buttons or more).
A desktop with a mouse is unchanged, unless its window is 500 px tall or less.

**What the fixture checks.** `web/tests/phone-dialogs.e2e.mjs`: 20 cases (15 dialogs, New list
twice, once typing into a field low in the form, and the terminal's appearance, history, saved
commands and command editor drawers, where the last control in each must also be reachable) at 320 × 568, 360 × 640, 390 × 844 and 412 × 915
upright and 844 × 390 and 915 × 412 sideways, `isMobile` and `hasTouch`, with the page made 3000 px
longer. At rest: the page does not move under wheel and touch scrolls over the body and the header,
the root has `overflow: hidden`, no scrolling part chains, the dialog fits, upright it is the sheet
it should be, Close is at least 44 × 44 px and hit-testable, the main action can be scrolled to and
is hit-testable, and sideways the scrolling part has at least 140 px (and 40% of the screen) and
the footer's buttons share a row when their own widths fit. With the keyboard simulated twice (the
page resized to 55% of its height, and only `visualViewport.height` shrunk to 55%) for each dialog
with a text field: the same, plus the focused field wholly in view and not under a pinned footer or
header. Its own `phone-dialogs` job in `terminal-browser.yml`. Viewports run one at a time so
their terminal renderers do not compete for the browser and CPU on the self-hosted runner;
the connection and dialog deadlines, viewport coverage and assertions are unchanged.
`REET_E2E_ONLY=<regexp>`, `REET_E2E_VIEWPORTS=320x568,844x390`, `REET_DIALOG_SHOTS=<dir>` and
`REET_DIALOG_LOG=1` narrow or explain a run.

**Mutation check.** Each rule was broken in turn, the app rebuilt and the whole fixture run; every
mutant failed it (failures in brackets):
- page lock (192), `overscroll-behavior: contain` (153), full-screen sheet (182), bottom sheet (16),
  44 px close (36);
- scrolling the focused field into view (61), keeping it clear of a pinned footer (4: New list's
  people field), the pinned footer's `bottom: 0` (28);
- fitting the dialog above the keyboard in CSS (30), detecting a keyboard over the visual viewport
  (92), detecting a keyboard that resized the page (2);
- the short-screen flag (49), hiding asides (8), slimmer header, body and footer (8), the one-row
  footer (16), a status line on its own row (2);
- New list without `use:shell` (200).

**Review round 1 (drawers).** Sideways, the short-screen rule raised the terminal drawers' height
limit to the full screen but kept their 76 px top inset, so a tall drawer ran to 466 px on a 390 px
screen and its bottom controls (Save command, Terminal output history) were out of reach. The
short-screen rule now also sets the vertical insets to the visible part (`--shell-top` and
`--shell-bottom`, 0 without the keyboard), so a dialog placed lower moves up. The four drawer cases
failed before the fix (24 problems, sideways at rest and with a page-resizing keyboard) and pass
after; removing the insets again fails them. No other dialog sets its own insets: all of them already
passed the "fits the visible part" check sideways. The fixture's clipping walk now stops at a modal
dialog, since the top layer is not clipped by the page around it (the drawers live inside the
terminal pane, which hides overflow).

**Desktop and tablet.** Every element box in each of the 15 dialogs at 1360 × 900 and 768 × 1024
with a mouse is the same before and after, and so are the screenshots, apart from the preview port
in Machine commands' command text and page-behind noise that also appears between two runs of the
old build. `overscroll-behavior` was first applied everywhere; it changed how dialog text was
painted (128 pixels of anti-aliasing) on desktop, so it is now limited to touch and narrow screens,
as is the pinned footer's `bottom: 0` (it moved New list's buttons 7 px on a desktop). On a touch
screen at those sizes the differences are the intended ones: the close control's 44 px box (and
the 6 px it takes from the title beside a 38 px icon button), the page lock, and New list's pinned
buttons.

**Not checked.** No physical phone, Safari or Firefox; Chromium only, with synthetic API answers
and a simulated keyboard. iOS before 16 ignores `overflow: hidden` on the root, so its page can
still be dragged from outside a scrolling part. Safe-area insets are 0 in the emulator. A page
resized for the keyboard before a dialog opens is not recognised as short until it changes size.

## Agents home shell and Home — 26 October 2026

Built on `6c0f1c1` (PR D, tasks D1–D4). This section records what the fixtures check for the app shell
(top tabs, bottom tab bar, bell, Jump, More) and [Home](terminal-workspace.md#home-and-the-tabs), what an
accessibility scan found, how the rules were mutation-checked, and what was not checked. Everything below ran in
Chromium (`/opt/pw-browsers/chromium`, Playwright 1.64.1) against the production build. Every API answer was
synthetic. Phones and tablets were Chromium's mobile emulation (`isMobile`, `hasTouch`). Nothing was checked on a
real phone, a real tablet, Safari or Firefox.

**Defects found and fixed.**

1. **The logo link was a 26 px target on touch screens** (104 × 26 at 834 px). It is now at least 44 px tall on a
   coarse pointer. The matrix below found it.
2. **Jump's results ran under a phone keyboard.** With the keyboard taking the screen below 400 px, the results
   list ended at 539 px at 320 px wide, so the last results could not be reached. The list's height is now capped at
   the room left in the visual viewport, and every result scrolls into view above the keyboard.
3. **Start an agent's fields were 14 px on phones** (machine, model, folder and prompt), so focusing one zoomed the
   page. The dialog's own `font: inherit` beat the 16 px rule in `app.css`. The dialog and New project now set 16 px
   themselves at 560 px and narrower. New project had the same rule; no fixture opens it on a phone.
4. **Two colour pairs were below AA.**
   - Dark theme, the pressed Liked filter: white on `--heart` (`#ff7a9c`) was 2.47:1. Its text is now `--bg`:
     7.63:1 in dark (`#14110f` on `#ff7a9c`) and 5.57:1 in light (`#f7f6f2` on `#be1f4a`). This also removes a
     literal colour from `App.svelte`.
   - Light theme, `--accent-text` on `--tint` (the numbered steps in Add a machine, the account avatar, hover rows
     in the session sidebar): `#c2410c` on `#fde8d8` was 4.37:1. The light `--tint` is now `#feefe3`, which gives
     4.60:1 (`--ink` 15.14:1, `--muted` 5.94:1). The cost is that a tinted selected state is closer to the card:
     1.11:1 against `--card`, where it was 1.17:1. Most selected states also change weight, border or an inset
     bar, but not all: the Sync scope option and the Hosting skill choice change border and tint only.
   - `theme.test.mjs` now checks `--ink` and `--accent-text` on `--tint`, and `--bg` on `--heart`, in both themes.
5. **A machine whose sync agent is paused was called "online".** It now says "paused", the word Control uses
   (`fleet.ts`), with a grey square dot. A paused machine that stopped reporting says "offline". This applies to
   the sync-agent fallback (single-token and open sign-ins) and beside a health report alike.

**Known gap, not fixed: field and button borders.** `--line-strong` draws the borders of text fields, selects and
`.btn`. Against the surfaces it sits on, it is 1.78:1 (dark, on `--card` `#1a1613`), 1.86:1 (dark, on `--bg`),
1.74:1 (dark, on `--card-raised`), 1.73:1 (light, on `--card` `#fffdf9`) and 1.62:1 (light, on `--bg`). WCAG 1.4.11
asks for 3:1 for the visual boundary of a control that has no other cue. These values are the spec's token table,
and fields also differ from the page by their fill and their placeholder, so changing them is a design decision for
the spec, not this pull request. The focus ring is the accent (`--accent` on `--bg`: 3.63:1 dark, 4.79:1 light;
3.47:1 on the dark `--card`). The tabs and bottom bar draw `--accent-text` (8.28:1 on the dark `--bg`).

**The matrix** (`web/tests/home.e2e.mjs`, "matrix: widths, themes, targets, focus, state words and motion"). It
covers Home and the shell at 1360 px with a mouse, 834 px as a touch tablet, and 390 and 320 px as a phone. Each is
checked in light and dark, switching the system scheme with the profile on "system" and checking that the page
background changes. At each width and theme:
- the page does not scroll sideways, `innerWidth` is the device width, and the visual viewport is not zoomed;
- every visible link, button, summary and Group by option in the header, the navigation and `main` is at least
  44 × 44 px on touch (24 × 24 px with a mouse), and the phone's **Start an agent** is at least 48 px tall;
- every machine names its status in its accessible name. One that is not online shows the word, and the online and
  offline dots differ in border or fill, not only colour. Each In flight row shows its state in words. Needs you
  shows its count as a number.

At each width, the first 30 tab stops each draw a ring: an outline, or an inset shadow on the control, its label or
Jump's field box. With no motion preference a press transition exists, so the check is not empty. With
`prefers-reduced-motion: reduce`, nothing in the header, navigation or `main` has an animation or a transform
transition, and no animation is running.

Other new cases:
- `home.e2e.mjs` "a paused agent that still reports reads paused": a single-token sign-in, a writer and a phone.
- `home.test.mjs` "a paused agent that still reports reads paused, and one that stopped reporting reads offline".
- `phone-layout.e2e.mjs` "Jump search with the keyboard open", at 320 and 390 px. Jump has 80-character unbroken
  session, Project and machine names. The field is 16 px, and the bottom bar steps aside. The eight results end
  above a 400 px keyboard. Each result, scrolled into the list, is at least 44 px tall and inside the screen. The
  page neither scrolls sideways nor zooms.
- `phone-zoom.e2e.mjs` has four new screens: Home, the More list over Home, Jump's results, and Start an agent
  opened from Home. Home has an 80-character machine, session and Project name (`web/tests/helpers/longtext.mjs`,
  `homeExtra`). `/control` keeps its own screen. Every screen is checked at 320, 360, 390 and 412 px, and now
  also checks that every text field is at least 16 px.

**Mutation checks.** Each rule was broken in the source, the bundle rebuilt where a fixture needed it, and the
named check run. Each file was then restored from a copy and compared byte for byte.

| Rule broken | Caught by |
| --- | --- |
| "No reading" for a null CPU (shown as 0%) | `home.e2e.mjs` "missing CPU reads No reading"; `home.test.mjs` |
| "skills in sync" without a check (the unchecked target ignored) | `home.test.mjs` (2 tests). The e2e fixture has no unchecked target, so it passed |
| A worktree figure without a source (added to each card) | `home.e2e.mjs` "no worktree figure without a source" |
| A literal colour in a component (`#ff0000` in `NeedsYou.svelte`) | `theme.test.mjs` "no literal colour in a component" (with a git base) |
| The 16 px field rule removed from `app.css` | `phone-zoom.e2e.mjs`: 576 problems across the account, admin and other screens |
| A session counted in the bell | `home.e2e.mjs` "Needs you says Nothing needs you and the bell shows no badge" |
| A paused agent called online | the new e2e case and unit test |
| No focus ring on the top tabs | the matrix (1360 px, "Home") |
| Jump's results not capped above the keyboard | "Jump search with the keyboard open" (before the fix) |
| A stray colour token in a palette block, or the old light `--tint` | `theme.test.mjs` "app.css matches TOKENS", "every text pair passes AA" |
| The `.woff2` registration removed from `embed.go` | `TestPackageRegistersTypesTheHostMayLack` |

**Test fixes from earlier reviews.**
- `theme.test.mjs`'s literal-colour check needs a git base. The terminal-browser CI job now checks out the full
  history (`fetch-depth: 0`), so the check diffs the branch against `origin/main`. Without a base (a shallow clone,
  or a fork with no `origin/main`), the test prints "no git base … so only Logo.svelte was checked" and still
  passes. The image and release workflows still clone shallow, so they check `Logo.svelte` only.
- "app.css matches TOKENS" now also fails on a colour token that a palette block sets but `TOKENS` does not list.
- The `.woff2` type test no longer depends on the host: the registration is checked directly, because a host with
  `/etc/mime.types` serves `font/woff2` without it.

**Accessibility scan.**
- **Setup.** `axe-core` 4.10.2 was installed with `npm` in a temporary directory outside the repository. Nothing
  was added to `package.json` or the lock file, and the script is not part of the repository. The scan is not a
  CI gate.
- **How it ran.** Through Playwright, with the `wcag2a`, `wcag2aa`, `wcag21a`, `wcag21aa` and `wcag22aa` rule
  tags, at 390, 834 and 1360 px in light and dark. The 390 and 834 px runs were touch emulation. Each scan
  waited 700 ms first. It ran after the fixes above.
- **States.** Six per width and theme, 36 scans in all:
  - Home (writer) and Home for a viewer;
  - the bell's panel open;
  - Jump with results;
  - More (the bottom sheet at 390 and 834 px, the account menu at 1360 px);
  - Start an agent opened from Home.

  Dialogs were scanned on their own. Every other state was scanned as the whole page.
- **Violations.** 2, both `target-size`, both on Jump's results at 390 px (light and dark). An In flight row under
  the open results list is "partially obscured" and has 4.8 px of space to its neighbour. The row is covered by
  the open list and cannot be reached until the list closes, so this was not changed.
- **Incomplete.** Axe reported `color-contrast` as "incomplete" (it couldn't decide) in 24 of the 36 scans, 192
  element results in all. The reasons were:
  - the background is overlapped by another element (134);
  - it is partially obscured (28);
  - the content is too short to decide (24);
  - the element partially overlaps others (6).

  These results include the Add a machine tile, Jump's results over the page, and the dialog and account menu
  text. I did not review them one by one. Contrast is shown only for the token pairs `theme.test.mjs` computes,
  not for every element on the page. Nothing else was incomplete.

**Runs.** These ran against the production build with the preview server:
- `npm run check`: all unit tests pass; svelte-check reports 0 errors and 0 warnings.
- `go vet ./...`.
- `go test ./web ./internal/api`.
- Every fixture in `.github/workflows/terminal-browser.yml`, plus `phone-zoom`, `phone-dialogs` and `home`.

Local times:
- `home.e2e.mjs` takes 24.6 s, which was 20 s before this change. It now runs in the `phone-zoom` job, not the
  terminal-browser job.
- `phone-zoom.e2e.mjs` takes 33 s, which was 29 s.
- `phone-layout.e2e.mjs` takes 5.8 s, which was 5 s.

**Not checked.**
- No real phone, tablet, Safari or Firefox. Every check above that names a phone or a tablet was Chromium's mobile
  emulation, with a simulated keyboard (a replaced `visualViewport`). Safe-area insets are 0 in the emulator.
- No screen reader. Whether the status words, the live sentences or the bell's count are announced was not heard.
- Landscape phones were not in the matrix.
- The contrast of every rendered element was not measured. The tinted selected states were not compared by eye
  after the `--tint` change.
- No live machine, agent CLI, production service or deployment was involved, so nothing here shows a machine
  reporting, a session starting or a sync check running.

## Folder-project rail — 27 October 2026

PR B, task B6, on top of `d52c8d1`. Home's rail now lists folder projects, Add opens the folder browser, and the
Projects page is retired. The mock-up is `docs/design/agents-home/Main.dc.html` (desktop) with
`ref-home-desktop.png`; `Tablet.dc.html` and `PhoneHome.dc.html` draw no rail on Home (it lives on the Sessions tab,
PR H), and `PhoneRail.dc.html` is PR H's. Fidelity audit item P-3 (rail) is folded into this task. Rendered in
Chromium against the production build with synthetic answers shaped like the mock-up: machines Elitebook, Server
and Desk; projects reet, jiggered, zoomies-platform (`develop`), wireguard.sh and dynamicweb; four sessions, three
in reet and one in zoomies-platform, each in a worktree. Boxes from `getBoundingClientRect`, type and colour from
`getComputedStyle`; dark and light. Nothing was checked on a real phone or tablet, Safari or Firefox.

**1440 × 900 (desktop): matches, with the deviations listed.**
- Column: the rail is 301 px (272 px cards inside 14 px padding and a 1 px rule, as the audit's R1 measured the
  reference); its rule is at x = 300 in `--line-soft`, and the main column's first card starts at x = 325, as drawn.
- Heading row at y = 79: "PROJECTS" 600 11 px Plex Sans, .09em, `--muted`; **Add** 66 × 30, radius 8, 13 px / 500,
  border `--line-mid` (`#3d342d`, the new token, light `#d4cfc4`) with the 14 px plus.
- Cards: x 14–286 (272 wide), first at y = 121, 12 px apart (R4), 62 px tall against the drawn 61 (the machine tag's
  1 px padding and border make row one 18.3 px against 18.2; R5's 69 px is gone with line-height 1.3 on the rail).
  Fill `--card`, border `--line`, radius 11, padding 10 × 12. Row one: the repository diamond (14 px, `--repo`) or a
  folder icon, the name 600 14 px with an ellipsis, the machine tag on the right (11 px `--muted`, 1 px `--line-mid`,
  radius 99, padding 1 × 8) (R2). Row two, 12 px with 10 px gaps: the base branch in Plex Mono, the state in its
  colour ("3 running" in `--good`, "idle" in `--muted`, "machine offline" in `--warn`), and the worktrees in use
  right-aligned (R3).
- Foot: the 16 px monitor icon, gap 10, padding 10 × 12, dashed `--line-mid`, radius 11, 13 px `--muted`, "Folders are
  browsed live on the machine" (R9), at the foot of the column.
- Side by side with the reference (`cmp-rail.png` in the task's scratchpad): same columns, rows, type and colours.

**1239 × 900 and 1100 × 900 (collapsed): the 56 px strip** runs the full height (R12: `min-height` on the strip), with
Add, **Open the project rail** and one 44 px wide button per project named in full ("reet, Elitebook, main, 3 running,
3 worktrees in use"). In place, each shows its initial, its base branch (10 px mono, cut at 40 px), an 8 px repository
diamond, a 7 px running dot and the worktrees in use as a 15 px count on its corner. Open the project rail carries a
dot when a migration note or folders are waiting (named in words) and opens the full rail as a 301 px panel over
the page, where every card menu, note Dismiss and the waiting-folders prompt are. The panel is managed: it starts where
the strip is on screen (so a scrolled page leaves no gap above it), Tab and Shift+Tab stay inside it, the toggle is
named "Close the project rail" while it is open, and Escape, its Close button or the toggle gives focus back to the
toggle. The chosen project's strip button carries `aria-current`. Fix round 1 and the final fix round of B6;
`home.e2e.mjs` "collapsed strip reaches every rail action by keyboard" at 1239 and 1100 px.

**834 × 1112 (tablet) and 390 × 844 (phone): the rail sits under In flight**, as the plan's B6 tweak says, until the
Sessions tab takes it (PR H). It keeps the desktop cards at full width (786 and 358 px), 62 px tall, with "Projects"
as a 21 px Fraunces heading like In flight's, and the card menu button always shown at 44 × 44 px on touch.

**Fleet card.** The worktree figure joins the skills line ("3 worktrees in use", 12 px `--muted`, gap 12, as the drawn
"N worktrees · skills" row). With four machines at 1360 px the four machine cards still fit (220 px each, x 325–1247)
with the Add tile scrolling as before; the figure adds no height (the skills line already wraps there).

**Deviations, each with its reason.**
1. *"3 worktrees in use" where the mock-up says "3 worktrees", and nothing at 0 on a card (the mock-up says "no
   worktrees").* No record says which worktrees reet made and has not removed: the session listing has no removal
   record. The figure counts only worktrees live sessions are in, says so, and claims nothing when there are none
   (R12: no figure without a source). The fleet card does say "no worktrees in use", which is true of live sessions.
2. *No chosen card colours (`#201813` / `#6a3b22`).* Choosing a card sets the launch bar's project, which PR E brings;
   a card named by `/?project=<id>` is marked with an `--accent` border and `aria-current` until then.
3. *No "needs sign-in" or "waiting" state.* Those need the attention signal (PR G, deferred); the states are "N
   running", "machine offline" and "idle".
4. *The card menu button (⋯).* The mock-up draws no control, but the spec gives each card a menu. With a mouse it
   shows on hover or keyboard focus (26 × 26 px, top right, over the tag); on touch it is always shown at 44 × 44 px
   and the card keeps 56 px on its right for it.
5. *The base branch shows only when the project has one.* The drawn "main" is the project's own branch; a project
   that uses the repository's default has none saved, and reet does not invent one.
6. *Rail under In flight on tablet and phone.* The tablet and phone mock-ups put the rail on the Sessions tab (PR H);
   until then the plan places it under In flight so projects stay reachable.
7. *The one-time migration note and the "remaining saved Projects" prompt* are spec copy the mock-up's frame does not
   show; they sit inside the card and above the list, in the rail's own type.
8. *Light theme.* The mock-up is dark only; light uses the tokens' light values (`--line-mid` `#d4cfc4`).
9. *The collapsed strip's panel.* The mock-up draws the strip as initials only and has no way to manage projects at
   that width. The rail is now the only place to manage them, so the strip gains **Open the project rail**, which shows
   the full rail as a panel over the page (the least invasive fit for 56 px: one button, the full rail's own controls),
   and each project button shows its branch and worktree count in place as the plan's B6 tweak asks, at 10 px (the full
   values are in the button's name and tooltip).

**What the fixtures check.** `home.e2e.mjs`: "rail lists folder projects with their menu" (the card's words and
icons, 301 px, choosing a card starts in its folder with its project id, the menu's items and keys, Move down with
the versions read, Edit saving only what changed, Remove from reet after a confirmation, the 56 px strip), "worktrees
menu lists recorded worktrees with Check and remove", "Add opens the folder browser", "migration note shown once",
"remaining saved Projects come in when asked", "worktree figure counts only worktrees in use", "a slow refresh does
not drop a just-added project", and the existing layout and matrix sections with the rail under In flight at 834, 390
and 320 px (44 px targets, focus rings, no sideways scroll, reduced motion). `projects.e2e.mjs` (now in the
`phone-zoom` job): the redirects with the one-time note, the old id resolved to its folder project, the read-only
run in Activity with Check and remove, and no runs for a viewer. `navigation.e2e.mjs`: "Projects no longer under
More". `add-project-edit.e2e.mjs` (its own step in the `phone-zoom` job): the stale edit reload, branch suggestions
on retyping, a failed branch read retried, and a filter typed while a folder opens. `phone-zoom.e2e.mjs`: the rail's
menu, the Edit sheet and Runs from Projects at 320–412 px, and the Add project sheet now opened from Home.
`phone-dialogs.e2e.mjs`: Add, Edit, Worktrees, Remove from reet and the old run's Remove worktree, at six screens.


## Agents Home — catalogue and chrome, 27 October 2026 (PR C)

Synthetic API answers, Chromium on Linux. The fixture uses three machines (studio, server, desk), five folder projects and five sessions; the session listing includes historical Cursor Agent and Cline sessions and a session without a tool. No agent program is started. `web/tests/shell-fidelity.e2e.mjs` runs in `phone-zoom`, adding no fixture to `terminal-browser`.

The chrome was compared visually with `ref-home-desktop.png` and the `Main`, `Tablet` and `PhoneHome` drawings at 1440×900, 834×1112 and 390×844. The desktop keeps the logo at x=24, width 120; tabs start at x=172; Jump is 326 wide; the avatar is a 36-pixel disc; the top bar is 60 pixels plus its rule. Tablet keeps the 64-pixel bar, 120-pixel logo and 20-pixel gaps. Phone keeps the 56-pixel bar and 64-pixel bottom tabs, the unbordered bell and 22-pixel icon. Dark and light palettes retain AA contrast for avatar initials. Coarse-pointer account and bell targets remain at least 44 pixels. Home has no site footer below its dock, and its compact line height is local; paragraphs retain 1.55.

Cursor Agent and Cline labels use catalogue names in the In flight subtitle, including historical sessions whose preset is currently disabled. Missing tool metadata adds no agent label; an unknown id is ordinary escaped text. Fleet OS labels use the reported platform and optional version only: Linux, macOS or Windows, with no invented distribution or version. The version can truncate within the card instead of widening the page.

Residual differences are explicit: tablet and phone keep the existing Jump and account access, group controls and the current-tab marker pending the owner-call items recorded in `docs/design/agents-home/fidelity-audit-1.md`. Fleet card CPU/status layout, the grouped rows, Needs you layout and the single-button launch dock remain the existing shell until PR E's agreed polish and launch bar; attention stays an honest empty state. This check is not a claim that the whole Home matches the finished drawing. No real phone or Safari run was performed, and this slice adds no new axe result.

Validation: the screenshot-and-metrics matrix passed in both themes at 1440, 1239, 1100, 834, 651, 390 and 320 pixels (14 cases). It checks page width, the chrome geometry, reported OS version, the two longer agent names and phone target sizes. Extra desktop/tablet boundaries guard the spaces between breakpoints. The final assertion run also checks that visible header controls remain within the viewport and never overlap. Local artifacts are `work/c-polish/home-{dark,light}-{width}.png` and `work/c-polish/metrics.json`; they are scratch evidence, not product data. Theme tests: 10 passed; Home pure tests: 22 passed; Svelte diagnostics: zero errors and warnings. A missing avatar-surface test, missing OS-version propagation test and absent tool-label browser test were each observed failing before implementation. A white avatar-surface mutation fails contrast checks; the source was then restored byte-identically.

## Agents Home — launch bar, 27 October 2026 (PR E, task E2)

Synthetic API answers, Chromium on Linux. The fidelity fixture is shaped like the mock-up: machines studio, server and desk (all ready, with launch, worktree, branches and agents-v2), projects reet (studio, `main`, with a starter prompt), site (server, `develop`) and notes (desk, `main`), and five sessions, the newest Claude Code with sonnet in a worktree of reet. The bar therefore opens on "Run Claude Code with sonnet on reet at studio from main in a fresh worktree", the mock-up's sentence. No agent program is started.

The shipped Home was rendered at 1440×900, 1360×800, 834×1112 and 390×844 in dark and light and compared with `Main.dc.html`, `ref-home-desktop.png`, `Tablet.dc.html` and `PhoneHome.dc.html`. Measured: on a desktop the bar is 1091 px wide at x=325, 18 px above the foot, 118 px tall (the drawing's is about 116), with the 16 px prompt row (padding 14/18/8) over the sentence row, a 40 px Start with a 10 px radius and the `Ctrl ↵` hint, and Approvals *Ask me | YOLO* at the right of the sentence. On a tablet the bar is 135 px tall with a 44 px Start without the hint and the segments without the "Approvals" word, as drawn. On a phone it is a one-line prompt, a round 48 × 48 Start and one summary line with **Change** above the tab bar. At 1360×800 and 834×1112 the bar is sticky, so In flight, Needs you and the rail scroll under it.

Deviations from the drawings, each with its reason:

- The key hint is drawn at full strength, not 80%: at 80% it fails AA on the accent (axe `color-contrast`).
- The machine word is bold without the dashed underline and is not a button while a project is chosen: the machine follows the project (R18). It is a slot only for *Home folder on…*.
- The dashed underline uses `--line-deep` and the selected segment `--line-soft`. The drawing's `#6b5f54` and `#2e2822` are not theme tokens, and the components use tokens only.
- Rows the drawing does not show appear only when their state does: the **Use the starter prompt** chip and the secrets note (R2 and the prompt rules), the read-only "Works in the checkout on main." line, and the status line ("Starting Claude Code on studio…", refusals, why Start waits).
- The *YOLO* half opens the confirmation dialog; when the account setting is off it is disabled with "An owner or admin can allow YOLO for this account in Settings." as its description.
- On a tablet the sentence is the drawing's, "Run Claude Code on reet at studio from main", with no model or worktree slot inline (owner ruling, 27 October). A **Change** button after the sentence opens the phone's Change sheet, where model and worktree are chosen; the drawing has no such button, and without it neither could be chosen.
- On touch each slot is a 44 × 44 px target. The extra width hangs into the gaps beside the word (negative side margins), so the words keep the drawing's spacing.
- On a phone, Start is 48 px (the spec and plan) rather than the drawing's 44. The summary line wraps rather than ending in an ellipsis (PR E tweak: it wraps without pushing Start off the screen at 320 px). The Change sheet ("Change the launch": slot rows, Approvals, Done) is not drawn, so it follows the spec's text.
- The spec's "Titled “…”" preview shows under the prompt while it has text, in the row with the secrets note. It is not in any drawing.
- On a phone with the prompt's keyboard up, both the top bar and the tab bar step aside (the spec's keyboard-open rule); Jump keeps the top bar.
- Unchanged by this task: the rail's chosen-card style (accent border), the fleet cards and the In flight rows. The rail now marks the project the sentence names, as the drawing does.

Accessibility: axe-core 4.10.2 (installed outside the repository), WCAG 2.0/2.1 A and AA plus 2.2 AA. It ran in 26 states: each width and theme, with a slot list open on desktop and tablet, and with the Change sheet and the Agent sheet open on a phone. The results:

- In the first pass every state was clean except the tablet default view, where `target-size` flagged a rail card's menu button partly under the docked bar before the page was scrolled.
- Fix round 1: Home's page keeps `scroll-padding-bottom` equal to the bar's height and offset, so a control that takes keyboard focus is scrolled clear of the bar (WCAG 2.4.11; checked by Tabbing to the last rail card menu at 834×1112 and the last In flight row at 1360×800). The tablet bar is also one row shorter. A re-run at 1440, 834 and 390 in both themes, with the Change sheet open at 834 and 390, is clean. A pointer target can still sit partly under the bar at some scroll positions, as under any docked bar.
- The key-hint contrast finding was fixed, as described above.

Validation:

- `web/tests/launch.e2e.mjs` covers 18 cases. It passed four runs in a row, and every case was seen failing against the previous build first. Fix round 1 added: the Change sheet with a mouse at 390, 600 and 834 px; the tablet sentence; Start waiting for the machines; focus never hidden under the bar; the title preview; the profile read failing or never answering; the top bar stepping aside.
- `home.e2e.mjs` has been reworked for the bar, including "no Start an agent button on Home".
- `projects.e2e.mjs`, `phone-zoom.e2e.mjs` (the Change sheet replaces the Home dialog), `shell-fidelity`, `navigation`, `start-agent` and the rest of the browser suite pass.
- `npm test` passes all 340 tests, and Svelte diagnostics report zero errors or warnings.

Nine mutations of `LaunchBar.svelte` were each caught by their fixture, and the file was then restored byte-identically:

- Retry with a new request.
- Plain Enter sends.
- The starter prompt fills itself.
- The bar is not locked.
- The prompt is stored.
- The chrome is never told about the keyboard.
- The last launch is ignored.
- An unready project is offered.
- The Change sheet loses its rows.

Fix round 1 added ten more, each caught by its new case and restored byte-identically: lists open as popovers behind the Change sheet; Done ignored while a list is set; Start allowed before the machines are read; the tablet sentence shows model and worktree; touch slots spread the words; no scroll padding; no title preview; the top bar stays; the profile read never gives up; list fields at 15 px with a mouse at 600 px.

No real phone or Safari run was done.

## Agents Home — Start in several projects, 27 October 2026 (PR E, task E3)

Synthetic API answers, Chromium on Linux. The fixture is shaped like the mock-up: machines studio, server and desk (ready, with launch, worktree, branches and agents-v2), projects reet (studio, `main`, blue), site (server) and notes (desk, not a repository), one Claude Code session running in reet. Select was turned on from the rail heading's menu and all three were chosen; then a start was made whose run answers reet and notes started and site failed with the session limit. Rendered at 1440×900, 834×1112 and 390×844 in dark and light and compared with `Main.dc.html`, `Tablet.dc.html`, `PhoneHome.dc.html` and `ref-home-desktop.png`. No drawing has Select or the status sheet, so both are built from the drawings' rail cards, tokens, type and spacing and the Change sheet's card.

Measured and seen: the cards keep their size (at least 44 px tall, the drawing's padding and 11 px radius); a chosen card has the accent border and a filled tick box where its menu button was; the heading row gains a ⋮ button (30 × 30 with a mouse, 44 × 44 on touch) before **Add**; under the heading a line says how many are chosen ("3 chosen.") with **Done**. The sentence reads "Run Claude Code with sonnet on 3 projects at each project's machine from each project's default in a fresh worktree" (E1's words), with the project and branch words bold but not buttons. On the 56 px strip (1100 to 1239 px) the minis are checkboxes and an accent pill under the toggle shows the count. At 320 px with a long project name the summary wraps and Start and every card stay on screen, with no sideways scroll (tested).

Deviations, each with its reason:

- Select, its ⋮ heading button and its menu (**Select projects** / **Stop selecting**), the count line and **Done**, the tick boxes and the strip's count pill are not drawn: the spec names Select (heading menu, long press on touch) without a drawing. Built from the rail's own tokens and sizes.
- The status sheet ("Start in several projects": "2 of 3 started", the started-means note, one row per project with **Open** or **Retry**, **Done**) is not drawn. It uses the Change sheet's card, a bottom sheet on the shared dialog shell. "2 of 3 started" counts only members the controller says started (a removed worktree's member did start); there is no progress bar or percentage (R10).
- In Select mode the cards' ⋮ menus are hidden, so a press on a card only ticks it.
- The project and branch words are fixed while several projects are chosen: the projects come from the rail and each keeps its own base, so neither is a choice in the bar.

Accessibility: axe-core 4.10.2 (outside the repository), WCAG 2.0/2.1 A and AA plus 2.2 AA, in Select mode with three chosen and with the status sheet open, at 1440×900, 834×1112 (touch) and 390×844 (touch), dark and light: 12 states, all clean.

Validation: `launch.e2e.mjs` gains "select three projects and start; one fails and retries" (a lost reply sent again identically, one run request and no session create, the sheet's count, Open and Retry), "select on touch, at 320 px and on the strip" and "a rail card applies the project defaults and offers its starter prompt"; the first two were seen failing before the change, the third passed on E2's code. The file passed four runs in a row; home, projects, phone-zoom, shell-fidelity, navigation, phone-layout, start-agent, phone-dialogs, empty-states, add-project, add-project-edit, terminal-workspace, readiness, first-run, public-workspace and control pass. No real phone or Safari run was done.

Fix round 1 (review of fb4d16f): the bar now follows the rail's selection whenever it is free, so a selection changed while a kept request locks the bar, or made before the bar's first choice, is applied as soon as it can be. A run whose sheet is closed while a member waits or failed leaves a **Show run status** chip under the prompt (not drawn; the Change sheet's chip style). **Done** in the rail gives focus to the heading's ⋮ button. A start refused for speed (429) keeps its request, and the bar words every refusal of a start in several projects in that start's own sentences. axe (same tool and rules) is clean at 1440, 834 and 390, dark and light, in Select mode, with the sheet open and with the chip shown: 18 states.

## Agents Home — Sessions page, 28 October 2026 (PR H, task H1)

Synthetic API answers, Chromium on Linux. The fixture is shaped like the mock-up's phone Sessions screen (`PhoneRail.dc.html`): machines studio and server reporting and desk not reporting; projects reet (studio), site (server) and notes (desk); six sessions: three in reet (two running Claude Code sessions with sonnet in worktrees, one exited Codex session), a YOLO session in site, a Codex session in notes, and an ended plain shell on studio with no project. `/sessions` was rendered at 1440×900, 834×1112 (touch) and 390×844 (touch) in light and dark and compared with `PhoneRail.dc.html` (the phone screen, which the spec also uses at tablet width) and, for the shell around it, `Main.dc.html` and `Tablet.dc.html`. No drawing shows the list at desktop width, so it is the phone screen's parts in a 960 px column.

Matches the drawing: 56 px header row with the 44 px back chevron (tablet and phone) and the 44 px **New** primary button (radius 10); the 44 px search field (radius 10, card fill, 16 px glass, "Search sessions", 16 px text); the Project | Machine | State switcher (radius 10, 14 px, about 44 px segments, the chosen one filled and 600); group headers with the 14 px diamond in `--repo`, the name at 600 and the machine pill (12 px); group cards (radius 13, card fill) with rows at least 52 px tall (padding 6px 14px, gap 12, 9 px dot, 15 px title with ellipsis, 12 px muted age); the *PROJECTS · 3* label (11 px, 600, .09em, uppercase) and **Add a project** (44 px, bordered, radius 10, 500).

Deviations, each with its reason:

- The site's slim top bar (logo, search, bell, account) stays above the screen's own header on a phone and tablet, and the bottom tab bar on a phone: they are the shell (PR D). The drawing's screen has its own header only.
- **Filters** (a 44 px bordered disclosure under the switcher, "Filters · N on" when set) and its State, Agent, Machine and Sort selects, YOLO only and Worktree only, and **Clear filters**: the spec's Sessions page requires them; no drawing has them. Sort offers the sessions panel's saved custom order (spec: "the existing custom order … stay as options under filters"); the per-session colours are not drawn on this page (they remain in the workspace panel).
- Each row also has a ⋮ actions button (44 px) and the state word in its tone (status in text as well as colour, the accessibility rules). At 1440 and 834 px a row also shows the spec's `agent · model · branch` line and the YOLO and worktree badges; on a phone the agent line and the worktree badge are left out so the title stays readable as drawn (YOLO stays).
- Groups follow Home's grouping (R-H check in the fidelity audit): project groups by name, then "Other on \<machine\>", so notes comes before reet; the drawing lists reet first.
- The project cards below *Projects · N* are simple 48 px cards (colour stripe, name, machine) that open the project on Home. The full rail card (state words, worktrees, menu, Select) moves here in H3; until then the Sessions page shows the list in this smaller form.
- An offline machine's group says "desk is offline" in the warn tone under its header; its rows say "Running · last known" (read out, not drawn, on a phone). Not drawn; the spec's States list.
- No hover card on the rows (the workspace panel and In flight keep theirs).
- Fix round 1: each row carries its colour (the sessions panel's choice, else the project's) as a 3 px edge strip and a small named badge ("Green"; on a phone the name is read out, not drawn), and Filters gains Colour. The header gains **Saved commands** (owner ruling; "Commands" on a phone, icon only under 375 px), which opens the account's command library without a session. "Checking…" shows on every read over the last known list (not a live region, so a 15-second read is not announced). None of these are drawn.

Accessibility: axe-core 4.10.2 (outside the repository), WCAG 2.0/2.1 A and AA plus 2.2 AA, at 1440×900, 834×1112 and 390×844, light and dark, with the list, with Filters open and with a row's actions menu open: 18 states, no violations and no incomplete results. Fix round 1 re-ran them with colours set, plus the Saved commands library open: 24 states, no violations; the 6 library states each have 1 incomplete (`color-contrast` on 3 nodes behind the modal backdrop, which axe cannot measure).

Validation: `web/tests/sessions.e2e.mjs` (page, search matches branch and machine, filters combine, actions menu by right-click and Shift+F10, offline machine group sentence, rows at least 44 px on touch at 390 and 834 px, a failed refresh keeping the list, empty states) passed four runs in a row and was seen failing before the page existed; `navigation.e2e.mjs` gains "/control and /terminals redirect keeping the query" and "Control no longer under More". It runs in the `phone-dialogs` CI job.

## Agents Home — session screen, 28 October 2026 (PR H, task H2)

Synthetic API answers, Chromium on Linux, the Sessions page fixture (studio and server reporting, desk not; reet, site and notes; six sessions) with a sync record that makes studio's skills line "skills in sync · checked 3 min ago" and a worktree status of three changed files, as the mock-up lists. `/sessions?agent=a1&session=…` was rendered at 1440×900, 834×1112 (touch) and 390×844 (touch) in light and dark, with four tabs open and the second raised (desktop and tablet), and compared with `Session.dc.html` / `ref-session-desktop.png`, `Tablet.dc.html` and `PhoneSession.dc.html`.

Matches the drawing: tabs 36 px with 9 px top corners, an 8 px state dot and 14 px title, the current one raised on the page background with the + (40 px) after them; the header row 62 px, 28 px in, the title in Fraunces 21 px 600 over a 13 px muted `agent · model · started …` line; the state pill (30 px, radius 99, 8 px dot, 13 px 500, tinted from its tone token); **Chat | Terminal** (radius 9, 7×16 px segments, the chosen one on `--line-soft` at 500); the context panel 340 px on `--bg-sunk` with a `--line-soft` edge, 20 px padding and 18 px between sections, each a 11 px 600 uppercase .09em label over a card (radius 11, 12×14 px padding, 13 px): *Where it's working* (label left, value right, branch and worktree in mono, worktree muted), *Changed files* with the count right of its label and 12.5 px mono rows 9×14 px with a `--line-soft` rule, *Skills on this machine* (✓ in `--good`, line, muted Manage), *Decisions in this session*.

Deviations, each with its reason:

- The sessions panel (left) and the workspace toolbar stay: the panel is how another session is opened in this browser tab (R20's tabs gather there) and its tests and behaviour are #233's. The tabs sit in the toolbar's row instead of a 46 px strip of their own, so the terminal keeps the height `terminal-workspace` holds it to (the usable-height rule must not regress).
- The context panel docks beside the terminal only with 1100 px of room for the screen (at 1440 with the panel docked at 280 px it does; at 1360 it is behind **Details**), not by the window's width alone: with the sessions panel docked, a 340 px panel at 1360 would leave the terminal under 60 % of the workspace. Theatre view also puts it behind Details. Over the terminal it has its own **Close details** (it covers the header's Details); Escape closes it too.
- The conversation column is the live terminal pane, unchanged, with its own header (title, host, Live, Disconnect, Manage) and toolbar: the spec's Program 1 conversation. The chat view, plan checklist, edit card, decision card and composer were Program 2 (R21). Since the structured chat slice, **Chat** is enabled for a structured OpenCode session; a shell keeps Chat disabled with "Chat is for a structured OpenCode session." (tooltip and accessible description). The plan checklist and decision cards beyond the approval card are still not built.
- **Approvals: Ask me** (or YOLO) is the first item of the pane's footer, not a composer's footer: there is no composer until Program 2.
- The state pill uses Home's state words ("Running", "Exited 0", …) with their source ("From the session's state") in its tooltip and read out; the drawing's "Waiting for you" needs the attention signal (PR G, deferred). No step count or progress bar (R10).
- Machine line: "studio ● online" from the health report (offline, reconnecting or "no report yet" otherwise); the drawing's machine name is the example's. A session outside a worktree says Branch "Not recorded" and Worktree "the checkout": the listing records a branch only for a worktree session.
- Changed files: paths without +/− counts (R19, no data source until Program 2), at most 20 with the total, "and N more not listed.", a **Refresh** button (spec); a session outside a worktree says "Only sessions in their own worktree list changed files."
- Skills: the fleet card's line ("skills in sync · checked 3 min ago", "N skills out of date" or "Not checked"); the drawing's "12 skills in sync with your list" needs a skill count the sync record does not give. **Manage** opens that machine's comparison (`/machines?view=compare&machine=<host>`): Skills has no machine filter.
- Decisions: "Asked in the terminal." (or the YOLO line with a link to Activity, which has no audit filter yet); the drawing's Allowed/Waiting rows are Program 2's decision events.
- The header adds a ⋮ actions menu (spec: Rename, Theatre view, Copy branch, End session or Remove from history, Check and remove worktree) and, under 1100 px of room, **Details** (44 px). A copied branch says so in a status line under the header.
- Tablet (834): the sessions panel stays docked beside the screen (Keep open is on by default from 768 px), so the tabs are narrow and the header wraps its controls under the title; the Details side sheet's final form is H3.
- Phone (390): one slim header (title, project · machine, state pill, Details, ⋮) as `PhoneSession.dc.html` draws it; no tabs, no Chat | Terminal, no Approvals line; the header steps aside with the keyboard up and when the phone is held sideways. The phone layout proper is H3.

Accessibility: axe-core 4.10.2 (outside the repository; `REET_AXE=<axe.min.js>` in the `screens` section), WCAG 2.0/2.1 A and AA plus 2.2 AA, 1440, 834 and 390 px, light and dark, with the screen, with Details open (834 and 390) and with the actions menu open: 16 states, no violations. Every state has 2 incomplete results: `aria-prohibited-attr` on the pane's existing `.terminal-toolbar` (an `aria-label` on a plain `div`, unchanged since #233) and `color-contrast` on 7–34 nodes axe cannot measure (icon-only buttons and dots, the xterm rows, and with Details open the nodes behind the panel).

Validation: `web/tests/sessions.e2e.mjs` gains "opening a row adds a tab; closing a tab never ends the session", "ninth tab drops the oldest", "context panel shows machine, project, branch, worktree", "changed files fetched once and on refresh", "Chat is disabled with its reason" and "YOLO session shows its decisions line", each seen failing before the screen existed, and passed four runs in a row; `launch.e2e.mjs` gains "arriving from a session tab focuses the prompt". `terminal-workspace.e2e.mjs`'s position checks allow the session header (at most 104 px) above the pane; its 60 % screen-height check is unchanged and passes.

Fix round 1 (H2 review): the context panel is reached by keyboard alone. In the DOM it now comes after the header and before the terminal (one grid: beside the terminal in the right column, or as a sheet in the terminal's own cell below the header, so it never covers Details or ⋮). Details moves focus into the sheet (Close details first), Tab and Shift+Tab go round the sheet's controls, and Escape or Close details return focus to Details. Tabs that left the listing leave the strip; tab links are 44 px on touch; a strip that overflows fades at the hidden edge and keeps the current tab in view; the status line under the header is always rendered so its first message is announced; a paused machine reads "paused" in the warn tone. New `sessions.e2e.mjs` cases: "context panel by keyboard" (1440, 834 and 390), "a tab whose session left the listing", "tab strip on touch", "copy branch is announced", "a paused machine is not shown as online". axe 4.10.2, the same 16 states: no violations; incompletes as before (`aria-prohibited-attr` on the pane's toolbar, `color-contrast` on 7–32 unmeasurable nodes).

## Agents Home — tablet and phone layouts for sessions, 28 October 2026 (PR H, task H3)

Synthetic API answers, Chromium on Linux. Fixtures shaped like the mock-up: studio and server reporting, desk not; reet, site and notes; the session screen with three changed files. Rendered at 1440×900, 834×1112 (touch), 390×844 (touch) and 320×700 (touch), light and dark, with the phone keyboard simulated (the visual viewport at 55 % of the height) at 320 and 390 px and with the phone held sideways (844×390). Compared with `Tablet.dc.html`, `PhoneHome.dc.html`, `PhoneRail.dc.html` and `PhoneSession.dc.html`.

What changed and matches the drawings:

- **Phone and tablet Home** have no project rail any more (as `Tablet.dc.html` and `PhoneHome.dc.html` draw them): machines, Needs you, then In flight, whose rows open the session screen and keep their height (60 px tablet, 56 px phone) with the words the session header's pill uses. The launch sentence's project slot and its Add a project stay.
- **Sessions screen on a tablet or phone** (`PhoneRail.dc.html`): under the groups, the full project rail: `PROJECTS · N` (11 px 600 uppercase .09em, muted) with a 44 px **Add a project** (15 px 500, `--line-strong` edge, radius 10), then the rail's cards (state in words, ⋮ menu, Select or a long press). A card or New session here opens Home's launch bar on that project; **Start in these on Home** (48 px, accent) hands two or more chosen projects to it in the address (`/?projects=<id>,<id>`, ids only). A desktop keeps the simple cards (Home has the rail there).
- **Phone session screen** (`PhoneSession.dc.html`): the slim header is back (44 px), title (15 px 600, cut short with its full text in the title), `project · machine` (12 px muted), the state pill (28 px), Details and ⋮, 52 px tall; the toolbar's own arrow gives way. With the keyboard up for the terminal the top bar steps aside (`keyboardChrome`, focus `session`), the slim header stays at the top, and the pane ends at the keyboard; the field is inside the visual viewport; no sideways scroll at 320 or 390 px.
- **Tablet session screen**: Details opens the context panel as a 340 px side sheet along the right edge, from under the header to the foot of the screen; the header, tabs, toolbar and sheet targets are 44 px on touch.

Deviations, each with its reason:

- Phone session, keyboard up: the slim header is 44 px tall while typing, not 52 px: the 8 px keep the keyboard-open rows at 24 (390×844, before and after; the usable-height rule must not regress). The pane's own header steps aside instead, since the slim header names the session.
- Phone session: the terminal pane (its toolbar row with Show sessions, and the extra keys) stands where the drawing has the conversation, the decision card and the composer: Program 2 (R21). The pill says "Running", not "Waiting": the attention signal is PR G.
- Phone session, keyboard down (not drawn): the slim top bar (logo, search, bell, More, account) and the workspace toolbar (+, Show sessions, New, Help) stay above the header; the bottom tab bar is not shown on the session screen, so the terminal keeps its rows (13 sideways, 24 with the keyboard up). Held sideways the slim header gives its rows to the terminal and the toolbar keeps its back arrow.
- Sessions screen rail: the heading has the rail's 44 px Projects menu (Select projects), which the drawing does not show; the spec's multi-select needs it. The cards are the rail's own (machine pill, base branch, state words, worktrees in use, ⋮).
- Tablet session: the sessions panel stays docked beside the screen (H2 decision 1), which the drawing does not have. Since fix round 1 every control in it, its menus and the pane's header and footer are 44 px on touch; only the pane's terminal keys (toolbar and extra keys) are 40 px, the spec's exception. The separator's grip is 44 × 88 px and never covers a control (fix round 2).
- The handoff from the Sessions rail to Home's launch bar goes through the address because the Sessions screen has no launch bar.
- Two sentences the spec does not word: **Start in these on Home** (the link under Select on the Sessions rail; the spec names the feature "Start in several projects", but this link does not start anything, it hands the projects to Home's launch bar) and "Projects now live on the Sessions screen." (the one-time note after an old `/projects` address on a tablet or phone; the spec's "Projects now live in the rail on Home." is kept on a desktop, where it is true). Both are plain, as the voice guide asks for controls and states; the owner may reword them.

Accessibility: axe-core 4.10.2 (outside the repository; `REET_AXE=`), WCAG 2.0/2.1 A and AA plus 2.2 AA: the session screen at 1440, 834, 390 and 320 px in light and dark (screen, Details open below 1100 px, actions menu open; 22 states) and the keyboard-up layout at 320 and 390 px: no violations. Incomplete results as in H2: `aria-prohibited-attr` on the pane's toolbar and `color-contrast` on 6–32 nodes axe cannot measure. Focus is not obscured with the keyboard up: the terminal's field and the pane end above the keyboard (checked in `sessions-phone.e2e.mjs`).

Fix round 1 (H3 review):

- A touch tablet (651–1099 px, not a phone held sideways) gives every control in the docked sessions panel, its row, project and machine menus (colour swatches included), the panel's separator grip (44 × 88 px at the middle of its track, with the panel's padding wide enough beside it that the grip covers no control, checked by hit-testing in "tablet separator never covers a control") and the pane's header, Manage menu and footer a 44 px target; the pane's toolbar and extra keys are at least 40 × 40 px (the terminal's own keys). Desktops keep their density. `sessions.e2e.mjs` "tablet targets are 44 px" measures every shown control in the workspace at 834 px.
- The Sessions-on-a-phone cases moved to `web/tests/sessions-phone.e2e.mjs`, run in the `phone-dialogs` CI job; `phone-layout.e2e.mjs` is as it was before PR H.
- `?projects=` is read once (known ids only, each once, in rail order, at most 12: `handedProjects` in `home.ts`) and then taken out of the address, keeping the rest of it and the fragment, so a reload does not choose them again.
- The rail's heading says "Projects" until the list has been read (no false "Projects · 0").
- Keyboard-open rows: CI's runner has no DejaVu Sans Mono, so the terminal falls back to a monospace font with 14 px rows instead of 13 px: 22 rows at 320 and 390 px instead of 24, for the layout before PR H and after alike (reproduced locally with DejaVu hidden from fontconfig, Chromium 1248: 22 and 22; terminal-phone then reports 64×22 with the keyboard open and 12/7/8 rows sideways). The test now compares, in the same browser, the rows with the layout before PR H (slim header hidden, pane header shown) and allows only the header delta (44 px against the pane header's 41 px, at most one row), each read after the fit settles.

Figures (`terminal-phone.e2e.mjs`, before → after): keyboard open 53×24 → 53×24; maximised with the keyboard 55×25 → 55×25; sideways 844×390 13 rows, 8 with the keyboard, 9 maximised → the same; 915×412 15, 8, 10 → the same; the 20×8 floor unchanged.

Validation: the new `sessions-phone.e2e.mjs` (in the `phone-dialogs` CI job) holds "session with keyboard open" (320 and 390 px), "sideways 844 × 390" and "phone rail on Sessions"; `sessions.e2e.mjs` gains "tablet details side sheet"; `terminal-sizing.test.mjs` covers `keyboardChrome('session', …)`. Home, launch, phone-zoom and phone-dialogs follow the rail to the Sessions screen on a phone.

## Agents home: layout, focus and motion matrix — 28 October 2026 (PR H, task H4)

Synthetic API answers, Chromium 1243 headless on Linux, the built app served by `vite preview`. The fixture is shaped like the mock-up: studio and server reporting and desk not; reet (studio, green), site (server, blue) and notes (desk); five sessions (two running Claude Code sessions in reet, one in a worktree; an exited Codex session; one in site; one on desk); one skills check in sync; a live terminal answering its socket.

**The matrix** (`web/tests/matrix/agents-home.matrix.mjs`, run locally; 200 states, about 13 minutes): five screens (Home; the Add project dialog, from the rail at 1100 px and wider and from the Sessions screen below that; the launch bar's Agent list on a desktop and its Change sheet on a tablet or phone; the Sessions page; the session screen) at 1440 × 900, 1360 × 900, 1024 × 768, 834 × 1112 with a mouse and with touch, 412 × 915, 390 × 844, 360 × 800 and 320 × 700 (`isMobile`, `hasTouch`) and 844 × 390 sideways, each in light and dark, each with and without reduced motion. Every state asserts:

- no sideways scroll;
- on a touch screen, every shown control at least 44 px (48 px tall for a phone's primary action), except the terminal's own keys (the pane's toolbar and extra keys, 40 × 40 px on every touch screen) and, on a phone, the rest of the terminal's chrome (workspace toolbar, pane header and footer: 40 × 40 px, as [Phones](terminal-workspace.md#phones) says), links inside a sentence (WCAG 2.5.8's inline exception), and the site footer (below);
- the focus visible on each of the first 14 Tab stops (outline, shadow or a frame that changes colour; light theme, no reduced motion);
- every state dot beside a state word (status never in colour alone);
- with reduced motion, no running animation;
- Home on a phone: Needs you above In flight, and no project rail (it is on the Sessions screen);
- on a phone with the keyboard up (the visual viewport at 55 % of the height, 45 % sideways) for Home's prompt, the Sessions search and the terminal: the field above the keyboard and no sideways scroll.

First run (before the fixes below): 74 of 200 states had findings, all of them target sizes or motion; none for sideways scroll, focus, state words or the keyboard. After the fixes: **200 states, no findings**.

Fixed in H4 (real defects the matrix found):

- **Launch prompt on a phone**: the field was a 24 px target inside its row. The row's padding is now inside the field (44 px tall, 10 px above and below the text), so the row keeps its height (as tall as the 48 px Start with its padding) and the tap target is the field.
- **Add project dialog on a touch tablet**: fields, the machine row, Browse and the folds' headings (*Starter prompt*, *More defaults*, 17 px) were 42 px or less; with a coarse pointer they are 44 px (48 px on a phone, as before). A mouse keeps the drawing's 42 px fields.
- **Session screen on a touch phone**: the workspace toolbar's buttons were 28–39 px wide (+, New session, Details & help) and the pane footer's Focus terminal 24 px tall; they are at least 40 × 40 px now, like the terminal's keys. The footer's rows cost one terminal row with the keyboard down at 390 × 844 (39 → 38; 27 → 27 at 320 × 700); keyboard-open, short-screen and sideways rows are unchanged (53 × 24, 53 × 8, 13/8/9, 15/8/10).
- **Reduced motion**: the terminal's cursor blinked; it does not when the device asks for reduced motion.
- **Machines page eyebrow** said "Control" (Control is folded into Home and Machines, R4); it says "Machines".

Deviations, each with its reason:

- Add project on a touch tablet: 44 px fields where `AddProject.dc.html` draws 42 px: the touch-target rule (44 px) wins over the drawing on touch; with a mouse the drawing's 42 px stays.
- Phone session screen: the pane footer is 40 px tall with the keyboard down, not drawn (the drawing has the composer there, Program 2).
- The site footer (account name, Admin, the developer credit: 18–21 px tall links) is below 44 px on touch. It predates the agents home and is outside it, so it is left as it is and listed here.

**Accessibility:** axe-core 4.10.2 (outside the repository; `REET_AXE=<axe.min.js>`), WCAG 2.0/2.1 A and AA plus 2.2 AA, the five screens at 1440, 834 (touch) and 390 (touch) px in light and dark: 30 states, **no violations**. Incomplete results:

| Screen | 1440 light / dark | 834 light / dark | 390 light / dark |
| --- | --- | --- | --- |
| Home | 0 / 0 | 1 / 1 (`color-contrast`, 1 node) | 1 / 1 (`color-contrast`, 1 node) |
| Add project | 1 / 1 (`color-contrast`, 1 / 3 nodes) | 1 / 1 (`color-contrast`, 2 / 3 nodes) | 1 / 1 (`color-contrast`, 1 / 3 nodes) |
| Launch list or sheet | 0 / 0 | 0 / 0 | 0 / 0 |
| Sessions | 0 / 0 | 0 / 0 | 0 / 0 |
| Session screen | 2 / 2 (`aria-prohibited-attr` 1 node, `color-contrast` 17) | 2 / 2 (1, 15) | 2 / 2 (1, 7) |

The `color-contrast` nodes are ones axe cannot measure (behind a modal backdrop, over the terminal's canvas, or icon-only); `aria-prohibited-attr` is the pane's existing `.terminal-toolbar` (as in H2 and H3).

**Mutation checks** (`cp` before, `cmp` after, each restored byte-identical; the build rebuilt from the restored tree): the launch prompt's padding put back (caught by launch "phone Change sheet"); the phone toolbar under 40 px and the pane footer's 24 px button (both caught by sessions-phone "phone matrix"); the cursor blinking with reduced motion (caught by "phone matrix"); a progress bar in the session header (caught by `sessions.e2e.mjs`); "Step 4 of 7" on an In flight row (caught by `home.e2e.mjs`); a slot list that stays open after a choice (caught by `launch.e2e.mjs`); the phone's sessions drawer staying open after a session is chosen (survived at first: no fixture covered it; the new sessions-phone "drawer closes on selection" catches it); the Machines eyebrow back to "Control" (caught by navigation "names").

**PR D's zoom and keyboard-open cases after `keyboardChrome` gained the `session` focus (H3):** `phone-zoom.e2e.mjs` (long names never zoom a phone out), `phone-layout.e2e.mjs` and `terminal-phone.e2e.mjs` pass, with the figures above unchanged. `terminal-phone` failed once in six runs (its 20 × 8 floor case read 13 rows, in a run straight after other suites) and then passed four runs in a row on its own; the floor case is unchanged by H4.

**CI:** the full matrix is too slow for the plan's budget (at most 120 s added across the plan, `phone-zoom` under 60 s), so CI runs a share of it: sessions-phone "phone matrix" (412, 360, 320 px and 844 × 390, dark, reduced motion: the Sessions screen and the session screen fit, targets, no blinking) and "drawer closes on selection", in the `phone-dialogs` job (sessions-phone about 12 s locally in all; four runs in a row passed). Nothing was added to `terminal-browser`.

### PR H final fix wave (after the broad review), 28 October 2026

Synthetic API answers, Chromium 1243 headless, the built app in `vite preview`; each fix written test-first (the new or
changed case seen failing before the fix) and mutation-checked (below).

- **Sessions page "Checking…"**: it took a new line above the list on every 15-second read, moving the rows 64 px under a
  finger. It now sits in a line kept for it (with the action notices), so the first row's top stays within 1 px before,
  during and after a read. **New** goes to `/#launch` (the launch prompt focused), like the session screen's +.
- **Tablet sessions panel**: the colour swatches (44 × 44 px on touch) ran past the 232 px menu; they wrap now, and every
  swatch lies inside its menu. The separator's 44 × 88 px grip now reaches into the panel (whose right padding on a touch
  tablet is 36 px, from 22) and over the terminal no further than its 24 px track, so a press 10 px inside the terminal's
  edge reaches the terminal.
- **Menus and focus**: Tab from the Sessions page's or the session screen's actions menu goes on to the control after the
  one that opened it (Shift+Tab back to it), instead of the page's end or start; a reconnecting terminal no longer takes
  focus from the open ⋮ menu (`data-keeps-focus`).
- **Phone, keyboard up, connection down**: the pane's header (Retry now, Reconnect, Continue here) stays while the
  connection is not live, and the slim header's pill says the connection's state ("Reconnecting", "Disconnected", "Open
  elsewhere", "Shell unavailable", "Access denied") instead of "Running".
- **Context panel**: a worktree the listing names only later is followed (its changed files read once then, never again
  for the same worktree). A tab's close tooltip says "the session stays in its history" for a finished session.
- **Addresses**: `/sessions/` is `/sessions` (with its query and fragment). A viewer, single-token or open sign-in at a
  session address gets the Machines page with its heading, the title "Machines · reet.sh" and Machines current.
- **Machines page with nothing connected**: two filled buttons showed (the checklist's "Connect your first machine" and
  the add-a-machine steps' "Continue to authentication →"); the checklist's link is a plain button now, so the page has one
  filled button, and Sync keeps its one with no checklist (restored from Control's "first" check, now scoped to `main`).
- **Machine cards on touch** (Control's card check, moved to the Machines page's cards): Set up sync, the sync options
  button and its items, Update reet… and the agents disclosure were 34–38 px; they are 44 px on a coarse pointer. Unlike
  Control's cards, a mouse keeps 42 px actions (the old "at most 40 px with a mouse" check is not carried over).

Coverage that went with Control, and where it is now: the machine-card touch sizes → `sessions-phone.e2e.mjs` "machine
cards on touch"; New terminal disabled for a machine that is not ready and starting from a card → the Machines card's
**Start an agent** (disabled with its reason, and starting from it) in `start-agent.e2e.mjs`; Control's one-click **New
terminal** on a card was removed with Control and has no successor (Open terminal and Start an agent remain); Saved
commands from a session's menu on Control → the Sessions page's **Saved commands** button (`sessions.e2e.mjs` "saved
commands without a session") and, in the real-browser test, a second browser opening the same library from that button
(`terminal.e2e.mjs`); readiness "first" → one filled button in `main` on `/machines` and `/sync`, and no Open terminal or
Open sessions link while nothing is connected.

Tests made steadier: `sessions-phone.e2e.mjs` waits for the layout by polling instead of fixed sleeps before its
geometry checks, and the sideways case no longer asserts an absolute row count (CI's fallback font has taller rows): the
terminal fills its screen and has more rows than the same layout with the slim header shown, measured in the same browser
(13 against 9 locally; 12 against 9 with DejaVu hidden from fontconfig, as on the CI runner).

Mutation checks (`cp` before, `cmp` after, every file restored byte-identical, the build rebuilt from the restored tree):
16 mutants, one per fix (the reserved line removed, swatches not wrapping, each Tab handler put back, the menu without
`data-keeps-focus`, the pane header hidden while down, the pill ignoring the connection, the grip centred again, no
trailing-slash redirect, the viewer's deep link headerless, the worktree read once, one tooltip, New to `/`, the slim
header kept sideways, the checklist link filled again, the card's sync button small on touch): all caught.

Checks after the wave: `npm test` and `svelte-check` (0 errors, 0 warnings); sessions, sessions-phone, navigation and
readiness four runs each, all passed; phone-layout, phone-dialogs, home, launch, control, empty-states, terminal-workspace,
-organisation and -lifecycle, projects, shell-fidelity, phone-zoom, first-machine, start-agent (its viewer step now expects
the Machines title, the intended change above) and add-project passed; the full matrix again: 200 states, no findings, and
axe as in the table above (no violations, the same incomplete counts). `terminal-phone` (keyboard open 53 × 24, sideways
13/8/9, unchanged) failed once in the long sequential run at its 20 × 8 floor case (13 rows read), as once in H4, and passed
ten runs since (eight alone, two straight after terminal-lifecycle); neither its test nor the terminal's sizing changed in
this wave, so it is recorded as an intermittent timing failure to watch in CI. The real-browser Go harness
(`TestTerminalPrivateLifecyclePreservesActualShell`, `LANG=C.UTF-8`) passed, with the second browser opening the library
from Saved commands.

Re-review round of the fix wave:

- **Mini rail on a touch tablet**: the offset 44 × 88 px grip also showed beside the 64 px mini rail, which has no spare
  padding, and covered most of the rail button at mid-height (a tap there started a resize). The grip now shows only beside
  the full docked panel; beside the mini rail the separator is its 24 px track, which covers no rail button.
  `sessions.e2e.mjs` "tablet separator by the mini rail" (834 × 1112, touch, panel shrunk to the rail) checks the track still
  answers across its width and every rail button answers a press at its centre and edges; it failed first (one rail button
  covered) and catches the grip put back.
- `sessions-phone.e2e.mjs` sideways: "the terminal fills its screen" now compares the rows xterm draws with the room for
  them (the screen's height over one drawn row's measured height), within a row, instead of a figure computed the same way
  as the row count; a terminal fitted three rows short (10 for room for 13) fails it.

- CI's `terminal-browser` run on `71d0d52` failed at `skill-content.e2e.mjs`'s unmocked-request check (three
  `GET /api/v2/terminal/status`); `add-machine.e2e.mjs` fails the same way. All of them come from the owner's `/machines`
  visits: the first-terminal checklist moved from Control to Machines in `f0bffe5` (R4) and reads the server's terminal
  status for a writer in accounts mode, as Control did. Both fixtures now answer it, with that reason, and check that the
  viewer and legacy-mode visits call no terminal endpoint at all (R16); a Machines page reading the checklist for them
  fails both. Every browser file in the workflow's three jobs then ran once in the workflow's order on this branch and on
  `origin/main` (`7dce59d`): all passed on main; on this branch only `add-machine` failed (fixed as above).

## Sync activity on phones — 28 October 2026

Built on `7886511`. The `/sync#sync-jobs` address used to land on a page that the live-sync panel then covered, and each repeated failure was drawn as another full error card. The activity section now leads the page, groups identical failures on one machine, and opens only the first job that needs a person. The live dock is no longer mounted on `/sync`; elsewhere it starts as a compact bar and expands on demand.

Checked with `sync-activity.e2e.mjs` in Chromium mobile emulation at 390 × 844, touch and `isMobile`:

- `/sync#sync-jobs` has no `.sync-dock`; the activity heading and the first failed job are visible without scrolling past the comparison form.
- Two previews with the same folder error on two scopes render as one card reading `OpenCode, Shared agents / Codex · 2 jobs`; expanding it shows “The same failure on 2 jobs.” and one fix command.
- `/machines` with a queued job shows the collapsed dock under 96 px, expands to the run detail, and dismisses from its own close button.
- The document keeps the device width and the test records no page errors.

`control.e2e.mjs` also passed with its retry flow moved to the new grouped card, as did `phone-layout`, `phone-zoom` (45 screens at 320, 360, 390 and 412 px) and `empty-states`. Not checked: a physical phone, Safari or Firefox, a screen reader, or a live agent reporting a job.

## Sync page audit — 28 October 2026

Built on the Sync audit in `8bfbda5` and the Machines audit on `989d545`. The compare page now opens on the destination's saved set rather than a blank form, never offers a plain Save with nothing selected, shows the plan actions beside **Apply changes**, names the automatic behaviour before an automatic run, and marks offline machines instead of offering actions that cannot run. Activity moved below the task behind a slim **Needs you** strip; the selection card keeps a sticky save summary; differences are a visible table with a status badge per skill; source and list pickers are named **Source** and **List**; unknown-source rows are disabled with **Link source**; and the policy prose moved into **How sync decides**. The empty state's only action now sits above the bottom tab bar, and the projects strip is left off `/sync`.

Checked in Chromium against fixture data at 1440, 390, 375 and 320 px, light and dark:

- `empty-states.e2e.mjs`: at 320/375/390 the only CTA is in the viewport, its hit-test lands on the link rather than the fixed tab bar, and a connected machine still shows the working form.
- `control.e2e.mjs`: `/sync` opens on the saved revision (`Editing saved set · revision rev-laptop-shared`, 3 of 3 selected); `?machine=*` with nothing selected offers **Clear this desired set**, never a plain Save; partial save and queue failures, mode confirmation, adoption, source failure and the retry flow still pass.
- `sync-activity.e2e.mjs`: `#sync-jobs` still lands on the activity heading, duplicate failures stay grouped, and the phone layout does not overflow.
- `navigation.e2e.mjs`, `phone-layout.e2e.mjs`, `phone-zoom.e2e.mjs` (45 screens at 320–412 px), `machine-import.e2e.mjs`, `skill-content.e2e.mjs`, `add-machine.e2e.mjs`, `first-run.e2e.mjs`, `first-machine.e2e.mjs`, `start-agent.e2e.mjs` and `readiness.e2e.mjs` pass; main's Machines-page rebuild (#244) was merged first, so the Sync heading and labels were checked against that structure.
- A local check confirmed the sticky save dock stays above the phone tab bar at 375 × 812, and that an awaiting-approval plan lists its installs and removals above **Apply changes** with the same list in the confirmation.

Not checked: a physical phone, Safari or Firefox, a screen reader, or a live agent receiving an automatic run.

## Terminal copy and paste, images included — 28 October 2026

Built on `7886511` and the merged main of 28 October 2026. This PR adds the paste sanitiser and the bracket-aware review, Copy screen / last 50 / last 200 / all and the Scrollback Copy all, copy-on-select, the Select text sheet, gated OSC 52 (client and `clipboard-v1`), and image attach, paste, drop and file picker backed by `upload-v1`. The plan and owner decisions are in `docs/superpowers/plans/2026-10-28-terminal-copy-paste.md`.

Fidelity: the session screen was rendered with fixture data shaped like the mock-up (studio, project reet, a running Claude Code session, three changed files) at 1440×900, 834×1112 and 390×844 and compared with `Session.dc.html`, `ref-session-desktop.png`, `Tablet.dc.html` for the shell and `PhoneSession.dc.html`. The drawings have no terminal toolbar or upload controls; these are the deviations, all built from the existing toolbar, menu, shared sheet and banner styles:

- The session toolbar gains **Screen**, **Select text** and **Attach** beside the existing Search, Copy, Paste and the rest. On a desktop or tablet the row scrolls, as the existing toolbar already did (H2); at 1440 with the context panel open, Appearance, History, Theatre and Maximise sit beyond the fade. On a phone the labels are hidden and the three are icon-only with `aria-label` and `title`.
- **Copy screen**, **Copy last 50 lines**, **Copy last 200 lines**, **Copy all** and **Select text…** join the existing context menu. They are disabled while Scrollback is open.
- The **Select text** sheet is a new bottom sheet: a read-only pre from the local buffer, Copy selection, Copy all and Close. It is not drawn; it follows the shared dialog shell and the confirmation sheet's 44 px Close.
- **Copy when I select text** is a checkbox in the Appearance drawer; off by default, saved in this browser.
- An upload shows a small top-right chip with the name (prefixed **Uploading**), size, an indeterminate bar and a 40 px Cancel. The chips sit above the terminal and scroll if several are in flight; they do not cover the last row (checked in `terminal-upload.e2e.mjs`).
- A machine with uploads off shows **Image uploads are off on this machine.** as a visible note beside the disabled Attach control as well as in its title. An older machine has no Attach control and shows the update sentence only when an image is pasted or dropped.
- The stale-upload and OSC 52 prompts reuse the existing `agent-copy` banner row above the screen (the same row used by the copy fallback); neither is drawn.

Checks:

- Unit: `terminal-paste.test.mjs`, `terminal-copy.test.mjs`, `terminal-osc52.test.mjs` and `terminal-upload.test.mjs` pass in `npm run check`; `svelte-check` has no errors or warnings. Each task's mutation checks were applied and restored byte-identically (`cp` before, `cmp` after): ESC stripping and the 64 KiB boundary; the viewport start and last-N clamp; the UTF-8 byte cap and suffix selection; the OSC 52 limit and `?` rejection; the 5 MiB boundary, type set and generation fence. The upload protocol, storage, connector, broker and API mutations (maximum size, SHA case, quota coexistence, capability gate, sniff, audit detail) were restored the same way.
- Browser: `terminal-clipboard.e2e.mjs` (paste wire bytes, screen/last-N/all buffers, Scrollback, copy-on-select off then on, Select text, OSC 52 query/empty/selector/gesture/limit) and `terminal-upload.e2e.mjs` (file picker, paste item, two parallel uploads, cancel, reconnect mid-upload, off and old machines, drag-drop, 5 MiB refusal, clipboard image/text) pass in Chromium at 1360×900; the upload chip has a drop target that does not affect xterm selection. Both are in the `phone-dialogs` job; nothing was added to `terminal-browser`.
- Phone/tablet: the full `phone-dialogs.e2e.mjs` contract (21 dialogs at six viewports) passes with the Select text sheet; `phone-zoom` and `sessions-phone` are run in the workflow order before the final push. The local matrix's session screen (`REET_MATRIX_ONLY=session`) checked 40 states at 1440, 1360, 1024, 834 (mouse and touch), 412, 390, 360, 320 and 844×390, light and dark, with and without reduced motion: no findings, including no sideways scroll, 44 px touch targets and focus rings. The terminal's own toolbar and extra keys remain 40 px on touch, as `docs/terminal-workspace.md` records.
- Go: the upload protocol, private storage, connector switch, broker transfer and API route have targeted tests (including strict decoding, old peers, symlink/perm/quota/cleanup, frame sizes, result mapping, viewer/token/origin, body limits, rate/concurrency and metadata-only audit) and the full `go test -race -timeout 40m ./...` is run before the final push.

Not checked: a physical phone, Safari or Firefox, a real agent CLI receiving an uploaded path (the UI and docs say path only), a live machine forwarding OSC 52 through a real tmux client (the manager option and the browser gate are unit-tested; `clipboard-v1` negotiation is covered), or a slow network (the 30 s controller and 60 s machine deadlines are code limits, not measured).

## Agent models: launch bar and picker — 29 October 2026

Built on the models backend (#247). This PR adds the pure model options and
launch-default resolution, the model/favourites clients, the shared slot
picker's star/status/Refresh, and the launch bar/Home integration (M5–M7). The
Start an agent dialog, Add project, Settings › Agents and the Machines section
are the next PR.

Fidelity: Home was rendered with the launch fixture at 1440×900, 834×1112 and
390×844 and compared with `Main.dc.html`, `Tablet.dc.html` and
`PhoneHome.dc.html` for the launch bar. The bar keeps its sentence, Change and
phone summary layout; the model value is still in the sentence on a desktop and
in the Change sheet on a tablet/phone. The drawings have no favourite star,
`Use ‘x’` row, group headings or model status/Refresh, so these are additions
built from the existing listbox:

- The model slot opens the existing listbox/sheet. Its rows gain a separate
  star button at the end (never inside the option), 34 px on a mouse and 44 px
  on touch; the star is also reachable with `S` on a focused option, and a
  screen-reader live line says “Starred/Unstarred …”. The row keeps focus when
  the favourite moves to the Favourites group.
- The filter is pinned at the top; group headings stick beneath it; the sheet
  body scrolls rather than the whole dialog, so a 500-model list stays usable.
  The model slot's filter says “Filter models”; typing a value that matches
  nothing offers `Use ‘x’`, which opens Other… prefilled.
- The status line (live) shows the backend sentence and age, with Refresh only
  for a capable online machine. An offline machine with a cached list is shown
  as offline, not freshly read; failed/off/old states keep the suggestions and
  never block Start.
- Favourites, Recent and provider groups appear only from the account and the
  chosen machine; several machines say “Models differ per machine.” and show
  favourites/suggestions only.

Checks: `models.test.mjs` (9) and `launchBar.test.mjs` (27) pass in
`npm run check`; `svelte-check` clean; `launch.e2e.mjs` passed three times and
again after the review fixes; `home.e2e.mjs`, `phone-zoom.e2e.mjs`,
`phone-dialogs.e2e.mjs` (21 dialogs at six viewports) and
`shell-fidelity.e2e.mjs` pass. Mutation checks: defaults-first removed,
mismatched project model applied, failed read made Start fail, and group order
changed; each failed its test and was restored byte-identically.

Not checked: a physical phone or Safari, a 500-model list under a slow reader,
or a real provider-backed OpenCode list. Home does not load favourites itself
(the bar does), a plan deviation recorded here; the rest of the model screens
are in the second UI section below.

## Agent models: second UI half — 29 October 2026 (M8–M11)

Built on the models backend (#247) and the first UI half (#252). This PR finishes the places a
model or a default is chosen: the Start an agent picker with project/account defaults and Cline
thinking, Add project/Project settings, Settings › Agents, the Machines “Agents” section, Activity
and the session hover card, with the docs and phone evidence. This is PR #255, not a merged claim.

Fidelity: the affected screens were rendered with the long-name fixture at 1440×900, 834×1112
(touch) and 390×844 (touch), in Chromium with reduced motion, and compared with `Main.dc.html`,
`Tablet.dc.html`, `PhoneHome.dc.html`, `AddProject.dc.html` and the phone session drawing where they
overlap. The Machines settings dialog keeps the drawing's centred 640 px card at 1440 and 834 and
becomes the full-screen sheet at 390. Its Agents rows measure 62–64 px, the Refresh button 36 px with
a mouse and 44 px on touch, and the model-state text 12.16 px; the page had zero horizontal overflow
at all three widths. Settings › Agents and Start an agent had zero horizontal overflow at the same
widths. The long host breaks inside the dialog heading and the agent rows wrap rather than widening
the page.

Additions not in the drawings, each built from the existing dialog/sheet, tokens and type:

- **Settings › Agents** (the account default agent/model/thinking, base branch/worktree defaults,
  favourites with Move up/Move down/Remove/Add and a default for an agent). The drawings have no
  account settings page.
- **The dialog's model picker and Thinking control** (shared listbox/sheet, star, status/Refresh,
  Other…; Thinking only for Cline). The Start dialog drawing shows the older select.
- **Add project/Project settings** with the default model picker and Thinking; the drawing shows a
  free-text model field.
- **Machines → Settings → Agents** (installed agents, cache state and guarded Refresh). The machine
  settings drawing has Updates, Sync and Access only.
- **Activity lines for model reads/favourites/profile defaults**, and the **agent · model line in the
  session hover card**. Neither is drawn.

Tests and checks:

- `npm --prefix web run check` passed (all unit tests; `svelte-check` found 0 errors and 0 warnings);
  `npm --prefix web run build` passed.
- `add-machine.e2e.mjs` passed three runs in a row. It opens a machine's Settings, sees the Agents
  section read from the sync inventory, the saved list's age, and Refresh disabled with the
  not-connected sentence. Seen failing before the change.
- `phone-dialogs.e2e.mjs` passed: 21 dialogs at 320×568, 360×640, 390×844, 412×915, 844×390 and
  915×412. The machine settings dialog also shows the Agents section, a listed state and an enabled
  Refresh. Seen failing before the change.
- `phone-zoom.e2e.mjs` passed: 46 screens at 320, 360, 390 and 412 px, including the machine settings
  dialog with the Agents section. `sessions-phone.e2e.mjs` passed, including the new hover-card case
  (`Claude Code · sonnet` on a session row's keyboard focus).
- `events.test.mjs` covers the new labels and the Agents category; it failed before the labels were
  added.
- Mutations, each caught by its test and restored byte-identically (`cp` before, `cmp` after): the
  offline Refresh disable removed (add-machine failed on `toBeDisabled`); the
  `machine-models-read` category removed (events test read `account`, expected `agents`); the hover
  card's model removed (sessions-phone failed on the expected model line).

Not checked: a physical phone, Safari or Firefox, a real provider-backed OpenCode list, a 500-model
list under a slow reader, a live agent CLI with a project/account default, or a real machine's model
Refresh. The Add project picker is exercised by its own fixtures, not in this PR's new browser runs.

## Home launch bar: Enter sends, and pasted images — 29 October 2026

Enter in Home's prompt now starts the session from a hardware keyboard; Shift+Enter adds a line.
An image pasted or dropped on the prompt is validated (PNG, JPEG, GIF or WebP; 5 MiB each, 20
files and 50 MiB together), shown as a removable chip, and uploaded to the chosen machine before the
session exists. Its absolute path joins the opening prompt, so the agent receives the image with the
job. The machine stores it under `launch-uploads/` and the existing 24 hour sweep removes it; the
controller keeps no bytes. Images need one project and a machine that accepts uploads.

Checks: `npm --prefix web run test`, `svelte-check` (0 errors, 0 warnings) and `npm --prefix web run
build` passed. In Chromium, `launch.e2e.mjs` passed the Enter/Shift+Enter case and the new pasted
image case (one upload to the machine, the reference in the create body, the chip visible);
`home.e2e.mjs` passed the locked-bar case with the new `StartEnter` hint. The Go packages
`terminalproto`, `terminalhost`, `terminalbroker`, `terminalagent` and `api` passed their tests,
including new launch-upload round-trip, storage, broker and API cases.

## OpenCode in the reet TUI — 29 October 2026

The session screen's reet TUI and the Start dialog's Session choice were checked against the existing screen and sheet
tokens; the drawings have no reet TUI screen, so there is no mock-up comparison. The reet TUI keeps the session header, the
sessions panel and the phone's slim header. Its additions are a status line, message bubbles, tool rows, approval cards
and a composer.

- `chat.e2e.mjs` passed at 1360 × 900 and at 390 × 844 with a fake `EventSource`: the Start dialog offered the reet TUI for
  OpenCode and hid the model picker; the create body carried `structured: true` and `trust: true` but no model or effort;
  the session opened on reet TUI with the agent TUI disabled; streamed agent chunks joined; a command approval was answered with
  **Allow once**; a message sent; **Stop** cancelled; the phone showed no sideways scroll; and a truncated reset said
  earlier messages were gone. The fixture also sees no browser storage write.
- `start-agent.e2e.mjs` passed unchanged (the Session choice is hidden for an agent without `acp`, so every existing case
  still holds).
- `npm --prefix web run check` passed (unit tests including the reet TUI reducer, `svelte-check` 0 errors/0 warnings);
  `npm --prefix web run build` passed.
- `go test ./...` passed. `internal/opencodeacp` covers the fake ACP child (permission allow/deny, cancel, timeout, mode
  refusal, version refusal, plugin trust, watchdog, fs mirror, environment scrub). `TestRealOpenCodeStart` opened a
  session with the exact `opencode-ai@1.19.5` binary in a throwaway HOME (opt-in; skipped in CI).
- Not checked: a physical phone, Safari or Firefox, a live model turn or provider, images, modes or MCP servers. The live reet TUI history is in memory; a server restart or a machine connection loss ends it.

## reet TUI history, continue and images — 29 October 2026

The reet TUI pane keeps the slice 1 layout. The additions are the image chips and Attach image control in its composer, and
the session menu's **Continue in reet TUI with history…** item for a closed session. There is no drawing for either.

- `launch.e2e.mjs` passed the Home case: an OpenCode project on an `acp` machine said "Run OpenCode in reet TUI", hid the
  model/worktree slots, switched to "in OpenCode TUI" and back through the TUI slot, and sent `structured: true`,
  `trust: true`, the folder and prompt with no model, worktree or effort.
- `sessions.e2e.mjs` covers **Open a terminal here…** and **Open a terminal beside this session…** in the session actions
  menu; the plain shell path is gated by `shell-dir-v1`. The side panel is the existing terminal pane in the right column
  with its header and footer hidden, so the primary stays visible.
- `chat.e2e.mjs` passed at 1360 × 900 and 390 × 844: **reet TUI** was the Session default; an attached PNG was uploaded to the machine and the prompt carried
  `Image: /…/launch-uploads/shot.png`; a closed structured session exposed Continue in reet TUI with history…, and the create body
  carried `structured: true`, `trust: true`, `resumeAcp` and the old folder with no prompt model.
- `internal/opencodeacp` fake-child tests cover `session/load` replay, mode refusal and `in_progress` tools becoming
  interrupted. `TestRealOpenCodeStart` opened a session and reopened the same id with `session/load` against the exact
  1.19.5 binary in a throwaway HOME (opt-in; skipped in CI). The real load returned `configOptions` with mode `build`.
- `internal/store` covers recording the ACP id, idempotence, a different id conflicting, and resume only from a closed row.
  `internal/terminalbroker` covers a crafted id being refused, and a valid resume creating a second row. `internal/api`
  covers the reet TUI routes and existing session tests.
- `npm --prefix web run check`, `npm --prefix web run build`, `go test ./...` and the affected race tests passed.
- Not checked: a live model turn, a physical phone, Safari, an image actually read by a model, or OpenCode's history after
  its store is deleted. Pending approvals are not restored; replayed tools are shown interrupted.

## Attention (`attention-v1`) and Needs you (PR G) — 30 October 2026

Machines that negotiate `attention-v1` configure tmux (`monitor-activity on`, `monitor-bell on`, `bell-action any`,
`activity-action none`) and report `SessionActivity{ActivityAt, BellAt}` at most once every 5 seconds per session, plus
immediately when a new bell fires. The controller derives `attention` (`starting`, `working`, `quiet`, `waiting`,
`finished`, `failed`), `attentionSource` (`terminal`) and `changedSinceSeen` per person (`terminal_session_seen` in SQLite;
`POST /api/v2/terminal/sessions/{id}/seen`). Structured reet TUI sessions also report `waiting` while a permission is
pending and `working` while a model turn is in flight. Codex's YOLO preset uses `--ask-for-approval never --sandbox danger-full-access`, so Codex
loses its own sandbox (changed 22 November 2026; it used to keep it).

On the web, `needsYou` builds cards for `waiting` ("Waiting for you"), `finished` ("Ready to review", querying
`worktreeStatus` once per `(sessionId, at)` when the session has a worktree) and `failed` ("Exited with an error"), newest
first. `attentionCount` drives the header bell badge and prefixes `(N)` to `document.title`; a polite live region announces
transitions into Waiting at most once per session per minute. Opening a session on `/sessions` or clicking **Mark seen**
calls the seen route. The empty state ("Nothing needs you.") and a single card share one height (133 px desktop, 145 px
tablet/phone), and the bell popover stays above the launch bar at 1360 px.

Checks:
- `go test -race -count=1 ./internal/terminalproto/ ./internal/terminalhost/ ./internal/terminalagent/ ./internal/store/ ./internal/terminalbroker/ ./internal/api/` passed (`TestConfigureTmuxSetsMonitorActivityAndBell`, `TestAttentionCoalescedToFiveSeconds`, `TestBellReportedImmediatelyOnce`, `TestNoAttentionWithoutFeature`, `TestAttentionWorkingThenQuiet`, `TestAttentionWaitingOnlyAfterBell`, `TestAttentionExitStatus`, `TestSeenIsPerPerson`, `TestOldPeerSessionsHaveNoAttention`).
- `npm --prefix web run check` and `npm --prefix web run build` passed (0 errors, 0 warnings); `home.test.mjs` covers `bell count equals queue length` and `announce at most once a minute` (with a mutation check on `attentionCount` caught and restored byte-identically).
- `web/tests/home.e2e.mjs` (including 4 consecutive runs of `Needs you queue, bell popover, title count, Mark seen and terminal activity source`), `web/tests/navigation.e2e.mjs` and `web/tests/sessions.e2e.mjs` passed against headless Chromium.
- Not checked: a physical phone, Safari or Firefox, or a screen reader announcing the polite live region.

## reet TUI model choice — 30 October 2026

The reet TUI now takes a model like the agent terminal UI does. Home's launch sentence gained a **Model** slot for an
OpenCode chat (`Run OpenCode in reet TUI with default on …`), and **Start an agent** shows the same shared picker instead
of a note. **Agent default** sends nothing and leaves OpenCode's configured model in place; a chosen model is sent in the
create body and must match the model OpenCode reports after `session/new`. Continuing a closed chat carries the model
recorded on that session. Thinking remains OpenCode's own.

- `npm --prefix web run check` passed (unit tests including `launchBar.test.mjs`, `sessions.test.mjs` and
  `svelte-check` 0 errors/0 warnings); `npm --prefix web run build` passed.
- `launch.e2e.mjs` passed the Home case: the chat sentence showed **Model: default**, choosing
  `anthropic/claude-sonnet-4-5` changed the sentence, and the create body carried `structured: true`, `trust: true` and that
  model with no worktree or effort.
- `chat.e2e.mjs` passed at 1360 × 900 and 390 × 844: the Start dialog showed **Model: OpenCode's configured model**,
  choosing `anthropic/claude-sonnet-4-5` sent that model, and **Continue in reet TUI with history…** sent the model
  recorded on the closed session.
- `start-agent.e2e.mjs` passed unchanged, including its terminal model picker and phone sheet.
- `go test ./internal/acpagent ./internal/terminalagent ./internal/terminalbroker` passed; `go build ./...` passed.
- Not checked: a physical phone, Safari, a live provider turn, or a model that OpenCode lists but cannot run.

## reet TUI pasted images — 31 October 2026

The reet TUI composer now passes a pasted, dropped or chosen image to OpenCode as embedded image content. The browser uploads it
through the existing machine upload route; the prompt carries the upload path only when the machine negotiated
`acp-image-v1`; the connector reads its own file and sends it as an ACP image content block. An older connector keeps the
path-as-text prompt. The chip shows a thumbnail, at most eight images are embedded per prompt, and an image-only message
is allowed. A send that is still settling no longer removes an image attached after it.

Checks:
- `go test ./internal/terminalproto ./internal/terminalbroker`, `go test ./internal/acpagent -skip TestCloseKillsOrphanedGroupMembers`,
  `go test ./internal/terminalagent -skip TestModels ./internal/api` passed; `go vet` and `go build ./internal/...` passed.
  New coverage: image-only prompt validation, ACP child receives `type: image`, `mimeType` and base64 data, connector
  refuses a path outside its upload roots and a non-image, API gating on `acpImages` and the eight-image limit.
- `npm --prefix web run check` passed (unit tests plus `svelte-check` 0 errors/0 warnings); `npm --prefix web run build` passed.
- `web/tests/chat.e2e.mjs` passed at 1360 × 900 and 390 × 844: a chosen image uploaded once and the prompt body carried
  `images: ["/home/dev/launch-uploads/shot.png"]` with no path in the text.
- Not checked: a live OpenCode model turn with an image (OpenCode is not installed here), Safari or a physical phone.
## reet TUI transcript polish — 31 October 2026

The reet TUI transcript was rebuilt around one-line tool rows: a state dot, kind icon and label, the command or the path
relative to the session folder, added/removed counts, output length, duration and the state word, with the full command,
output or diff folded underneath. Every row starts folded, failures and answered approvals included, and the person opens any of them. Thinking is a quiet foldable aside; agent prose keeps its headings, lists, quotes and inline code, and fenced code gets
its own block with a Copy action; approvals are the only cards that ask for an answer; and the composer is
one soft card with an icon-only attach control, a keyboard hint and Send/Stop.

- `npm --prefix web run check` passed (unit tests including the new transcript helpers, `svelte-check` 0 errors/0
  warnings); `npm --prefix web run build` passed.
- `chat.e2e.mjs` passed at 1360 × 900 and 390 × 844: a completed edit showed `Edit`, `notes.txt`, `+1`, `−1`, `179 ms`
  and `Done`; its diff was absent until the row was opened, then showed `1 added, 1 removed`, `+ALPHA` and `-alpha`; a
  1,200-event burst kept 400 rows and the page responsive.
- `sessions.e2e.mjs`, `sessions-phone.e2e.mjs`, `terminal-workspace.e2e.mjs` and `home.e2e.mjs` passed.
- `go build ./...` passed; `go test ./internal/acpagent ./internal/terminalproto ./internal/terminalagent ./internal/api`
  passed, including tool-detail parsing, durations, the negotiated feature and the plain fallback for an older controller.
- Checked in dark and light palettes at 1440 px and 420 px. Not checked: a physical phone, Safari or Firefox, a screen
  reader, or a live provider turn with a very large diff.


## Per-agent structured chat availability — 31 October 2026

The launch dialog, Home launch bar, continuation and live controls now read the
selected agent's structured descriptor, with OpenCode-only fallback for old
machines. An explicit empty/missing/unverified/incompatible descriptor cannot
turn back into a chat through the older machine-wide flag. The unavailable
OpenCode hint offers its own terminal interface without implying that every
refusal can be repaired by updating reet.

`chat.e2e.mjs` passed with legacy flags and with `REET_CHAT_DESCRIPTORS=1`;
the latter also checks each refused state. Both exercise chat start, approvals,
images, phone width and continuation. No physical phone or live provider was
used; the screen still uses the existing layout and controls.


## Typed agent question card — 31 October 2026

The chat shows a typed agent question as a card beside the approval cards: labelled radios, checkboxes and a text
area, a message, and three actions (Send answer, Skip, Cancel question). Skip lets the agent carry on without an
answer; Cancel stops its tool call. The browser checks an answer before sending it (a required choice, a multi-select
limit, a text limit in bytes) and moves focus to the first problem, but the machine checks again and is the authority:
its refusal shows on the card, keeps the person's choices and leaves the question open. A decided card keeps a summary
of what was sent. A malformed question event is ignored rather than shown. Nothing sends a question yet: no agent offers
them, so this is the browser half of the feature only.

`chat.e2e.mjs` passed with legacy flags and with `REET_CHAT_DESCRIPTORS=1`, now including: an empty required choice
blocked with focus moved to it and no request sent, a three-of-two multi select blocked, a 422 refusal shown on the card
with the choices kept, the accepted request body (an empty optional text left out), the answered summary, Skip and Cancel
bodies, the timed-out state, a malformed question ignored, and the card fitting 390 px with every control inside the
viewport. Unit tests in `chat.test.mjs` cover the reducer, trimming and the draft check. Checked by screenshot in light
and dark at 1100 px and 390 px. Not checked: a physical phone or touch device (the larger coarse-pointer targets come
from the same rule as the approval buttons and are not exercised here), Safari or Firefox, a screen reader, or a live
agent question.

## Escape from a dialog whose field has suggestions — 31 October 2026

A suggestion field (a text input with a `data-combo-list`) opens its list on focus. When a dialog focuses such a field as
it opens (the Add a machine dialog focuses the machine name), that list opens by itself, and Escape was consumed by the
list so the dialog stayed open and focus never returned to the card that opened it. A list that opened on its own and has
not been used (no typing, arrow keys or clicks) now closes without swallowing Escape, so one Escape closes the dialog and
focus returns. Once the person has used the list, Escape closes only the list and a second Escape closes the dialog, as
before.

`start-agent.e2e.mjs` covers both: untouched, one Escape closes the dialog and returns focus; after typing, the first Escape
closes only the list and the second closes the dialog. It failed on `main` before this change and fails again with the change
reverted. `add-project`, `add-project-edit`, `home`, `navigation`, `chat` and `phone-layout` browser tests also passed. Not
checked: a touch device (suggestions only open on focus for a fine pointer), Safari or Firefox, a screen reader.

## Gaffer naming and explanations, 1 November 2026

Based on main `9b8bc17`. The native browser interface now reads Gaffer; OpenCode
TUI, the CLI TUI and existing `reet`/`chat` settings retain their identities and
behaviour. This naming slice uses the existing layouts and tokens, with a shared
HTML popover explanation rather than a native title. The top-layer popover stays
inside the active modal's accessible tree and does not change layout or consume
selection clicks. A persistent accessible description includes any disabled reason.

Checks performed with synthetic data in Chromium on Linux:

- `chat.e2e.mjs`: Gaffer default with stored `reet` choice; exact explanation on
  hover and focus, Escape without closing the dialog, light/dark backgrounds,
  actual touch tap at 390 × 844 and viewport bounds; existing streaming, tool
  rows, approvals, questions, attachments, cancellation and history continuation.
- `launch.e2e.mjs`, selected `OpenCode starts a native chat by default`: Gaffer
  sentence and list option both explain themselves; OpenCode TUI remains a
  selectable alternative and the create payload retains structured/trust/model.
- `sessions.e2e.mjs`, selected disabled-view, live-toggle and plugin-trust cases:
  accessible explanation survives disabled-reason changes; the same session
  switches in both directions and keeps its existing confirmation and trust gates.
- `session-board.e2e.mjs`: existing light/dark and responsive journey plus a
  phone Gaffer “Opens in” choice, saved `chat: true` and that choice retained on edit.
- Web unit suite and svelte-check pass (zero errors/warnings); production build,
  go vet, MCP suite and Eli fake-backed race/conformance probe pass. The build
  retains its existing large-chunk warning.

A full Go race run found `TestCloseKillsOrphanedGroupMembers` failing because
its orphan PID remained visible after Close. Isolated race runs reproduce the
same failure on the changed branch and unchanged main `9b8bc17`. The naming
slice changes no ACP process cleanup implementation. The completed full run also failed in unchanged `internal/terminalagent`
(model-listing fixtures) and `internal/terminalhost` (process-group cleanup and
missing tmux). Both package runs reproduce the same failures on unchanged main.
All other tested packages pass, including the API, broker, store and Eli probe;
the full suite remains non-green. The handoff and draft PR retain these results. Initial browser checks interrupted while the
preview's build files were replaced were rerun against the finished build.

No live provider/model, real fleet machine, physical phone, Safari or Firefox
was tested. Eli coordinator integration remains the staged work described in
[the orchestration handoff](work-orchestration-handoff.md) and
[the compatibility review](research/eli-reuse.md).

## Directory pages refresh: Lists, Community and Teams — 2 November 2026

Built on main `4e9132e`. The scope, contract and rulings are in [the directory
pages spec](superpowers/specs/2026-11-02-directory-pages-refresh.md). This pass
changes three pages that show a collection of records; it adds no route, write or
server field.

**The shared grammar.** Lists, Community and Teams now sit in the same bounded
surface: a count in the panel head, search, scope chips with figures taken from the
records the search leaves, and one row anatomy per record. Lists keeps its saved
Rows/Cards choice. Community lists and skills share the row grammar; Teams folds
each group's management inside its row. Empty, loading and error states live in
the panel. On a phone the toolbar wraps and every scope, tab and summary is at
least 44 px.

**Lists.** The select became scope chips with counts; the page count is
`N of M lists` while a filter narrows; ownership is said once (`Owned by you` or
`By Alex Morgan · Can view`); recency is relative with the exact timestamp in the
title; reading draws skeleton rows; an empty search recovers through **Clear
filters**.

**Community.** Lists and Skills became two honest tabs inside the panel, with the
active count, search-matched figures and the same row anatomy as Lists. Saving a
skill still writes to the personal shelf and copies its install command.

**Teams.** Groups are scannable rows with kind, the member figure the API sent,
and the person's role. Managing members, group settings and notifications opens
under the group that owns them. The create form is the page's primary action,
takes focus when it opens and returns focus to its button when cancelled.

Validation:

- `npm run check`: every unit suite passes, including the new `lists`, `community`
  and `spaces` models; svelte-check reports zero errors and zero warnings.
- `npm run build`: pass.
- `web/tests/lists.e2e.mjs`, `community.e2e.mjs` and `spaces.e2e.mjs`: pass at
  1440, 390 and 320 px. They cover the API count, every scope press, honest chip
  counts under a search, the recoverable empty state, the saved Lists layout, the
  focused Teams create form, member figures only where the API sent members, no
  horizontal overflow and 44 px scope/row targets.
- The new specs fail against the old build: the old Lists page has no panel count
  or scope chips, so the first assertion cannot resolve.
- `navigation`, `phone-dialogs` and `public-workspace` browser specs: pass.
- `go vet ./...`: pass.
- A full `go test -race ./...` is not green: `TestRunReportRefusesAnInteractiveLessScanWithoutServer`
  in `internal/scan` fails. It also fails in a detached worktree at unchanged main
  `4e9132e`, so it is not this change. The frontend change does not touch Go.
- `phone-zoom.e2e.mjs`: pass at 320, 360, 390 and 412 px across all 46 screens.
  The pre-existing 320 px failure on `/skills` (the sync-intent line let a long
  host name widen the page) was fixed on main in `SkillCard.svelte`; this branch is
  rebased onto it. The check is green in the merged tree.
- Captures were checked at 1440, 834, 390 and 320 px in light and dark. No
  horizontal overflow was found on the three refreshed pages.

![Lists, desktop, dark](images/ui/lists-rows-desktop.png)
![Lists, desktop, light](images/ui/lists-rows-desktop-light.png)
![Lists, phone](images/ui/lists-rows-phone.png)
![Community, desktop](images/ui/community-lists-desktop.png)
![Community, phone](images/ui/community-lists-phone.png)
![Teams and organisations, desktop](images/ui/teams-groups-desktop.png)
![Teams and organisations, phone](images/ui/teams-groups-phone.png)

**Not checked.** No physical phone or tablet, no screen reader, and no Safari or
Firefox. The checks use Chromium with the workspace fixtures; touch sizes are
measured in the emulated coarse-pointer viewport, not by hand. The Setups page is
the next page under the same contract and is not part of this change.

## Skills and Machines findability — 2 November 2026

Follow-up to the directory pages refresh, built on the merged `5c7463b`. The
contract and rulings are in [the Skills and Machines findability
spec](superpowers/specs/2026-11-02-skills-machines-findability.md). No API, store or
permission change.

**Jump finds skills.** The field is now **Jump to a session, project, skill or
machine**. A skill result carries `Skill · <saved sync intent>` (or its source until
the sync state loads), and choosing it opens `/skills?skill=<id>` and brings that
card into view once. Results keep the order sessions, Projects, skills, machines.

**A created skill says where it is.** The “Skills you create” rows now show the
saved intent first (“Pending on dev-laptop”), then the observed state (“On 2
machines · 1 missing”), then “Not on a machine yet”. A published skill links to its
shelf card; a draft keeps **Sync to machines…** and is never described as installed.
The line says that saved selections and scans are separate.

**Machines can be searched.** The fleet has one labelled field over host, saved
aliases and every skill any agent scope reported, with an honest `1 of 2 machines`
count, a **Clear search** empty state and a mobile layout. A just-added machine stays
visible while a different search is active.

Validation:

- `npm run check`: all unit suites pass, including the new Jump ordering and machine
  matching tests; svelte-check reports zero errors and zero warnings.
- `npm run build`: pass.
- `machines-search.e2e.mjs`, `navigation.e2e.mjs` (skill result and address),
  `first-skills.e2e.mjs` (draft intent), `skills-sync-simple.e2e.mjs` (published shelf
  link), `phone-layout.e2e.mjs`, `phone-zoom.e2e.mjs` and `control.e2e.mjs`: pass at
  desktop and phone widths. The new search spec checks host, alias, skill, empty
  recovery, the count, a 44 px field and no horizontal overflow.
- `go vet ./...`: pass. The full race suite's only local failure remains the
  environment-specific `TestRunReportRefusesAnInteractiveLessScanWithoutServer`,
  which reproduces on unchanged main.
- Captures were checked at 1440 px in dark and at phone width; the three below show
  the new surfaces.

![Jump finds a skill](images/ui/jump-skill.png)
![Skills you create says where the skill is](images/ui/skills-created-state.png)
![Machines filtered by skill](images/ui/machines-search.png)

**Not checked.** No physical phone or tablet, no screen reader, and no Safari or
Firefox. Jump reads the currently loaded shelf; while a shelf filter is active on
Skills, its skill results follow that filtered set. The machine search matches
observed reports, not saved sync intent, so a pending skill does not make a machine
match until a scan reports it.


## Setups under the directory contract — 2 November 2026

The saved setups list now sits in the same collection panel as Lists, Community
and Teams: a live count, a search when there are more than three profiles, one row
anatomy with a revision and relative recency, and an empty search that recovers.
The master-detail layout remains: the detail panel keeps coverage, commands,
revision history and exclusions, and selecting a profile still loads it.

The revision line now reads "Latest revision 2 · 1 kept" instead of "2 of 1"; the
software evidence line has spacing between its name, version and package; the
revision history uses a three-column row.

Validation:

- `npm run check`: pass, including the existing setup profile and directory unit
  suites; svelte-check reports zero errors and zero warnings.
- `npm run build`: pass.
- New `setups.e2e.mjs`: count, search, empty recovery, selection and phone layout
  at 390 and 320 px, with a 44 px search field and no horizontal overflow.
- `empty-states.e2e.mjs` (the wizard copy), `phone-zoom.e2e.mjs` (the `/profiles`
  screen) and `navigation.e2e.mjs` pass.

![Setups, desktop](images/ui/setups-profiles-desktop.png)
![Setups, phone](images/ui/setups-profiles-phone.png)

**Not checked.** No physical phone or tablet and no screen reader. The setup
snapshot and restore paths are CLI flows and were not run by this page change.

## Machine settings: destructive actions in one place — 2 November 2026

The machine card's “Forget a report…” disclosure is gone. Per-scope Forget now
sits in the machine's **Settings → Access**, beside **Revoke live access** and
**Forget this machine**, where every destructive action has the same explanation,
confirmation, and 44 px touch target. The card keeps **Copy rescan command**.

![Machine settings, Access](images/ui/machine-settings-access.png)

Validation: `control.e2e.mjs` checks that the card no longer offers the old
disclosure, that Settings lists **Forget Claude Code…**, and that it opens the
usual **Forget Claude Code on dev-laptop?** confirmation. `phone-zoom.e2e.mjs`
and `phone-dialogs.e2e.mjs` cover the dialog at phone widths. No API change.

## Inbox: Notifications and Support — 2 November 2026

The notification centre and Support now use the same collection panel as the
directory pages. Notifications has a live `4 notifications · 3 unread` count, All
and Unread chips (the Unread figure is the server's authoritative count, not the
loaded page), feed rows that mark themselves read in place, and a preferences
panel where a locked security notice is shown as an **Always on** fact rather than a
disabled checkbox. Support has a ticket panel with a count, search and status chips
whose figures follow the search, plus a recoverable empty state; the Open a ticket
form stays the page's first card and the first thing on a phone.

Activity was left unchanged: it already groups by day and filters by category with
counts.

Validation:

- `npm run check`: pass; svelte-check reports zero errors and zero warnings.
- `npm run build`: pass.
- New `inbox.e2e.mjs`: notification counts, All/Unread, reading a row in place,
  Mark all read, an unread notice older than the newest 50 notifications, the
  locked-preference badge, support counts under a search, status chips, empty
  recovery, 44 px scope targets and no horizontal overflow at 390 and 320 px.
- `phone-zoom.e2e.mjs` covers both pages at 320, 360, 390 and 412 px;
  `navigation.e2e.mjs` and `phone-dialogs.e2e.mjs` pass.

![Notification centre, desktop](images/ui/notifications-centre.png)
![Notification centre, phone](images/ui/notifications-centre-phone.png)
![Support tickets, desktop](images/ui/support-tickets.png)
![Support tickets, phone](images/ui/support-tickets-phone.png)

**Not checked.** No physical phone or tablet and no screen reader. The ticket
detail page and the email outbox were not changed. Activity was not repainted.

## Skills and Sync clarity — 2 November 2026

Two open findings from the Skills and sync UX review:

- **Sync belongs to Machines.** `/sync` now marks the **Machines** top tab current
  (and the phone's Machines bottom tab), with the page's own Sync subtab current.
  The Sync link stays in **More** as a shortcut but is no longer a second current
  page. `/profiles` still marks More, since it has no top-level tab.
- **The shelf source says what it is.** The simple Sync form calls the shelf source
  **Everything on my shelf**; “All my skills” is gone. The note still says new
  skills follow with Keep synced on and that unpublished drafts are chosen
  individually.

The post-create path already names the next step: after saving or publishing a
hosted skill, the notice carries **Put it on a machine →**, and the created-skill
row keeps **Sync to machines…**.

![Sync under Machines](images/ui/sync-machines-nav.png)

Validation: `navigation.e2e.mjs` checks the current tab on `/sync` on desktop and
phone and that `/profiles` still marks More; `skills-sync-simple.e2e.mjs` checks
the new source name. `npm run check` and the production build pass.

## Admin users under the collection contract — 2 November 2026

The Users section now has an invite card of its own and one people panel with a
live count, a search over name/address/role, and **All / Owners / Admins / Members
/ Viewers** chips whose figures follow the search. Each person is one row: identity,
role, tokens, last active, a **Disabled** badge, the inline role select for an owner
and the existing Manage actions. The wide users table and its horizontal scroller
are gone, and the page wrapper is a div so there is one “Users” region rather than
two nested ones.

Validation:

- `npm run check`: pass, including the new `adminUsers` unit suite; svelte-check
  reports zero errors and zero warnings.
- `npm run build`: pass.
- New `admin-users.e2e.mjs`: counts, every role chip, search and empty recovery,
  the disabled badge, inline role changes, Manage actions, 44 px controls and no
  horizontal overflow at 390 and 320 px.
- `single-sign-on.e2e.mjs` (its `/admin/users` case), `phone-zoom.e2e.mjs` (the
  admin users screen) and `navigation.e2e.mjs` pass.

![Admin users, desktop](images/ui/admin-users-desktop.png)
![Admin users, phone](images/ui/admin-users-phone.png)

**Not checked.** No physical phone or tablet and no screen reader. The other Admin
sections and Account pages are unchanged by this pass.

## Admin team usage under the collection contract — 2 November 2026

Team usage now has one report panel: a live skill count, **Download CSV** and
**Refresh**, a summary line for the team, a search over skill name/source/list/tag,
and the existing **List**, **Tag** and **Sort** selects. Each skill is one row with
its list and tag chips, **In use** with its bar, **Saved by**, **Agent reports** and
the Team disclosure. The wide table and its separate mobile card rendering are gone;
the same row stacks on a phone. The **List gaps & people** disclosure remains below.

Validation:

- `npm run check`: pass, including the new `adminTeam` unit suite; svelte-check
  reports zero errors and zero warnings.
- `npm run build`: pass.
- New `admin-team.e2e.mjs`: count and summary, search, List and Tag filters, empty
  recovery, row metrics and Team disclosure, and phone layouts at 390 and 320 px
  with no horizontal overflow.
- `admin-users.e2e.mjs`, `phone-zoom.e2e.mjs` and `navigation.e2e.mjs` pass.

![Admin team usage, desktop](images/ui/admin-team-desktop.png)
![Admin team usage, phone](images/ui/admin-team-phone.png)

**Not checked.** No physical phone or tablet and no screen reader. The drift and
people disclosures were checked only through their existing content, not with a
new browser matrix. The other Admin and Account pages are unchanged.

## Gaffer flat cap, reactions and animation preference — 3 November 2026

The approved portrait wears a brown herringbone flat cap, with the peak centred
above his brow. Every work, attention, error, tea-break and sleeping pose uses the
same shared avatar. The cap tips with his head. Reading glasses, a magnifier,
pencil, stopwatch and notes follow the reported activity.

Gestures play once and settle, with irregular 18–32 second rests during active
work and an occasional blink. The library has 114 contextual work quotes and 23
click/return asides. Active-work quotes rotate every 30 seconds without an
immediate repeat; a phase change updates the quip immediately. Clicking Gaffer,
or activating him with Enter or Space, gets a short reaction and contextual quip,
with a two-second cooldown.

After at least 15 seconds away, returning to active work catches him with a brew
before he startles back to duty. Returning to a finished turn or closed session
catches him asleep before a stretch. Errors, lost sessions, reconnects and pending
questions or approvals take priority. Session switching and tab visibility both
work; stream replay must settle before a welcome reaction.

**Account → Profile → Appearance → Gaffer animation** saves the motion preference
with the account, including for read-only users. Existing accounts migrate with
animation on. Disabling animation, the view's pause button, and the device's
reduced-motion setting stop the avatar while retaining Gaffer, quotes, factual
updates, activity and executive summaries. The preference applies to all avatar
instances, including the preview portraits.

Validation on main `81121d8` plus this change:

- `npm run check`: pass, with zero Svelte errors or warnings.
- `npm run build`: pass, retaining the existing large-chunk warning.
- `gafferProgress.test.mjs`: quote variation, return poses and priority, failed
  closed sessions, current-turn progress, replay and executive summaries.
- `gaffer-progress.e2e.mjs`: gestures settle between events; quote timing, pause,
  click cooldown, keyboard controls, leaving and returning to sessions, error and
  approval priority, animation off without hiding summaries, timer/replay, and
  both themes at 320, 390 and 768 px.
- `account-profile.e2e.mjs`: preference saved and retained after reload, with phone
  layouts at 320 and 390 px.
- `chat.e2e.mjs` and `chat-recovery.e2e.mjs`: pass.
- `go vet ./...`: pass. Focused race-enabled profile API and migration tests pass,
  including partial updates, viewer preferences, account isolation and reopen.
- The full local Go race run was stopped after
  `TestCloseKillsOrphanedGroupMembers` failed. That failure also reproduces on the
  clean starting revision; the process-cleanup code is unchanged by this PR.

The screenshots below use the real shared components and scripted activity. The
GIF shows enlarged tea-break and sleeping return reactions over 70 frames at
10 frames per second. All visible cap peaks were checked for central alignment.

![Gaffer working, desktop](images/ui/gaffer-working-desktop.png)
![Gaffer executive summary, desktop](images/ui/gaffer-summary-desktop.png)
![Gaffer tea-break and sleeping returns](images/ui/gaffer-animation.gif)
![Gaffer summary, phone light](images/ui/gaffer-summary-phone-light.png)
![Gaffer summary, phone dark](images/ui/gaffer-summary-phone-dark.png)
![Gaffer activity and return mocks](images/ui/gaffer-personality-mocks.png)

Run `node tests/serve-fixture.mjs gaffer-review` from `web/` for the interactive
mock, or use `gaffer-progress` for the full scripted chat.

**Not checked.** No physical phone or tablet, screen reader, Safari, Firefox or
live provider. The fixtures use a scripted stream and do not modify a project.

## Admin ticket queue under the collection contract — 2 November 2026

The admin Support queue now has one **Ticket queue** panel with a live count and
**Refresh**, a search and **Open / Waiting / Closed / All** chips whose figures
follow the search. The queue reads all tickets once and filters in the browser, so
status changes do not re-fetch. Each row keeps its subject, number, opener/team,
message count, age, compact status badge and assignee. The conversation detail,
thread and composer are unchanged.

Validation:

- `npm run check`: pass, including the new `adminTickets` unit suite; svelte-check
  reports zero errors and zero warnings.
- `npm run build`: pass.
- New `admin-tickets.e2e.mjs`: count and status chips, search, empty recovery,
  selected ticket and conversation, and phone layouts at 390 and 320 px with no
  horizontal overflow.
- `phone-zoom.e2e.mjs` and `navigation.e2e.mjs` pass.

![Admin support queue, desktop](images/ui/admin-tickets-desktop.png)
![Admin support queue, phone](images/ui/admin-tickets-phone.png)

**Not checked.** No physical phone or tablet and no screen reader. The reply/note
composer was checked through the existing detail assertions, not a new messaging
matrix.

## Admin email outbox under the collection contract — 2 November 2026

The admin Email outbox now has one **Outbox** panel with a live message count and
**Refresh**, a search over subject, recipient, template, last error and id, and
**All / Queued / Sending / Held / Delivered / Failed / Bounced** chips whose figures
follow the search. The outbox is read once and filtered in the browser. Each message
is one row with its subject, template and sign-in marker, recipient, state, age,
tries, next attempt, last error and a **Resend** action only when the server offers
one. The wide table and its horizontal scroller are gone. The mail server summary,
form, checks, DNS result and held-mail warning are unchanged.

Validation:

- `npm run check`: pass, including the new `adminMail` unit suite; svelte-check
  reports zero errors and zero warnings.
- `npm run build`: pass.
- New `admin-email.e2e.mjs`: count and every state chip, search by subject and
  error, empty recovery, an unreadable outbox and its retry, row anatomy and resend
  offer, and phone layouts at 390 and 320 px with no horizontal overflow.
- `phone-zoom.e2e.mjs` (the admin email screen) and `navigation.e2e.mjs` pass.

![Admin email outbox, desktop](images/ui/admin-email-desktop.png)
![Admin email outbox, phone](images/ui/admin-email-phone.png)

**Not checked.** No physical phone or tablet and no screen reader. Saving settings,
resending and the connection/DNS checks were not exercised by a new browser matrix;
the existing form and actions were left in place.

## Admin notification defaults under one panel — 2 November 2026

The admin Notifications page now has one **Notification defaults** panel with a live
count of the kinds and **Save defaults** in its head. The owner/admin note sits
beneath, and the kinds keep their area fieldsets: Machines, Sync, Support, Security,
and any others the server offers. Each editable row keeps **On**, **Delivery** and,
for staff notices, **Owner** and **Admins**. A locked kind such as a security notice
keeps its sentence and has no controls; the save payload leaves it out. An
unreadable list offers **Try again**, and the phone layouts stack each row.

Validation:

- `npm run check`: pass, including the new `adminNotifications` unit suite;
  svelte-check reports zero errors and zero warnings.
- `npm run build`: pass.
- New `admin-notifications.e2e.mjs`: panel count, every group, the locked security
  row with no controls, a staff row's three controls, a save's payload, an
  unreadable list and its retry, and phone layouts at 390 and 320 px with no
  horizontal overflow.
- `phone-zoom.e2e.mjs` (the admin notifications screen) and `navigation.e2e.mjs`
  pass.

![Admin notification defaults, desktop](images/ui/admin-notifications-desktop.png)
![Admin notification defaults, phone](images/ui/admin-notifications-phone.png)

**Not checked.** No physical phone or tablet and no screen reader. The empty list
was not exercised by a new browser matrix; its panel rendering is shared with the
other admin sections.

## Admin backup copies and runs under the collection contract — 2 November 2026

Admin → Backups now has two collection panels. **Backup copies** carries a live
count, search and **All / This machine / Off-site / Damaged** chips whose figures
follow the search; a copy can be in both location chips and is **Damaged** only after
**Verify** finds a problem. Each copy row has its id and verification badge, taken
time, size and version, location tags, the damaged problem, and the existing Verify,
Download, Restore and Delete actions. **Recent runs** carries a count, search and
**All / Succeeded / Failed / Running** chips, with one row per trigger, start time,
outcome, size, destination and error. The wide tables and their horizontal scrollers
are gone. The key and schedule cards, findings, schedule form, destinations, import,
restore and confirmations are unchanged.

Validation:

- `npm run check`: pass, including the new `adminBackups` unit suite; svelte-check
  reports zero errors and zero warnings.
- `npm run build`: pass.
- New `admin-backups.e2e.mjs`: both panel counts, every chip, copy and run search,
  empty recovery, a verify that marks a copy damaged, and phone layouts at 390 and
  320 px with no horizontal overflow.
- `phone-zoom.e2e.mjs` (the admin backups screen) and `navigation.e2e.mjs` pass.

![Admin backup copies and runs, desktop](images/ui/admin-backups-desktop.png)
![Admin backup copies, phone](images/ui/admin-backups-phone.png)

**Not checked.** No physical phone or tablet and no screen reader. Download, restore,
delete, destination editing and import were not exercised by a new browser matrix;
their controls were left in place.

## Admin settings under one panel — 2 November 2026

Admin → Settings now has one **Instance settings** panel with a count of the six
settings and **Save settings** in its head. The settings are grouped into **Background
jobs** (metadata refresh, topic seed, empty reet-server report retention) and **Sharing
and identity** (read-only list links, per-person rollup rows, instance name). Saving
sends every value and reports **Sorted. Settings saved.** A non-owner sees the six
values as labelled facts with no Save action. The **Approvals**, **Repository
maintenance** and **Software artifact mirror** cards keep their immediate saves and now
appear only on Settings, not at the bottom of every Admin section.

Validation:

- `npm run check`: pass; svelte-check reports zero errors and zero warnings.
- `npm run build`: pass.
- New `admin-settings.e2e.mjs`: panel count, both groups, the save payload, the
  YOLO, branch-prune and mirror writes, caching the artifact, the three blocks being
  absent from Activity, and phone layouts at 390 and 320 px with no horizontal
  overflow.
- `phone-zoom.e2e.mjs` (the admin settings screen) and `navigation.e2e.mjs` pass.

![Admin settings, desktop](images/ui/admin-settings-desktop.png)
![Admin settings, phone](images/ui/admin-settings-phone.png)

**Not checked.** No physical phone or tablet and no screen reader. The read-only
non-owner view and a failed save were not exercised by a new browser matrix.

## Admin activity under the collection contract — 2 November 2026

Admin → Activity now has one **Recent activity** panel with a live count, a search
and **All / Agents / Projects / Skills / Lists / Account / Admin** chips whose figures
follow the search. The page shows the newest 100 events the server sends rather than
slicing them to 20. Each row keeps the existing sentence, adds its area and relative
age, and keeps the exact time and source in the title. Search reads the sentence,
actor, source, action, raw detail and area, so a ticket number, host or skill name
finds its events. The area chips are exclusive and add up to All.

Validation:

- `npm run check`: pass; svelte-check reports zero errors and zero warnings.
- `npm run build`: pass.
- New `admin-activity.e2e.mjs`: panel count, every area chip, search by event text
  and detail, empty recovery, an area filter, and phone layouts at 390 and 320 px
  with no horizontal overflow.
- `phone-zoom.e2e.mjs` (the admin activity screen) and `navigation.e2e.mjs` pass.

![Admin activity, desktop](images/ui/admin-activity-desktop.png)
![Admin activity, phone](images/ui/admin-activity-phone.png)

**Not checked.** No physical phone or tablet and no screen reader. The empty
no-events state and a failed status read were not exercised by a new browser matrix.

## Account sessions under the collection contract — 2 November 2026

Account → Sessions now has one **Your sessions** panel with a live count, search and
**All / This browser / Other browsers** chips whose figures follow the search. Each
row has the friendly browser and device, the **this browser** tag, its last-seen and
signed-in times, and **Sign out** for every other browser. **Refresh** and **Sign out
the others** live in the panel head; the bulk action is not narrowed by the search or
chip. Search reads the friendly device, not the raw user-agent string, so Chrome's
user-agent does not match “Safari”. The first read shows a skeleton, an empty search
offers **Clear filters**, and the separate **Session / Sign out** card remains below.

Validation:

- `npm run check`: pass; svelte-check reports zero errors and zero warnings.
- `npm run build`: pass.
- New `account-sessions.e2e.mjs`: panel count, all three chips, search by browser,
  empty recovery, the other-browser filter, one sign-out and the bulk sign-out, and
  phone layouts at 390 and 320 px with no horizontal overflow.
- `phone-zoom.e2e.mjs` (the account sessions screen) and `navigation.e2e.mjs` pass.

![Account sessions, desktop](images/ui/account-sessions-desktop.png)
![Account sessions, phone](images/ui/account-sessions-phone.png)

**Not checked.** No physical phone or tablet and no screen reader. A failed sessions
read was not exercised by a new browser matrix.

## Account API tokens under the collection contract — 2 November 2026

Account → API tokens now separates **Create a token** into its own card and puts the
tokens in one **Personal API tokens** panel with a live count, search and **All /
Used / Never used** chips whose figures follow the search. Each row has the token
name, created and last-used time, and the existing **Revoke** action with its
confirmation. A token with no recorded use is **Never used**. Creating a token adds
it to the list and keeps the one-time secret in the create card. The first read shows
a skeleton, an empty search offers **Clear filters**, and viewer accounts keep their
message.

Validation:

- `npm run check`: pass; svelte-check reports zero errors and zero warnings.
- `npm run build`: pass.
- New `account-tokens.e2e.mjs`: panel count, all three chips, search, empty recovery,
  creating a token and its one-time secret, revoking a token, and phone layouts at
  390 and 320 px with no horizontal overflow.
- `phone-zoom.e2e.mjs` (the account tokens screen) and `navigation.e2e.mjs` pass.

![Account API tokens, desktop](images/ui/account-tokens-desktop.png)
![Account API tokens, phone](images/ui/account-tokens-phone.png)

**Not checked.** No physical phone or tablet and no screen reader. A failed token
read or a failed create was not exercised by a new browser matrix.

## Account profile under one panel — 2 November 2026

Account → Profile now has one **Your preferences** panel with a count of the eight
preferences and **Save profile** in its head. The preferences are grouped into
**Identity** (name), **Appearance** (theme, time zone, dates), **Shelf and terminal**
(terminal history default, shelf layout, default cards) and **Publishing** (hosted
skill prefix). A profile with no stored date format now shows **This device's order**
instead of a blank select, and saving reports **Reet, defaults saved.** A viewer's
name remains read-only while the other preferences are editable.

Validation:

- `npm run check`: pass; svelte-check reports zero errors and zero warnings.
- `npm run build`: pass.
- New `account-profile.e2e.mjs`: panel count, the four groups, the blank-date
  fallback, the save payload and phone layouts at 390 and 320 px with no horizontal
  overflow.
- `phone-zoom.e2e.mjs` (the account profile screen) and `navigation.e2e.mjs` pass.

![Account profile, desktop](images/ui/account-profile-desktop.png)
![Account profile, phone](images/ui/account-profile-phone.png)

**Not checked.** No physical phone or tablet and no screen reader. A failed save and
the viewer read-only name were not exercised by a new browser matrix.

## Account password under one panel — 2 November 2026

Account → Password now has one **Password** panel with a count of the three fields and
**Change password** in its head. The three fields keep their minimum length and
autocomplete hints. Different new passwords show **The new passwords do not match.**
before any request; a successful change sends the same body as before, reports
**Password changed. Every other session was signed out. API tokens and MCP connections were kept.** and reloads the session
list. The panel note still says every other browser is signed out while this one
stays.

Validation:

- `npm run check`: pass; svelte-check reports zero errors and zero warnings.
- `npm run build`: pass.
- New `account-security.e2e.mjs`: panel count, the mismatch path sending no request,
  the successful request body and notice, and phone layouts at 390 and 320 px with no
  horizontal overflow.
- `phone-zoom.e2e.mjs` (the account security screen) and `navigation.e2e.mjs` pass.

![Account password, desktop](images/ui/account-security-desktop.png)
![Account password, phone](images/ui/account-security-phone.png)

**Not checked.** No physical phone or tablet and no screen reader. A failed password
change was not exercised by a new browser matrix.

## Account MCP clients under the collection contract — 2 November 2026

Account → MCP access now has one **Connected clients** panel with a live count, search
and **All / OAuth / Bearer token** chips whose figures follow the search. The kind chips
are exclusive, so the two figures add up to All. Each connection keeps its card with
name, kind, state, permission, last use, expiry and the existing Manage, Pause/Resume,
Replace token and Revoke actions. Search reads the name and kind. An empty search
offers **Clear filters**, and **Revoke all connections** stays below the panel. The
connect card, status line, Browser WebMCP panel and manual bearer-token form are
unchanged.

Validation:

- `npm run check`: pass; svelte-check reports zero errors and zero warnings.
- `npm run build`: pass.
- New `account-mcp.e2e.mjs`: panel count, all three kind chips, search, empty
  recovery, the OAuth filter, pausing a connection and phone layouts at 390 and 320 px
  with no horizontal overflow.
- `phone-zoom.e2e.mjs` (the account MCP screen) and `navigation.e2e.mjs` pass.

![Account MCP access, desktop](images/ui/account-mcp-desktop.png)
![Account MCP access, phone](images/ui/account-mcp-phone.png)

**Not checked.** No physical phone or tablet and no screen reader. A failed connection
read or a failed pause was not exercised by a new browser matrix.

## Skill card: large fleets and unconfirmed machines — 2 November 2026

A shelf card with more than three reported machines now collapses its badges into one
summary button: `On 2 of 4 · 1 missing · 1 not confirmed`. Pressing it expands the
card and shows every machine badge. Three or fewer machines keep the existing badges.
A machine whose scan is stale or incomplete now offers **Add now** as well as
**Not confirmed**; the action queues the existing scan job and says **Scan requested
for pi. Add code-review once the scan is complete.** It never pretends the skill was
installed. The ⋯ menu says **Scan and add on pi** for that machine, and an offline
unconfirmed machine is refused with the reconnect message.

Validation:

- `npm run check`: pass, including the new `installationSummary` cases in
  `machines.test.mjs`; svelte-check reports zero errors and zero warnings.
- `npm run build`: pass.
- `skill-card.e2e.mjs` now covers the four-machine summary and expansion, the
  unconfirmed Add now queueing a scan, and the summary's 44 px target on 390 and
  320 px phones.
- `phone-zoom.e2e.mjs` and `navigation.e2e.mjs` pass.

![Skill card fleet summary](images/ui/skill-card-fleet-summary.png)
![Skill card scan before add](images/ui/skill-card-scan-add.png)

**Not checked.** No physical phone or tablet and no screen reader. A scan that never
reports, and the per-machine picker on the Machines page, were not exercised by this
pass.

## Machines: add a skill from the machine card — 2 November 2026

A machine card's menu now offers **Add a skill…** for a writer with an enrolled agent.
The picker lists shelf skills with a linked source, marks the ones already installed
with **Installed** and no Add button, and filters by name or source. Adding a skill
reuses `installSkillOnMachine`, so it saves the existing additive intent, reuses a
fresh saved set, or asks for a rescan when the machine has no recent complete scan.
A normal add says **Installing {skill} on {machine}. Follow it on the card.**; a
scan-first add says **Scan requested for {machine}. Add {skill} once it reports.**
The menu item is disabled when the machine has no enrolled agent.

Validation:

- `npm run check`: pass; svelte-check reports zero errors and zero warnings.
- `npm run build`: pass.
- New `machine-add-skill.e2e.mjs`: opens the picker from the card menu, checks the
  installed and available rows, adds a skill and asserts the saved-intent and run
  bodies, and checks the phone layout at 390 and 320 px with no horizontal overflow
  and 44 px search/add targets.
- `control.e2e.mjs`, `phone-zoom.e2e.mjs` and `navigation.e2e.mjs` pass.

![Add a skill from a machine, desktop](images/ui/machine-add-skill-desktop.png)
![Add a skill from a machine, phone](images/ui/machine-add-skill-phone.png)

**Not checked.** No physical phone or tablet and no screen reader. Removing a skill
from a machine remains a separate follow-up.

## Skill removal prepared in Sync — 2 November 2026

An installed skill badge now offers **Remove…** for a writer when that machine has a
saved sync set. The link names the skill and machine for assistive tech and opens
`/sync?machine=<host>&remove=<skill id>`. Sync selects the machine, opens **Advanced
sync**, switches to **Exact set**, unticks the named skill and says **Removal
prepared. Review the exact set below, then save; no files change until you preview
and approve.** Opening the link makes no API write. If the exact set would remove
other extras, the existing counts, differences and confirmation show them; shelf
entries, notes and machine files are untouched until the person saves, previews and
approves.

Validation:

- `npm run check`: pass; svelte-check reports zero errors and zero warnings.
- `npm run build`: pass.
- `skill-card.e2e.mjs` checks the link's accessible name and URL.
- New `sync-remove.e2e.mjs` checks the prepared exact-set review, the unticked skill,
  the kept selection, no write, and the phone layout at 390 and 320 px.
- `control.e2e.mjs` and `phone-zoom.e2e.mjs` pass.

![Sync prepared for a skill removal](images/ui/sync-remove-prepared.png)

**Not checked.** No physical phone or tablet and no screen reader. The save, preview
and approval steps are the existing flow and were not re-run in this new matrix.

## Machines: timestamps, Commands, icons, attention order — 2 November 2026

Absolute times on machine cards and in sync activity now follow the account's time
zone and date order, without seconds; the card's own recency stays relative and the
absolute is in the title. The Commands dialog keeps its header close and drops the
duplicate footer Done. Machine setup arrows, the Commands and Settings closes and the
card overflow control share `Icon.svelte` instead of text glyphs. With more than six
machines, a Status select orders and filters the fleet by action, review, working,
attention, setup and synced; search and status combine, setup and paused machines
count as needing attention, and an empty result clears both. The card's connection
dot now follows the agent: green online, amber paused, hollow offline.

Validation:

- `npm run check`: pass, including the new `time.test.mjs` cases; svelte-check reports
  zero errors and zero warnings.
- `npm run build`: pass.
- New `machines-fleet.e2e.mjs` checks attention order, the status filter and counts,
  empty recovery with `Clear filters`, the paused dot, and the 44 px filter at 390 and
  320 px with no horizontal overflow.
- `machines-search.e2e.mjs`, `control.e2e.mjs` and the Commands case in
  `phone-dialogs.e2e.mjs` pass with the renamed controls.
- `phone-zoom.e2e.mjs` selected Machines screens pass at 320, 360, 390 and 412 px;
  `navigation.e2e.mjs` passes.

![Machines fleet with status filter](images/ui/machines-fleet-status.png)

**Not checked.** No physical phone or tablet and no screen reader. The profile date
order was unit-tested, not exercised with a signed-in account in a browser.

## Skills and sync vocabulary — 3 November 2026

User-facing copy on Skills, Sync, written skills and the machine cards now uses one
glossary: **skill**, **shelf**, **machine**, **install location**, **sync plan** and
**Sync**. “Desired set”, “saved set”, “scope”, “environment”, “target” and
“destination” are gone from the rendered advanced panel. Sync appears only as a
Machines subtab; More no longer duplicates it. The authoring page is **Write a
skill**, and a saved draft, renamed skill or published skill ends with **Next: Put
it on a machine** linking to Sync with that skill selected. At this stage a
published written skill still appeared in **Skills you write** with an **On your
shelf** link; the one-card pass below removes that duplicate.

Validation:

- `npm run check`: pass; svelte-check reports zero errors and zero warnings.
- `npm run build`: pass.
- New `sync-vocabulary.e2e.mjs` opens Advanced sync and fails if the rendered text
  contains desired/saved set, scope, environment, target, destination or agent
  group; it checks the Machine select, install-location heading, **Sync plans**,
  **Edit sync plan**, the single Sync place under Machines, the **Write a skill**
  title and the next-step link.
- `control.e2e.mjs`, `sync-remove.e2e.mjs`, `skills-sync-simple.e2e.mjs`,
  `navigation.e2e.mjs`, `account-profile.e2e.mjs`, `phone-layout.e2e.mjs`,
  `machine-import.e2e.mjs`, `skill-card.e2e.mjs`, `add-machine.e2e.mjs` and
  `first-skills.e2e.mjs` pass.
- `phone-zoom.e2e.mjs` selected Sync, Skills and Write a skill screens pass at 320,
  360, 390 and 412 px.

![Sync with one vocabulary](images/ui/sync-vocabulary-desktop.png)
![Sync vocabulary on a phone](images/ui/sync-vocabulary-phone.png)
![Write a skill with its next step](images/ui/write-skill-desktop.png)
![Write a skill on a phone](images/ui/write-skill-phone.png)

**Not checked.** No physical phone or tablet and no screen reader. The one-card
pass below carries the written-skill and shelf-card merge.

## One card per written skill — 3 November 2026

A published written skill now appears once on the Skills page: its shelf card.
The writing block is **Your drafts**, listing only unpublished skills. The shelf
card's quick actions add **Edit written skill**, which opens the authoring page
with that skill selected. Publishing a draft removes it from **Your drafts** and
adds the shelf card after the shelf reloads; unpublishing on the authoring page
brings the draft back. The authoring page's skill list adds a **Machines** line
for every skill, reading the saved sync plan first and complete scans second.

Validation:

- `npm run check`: pass; svelte-check reports zero errors and zero warnings.
- `npm run build`: pass.
- New `written-skill-record.e2e.mjs`: checks the drafts-only block, one
  published shelf card, the **Edit written skill** link, publish movement,
  unpublish movement, and **Machines: Set to sync… / Not on a machine yet** on
  the authoring page; it also asserts no unexpected API reads.
- `skillSync.test.mjs` covers the saved-plan-first and observed-scan fallbacks.
- `skills-sync-simple.e2e.mjs`, `sync-vocabulary.e2e.mjs` and
  `first-skills.e2e.mjs` pass.
- `phone-zoom.e2e.mjs` selected Skills and Write a skill screens pass at 320,
  360, 390 and 412 px.

![One card for a written skill](images/ui/written-skill-skills-desktop.png)
![Your drafts on a phone](images/ui/written-skill-skills-phone.png)
![Machines on the authoring page](images/ui/written-skill-authoring-desktop.png)
![Machines on the authoring page, phone](images/ui/written-skill-authoring-phone.png)

**Not checked.** No physical phone or tablet and no screen reader. The two
server records behind a written skill and its shelf entry are still separate
tables; the lifecycle pass below gives them one hide/show lifecycle.

## Written-skill lifecycle — 3 November 2026

The shelf card for a written skill is now a hidden projection of the hosted
skill. Publishing unhides it and refreshes its metadata. Unpublishing hides it,
so the shelf card disappears while its tags, notes and list membership stay for a
later republish. Renaming moves the projection and its references with the hidden
state intact. Deleting removes the hosted content and its sync binding, and hides
the projection so another person's shelf data is not destroyed. The open shelf,
per-person shelf and counts, shared-list rows and counts, admin rollup and export
all exclude hidden rows.

Validation:

- `go test ./internal/store ./internal/api`: pass.
- New `TestHostedDraftHidesItsShelfProjectionAndKeepsItsData` covers publish,
  draft, rename while hidden, republish with notes intact, delete, the open shelf,
  the per-person shelf, and a shared list's rows and count.
- `TestHostedSkillsPublicationAndOwnership` now checks that a draft disappears
  from the author's and another person's shelves, returns on republish, and
  disappears after delete without colliding with another author's same-named
  skill.
- `go test ./internal/backup`: pass.
- `go vet ./...`: pass.

**Not checked.** No physical phone or tablet and no screen reader on the API
paths. The hosted content and its shelf projection remain separate tables with
one lifecycle; no schema merge is claimed.

## Private drafts in the session skill picker — 3 November 2026

The session picker's **Your skills** group now installs a private draft as well
as a published skill. A draft row says **Your skill · private draft** and has the
same **Install** button. The install uses the controller-private revision through
the existing preview/approve path, so nothing is published and no public URL is
created. A newly created saved set is named **My written skills**. A skill
deleted between listing and install returns **missing** and reloads the picker;
a draft whose private revision cannot be prepared returns **unavailable** and
shows the reason.

Validation:

- `npm run check`: pass; svelte-check reports zero errors and zero warnings.
- `npm run build`: pass.
- `chat.e2e.mjs`: both reet rows offer Install, the draft source line reads
  **Your skill · private draft**, and a missing skill closes and reloads the
  picker; the rest of the install, cancel, retry, review, phone and keyboard matrix
  passes.
- `skills.test.mjs` checks the **Your skills** group label.
- `store_skill_install_test.go` installs the draft fixture and checks a private
  desired source and the **My written skills** set name.
- `terminal_skills_install_test.go` checks the draft install job, private source,
  source name and the `missing` refusal.
- `go test ./internal/store ./internal/api` and `go vet ./...`: pass.

![A private draft offers Install in the session picker](images/ui/session-skill-drafts.png)

**Not checked.** No physical phone or tablet and no screen reader. No install was
run against a live machine; the browser mock and the store/API fixtures cover the
request, source and job state.


## Active session actions (4 November 2026)

Session identity and frequent controls occupy separate rows. Theatre view stays in the header; phone icons have visible
captions. Interface and approvals remain directly available, with new-terminal actions alongside them. More contains
management only, with no duplicates of the visible controls. Standalone terminal panes keep their Theatre control.

Checked with `web/tests/sessions.e2e.mjs` on desktop, tablet, 390 px and 320 px phones, plus phone landscape, in light and
dark. The regression checks touch sizes, viewport bounds, menu contents, disabled reasons, keyboard focus and unchanged
chat stream identity when toggling Theatre. Terminal workspace checks include renderer fit and keyboard bounds. The
landscape phone test accounts for the newly visible controls row and keeps at least four visible terminal rows in its
172 px keyboard viewport; Maximise remains available for more space. Handoff: [session actions](handoffs/session-actions.md).

[Desktop light](images/ui/session-actions-desktop-light.png) · [Desktop dark](images/ui/session-actions-desktop-dark.png) ·
[Tablet light](images/ui/session-actions-tablet-light.png) · [Tablet dark](images/ui/session-actions-tablet-dark.png) ·
[Phone light](images/ui/session-actions-phone-light.png) · [Phone dark](images/ui/session-actions-phone-dark.png)


## Live Gaffer controls (4 November 2026)

`web/tests/chat-controls.e2e.mjs` exercises active-turn model and effort changes, server queue retention after a reload,
Send now / Stop and send and explicit acknowledgement before retrying uncertain delivery. Checked at desktop (1360 px)
and phone (390 px) widths in light and dark, with no page overflow or browser errors. Existing OpenCode, Claude, Codex
and chat recovery browser suites also pass. The new suite runs in the terminal-browser workflow.

[Desktop light](images/ui/gaffer-live-desktop-light.png) · [Desktop dark](images/ui/gaffer-live-desktop-dark.png) ·
[Phone light](images/ui/gaffer-live-phone-light.png) · [Phone dark](images/ui/gaffer-live-phone-dark.png)


## Startup and backlog options (4 November 2026)

`web/tests/launch-options.e2e.mjs` checks the workspace Start an agent modal, Home Start a session modal and backlog
creation/reload/edit at 1360 px and 390 px. Model and native effort appear together and are carried in the create/save
payloads; backlog reload preserves both. The phone modal scrolls its fields while keeping Start reachable. No horizontal
overflow or browser errors were observed. Pure UI tests cover older connectors and absent thought-level options; backend
race tests check independent capability negotiation, startup confirmation/refusal and saved backlog Start persistence.
Legacy Codex and Start an agent browser suites also pass. No physical phone, Safari or live paid-provider turn was checked.

| Flow | Desktop | Phone |
| --- | --- | --- |
| Workspace start | [View](images/ui/start-agent-options-desktop.png) | [View](images/ui/start-agent-options-phone.png) |
| Home start | [View](images/ui/start-session-options-desktop.png) | [View](images/ui/start-session-options-phone.png) |
| Saved backlog edit | [View](images/ui/backlog-options-desktop.png) | [View](images/ui/backlog-options-phone.png) |


## Agent image previews (4 November 2026)

`web/tests/chat-previews.e2e.mjs` passes at 1360 px and 390 px in light/dark themes. It checks an authenticated image fetch,
offline refusal followed by Retry, successful browser decoding, the full-size keyboard viewer, Escape/focus return,
reload/replay, explicit size-limit feedback, no horizontal overflow and object URL cleanup when history is retired.
The fixture uses a real PNG screenshot. Backend tests separately cover actual PNG capture, restart persistence,
cross-session/account refusal, path escapes, special files, cache expiry/quota, sparse tool completions, bounded chunks,
content hashes, negotiation and production reply filtering. No live provider, physical phone, Safari or Windows run was made.

[Desktop light](images/ui/agent-preview-desktop-light.png) · [Desktop dark](images/ui/agent-preview-desktop-dark.png) ·
[Phone light](images/ui/agent-preview-phone-light.png) · [Phone dark](images/ui/agent-preview-phone-dark.png)


## Gaffer foreground repertoire, 4 November 2026

The periodic performance used to replay the current work-phase gesture. Tea was mostly visible after returning from an absent tab. Ambient performances now keep recent history across routine tool updates, avoid the last three choices and include a brew by the second performance, then at least once in six. Quiet intervals are 12–20 seconds during work and 22–30 seconds when stopped.

Two additional compressed sprite sheets add a head scratch, chin rub, ear scratch, glances, nose twitch and a resting head. The reviewed scratch artwork removes duplicate lowered-arm fragments and keeps the marked sleeves white. A resting head is chosen only for idle/ended turns and wakes immediately for new work. None of these gestures changes session state, tool facts or the handover.

Routine phase updates preserve an in-flight performance and its animation element. Questions, approvals, connection trouble, errors and cancellation take precedence immediately. Per-card pause, account animation preference, reduced motion and hidden-tab suspension remain effective. Paused and reduced-motion portraits use their neutral final frame.

The clock-driven browser regression covers foreground tea, a tool update during a performance, completion during a brew, idle rest, immediate wake, approval interruption and reduced motion. Artwork checks cover all four frames of the six new performances in both themes, including transparent surrounds and the app's actual ink colours. The existing return, interaction, progress and minimised-card browser suites also pass.

Reproduce these captures with `node web/tests/gaffer-variety-capture.mjs` after installing the web dependencies and FFmpeg.

[Motion preview from the real components](images/ui/gaffer-ambient-performances.gif)

![The actual repertoire in the dark theme](images/ui/gaffer-ambient-review-dark.png){ loading="lazy" }

![The actual repertoire in the light theme](images/ui/gaffer-ambient-review-light.png){ loading="lazy" }

## Sync with skills that cannot sync, 5 November 2026

Pressing **Sync all machines** is the whole job. One skill that could not come across
used to stop it for every machine: a name two sources shared, a written skill that
could not be stored, and a machine-only skill whose machine was switched off each
froze the library, and the Sync card showed a red banner per skill with raw codes such
as `capture_failed`. The card now says what is true in one calm note and everything
that can sync does.

- `sync-left-out.e2e.mjs` reproduces the reported account with fixtures: eight written
  skills that cannot be stored, a skill whose copy failed twice, three failed machine
  copies, three shared names, and three machines (offline, online, automatic sync off).
  It checks that there is one note rather than a banner per skill, that skills left
  out for the same reason share one line, that no skill name is said twice in a row,
  that no raw error code or **View private copy** row appears, that the machine rows
  stay honest, that shared names are explained in the library list as information, and
  that nothing overflows horizontally. It runs at phone and desktop width in both
  themes; `REET_CAPTURE=<dir>` saves the screenshots. A last scenario has a copy fail
  while the card is open and checks that its reason appears with no reload: the library
  list is not polled, so the card reads it again when any copy changes state.
- `first-skills.e2e.mjs` (`sync-draft`) still shows a skill that cannot be stored with
  its reason and marks it **Left out for now** in the library list.
- `skills-sync-simple.e2e.mjs`, `machine-skill-sync.e2e.mjs`, `machine-add-skill.e2e.mjs`,
  `machine-import.e2e.mjs`, `machines-fleet.e2e.mjs`, `sync-remove.e2e.mjs` and
  `control.e2e.mjs` pass unchanged.
- `librarySync.test.mjs` covers which copy requests are shown (only the newest per skill,
  never a failed one), the grouping and wording of what was left out, and the shared-name
  note. `syncOverview.test.mjs` checks that saving private copies shows as work in
  progress, not as **Sync needs attention**.
- `software.test.mjs` checks the Fleet software notes. A machine that was not
  connected when its turn came is skipped and says nothing was changed on it. A
  connection that dropped mid-apply is a failure with its own wording, never described
  as "wasn't connected".
- The controller side is covered by store and API tests: a shared name, a skill that
  cannot be stored, a machine-only skill on an offline machine, a copy waiting for a
  review, and the storage that used to fill for good. Each fails without its change.

## One press, 5 November 2026

Sync asked for a second click and a lot of reading. The Sync page now opens with one
sentence ("Everything is in sync.", "1 machine needs syncing.", "Syncing your
machines…") and one button. **Sync all machines** works in place from the Skills
header, the toast after adding a skill and the notice after saving a written skill.
Fleet software is one sentence and one **Update N machines** button.

- `skills-sync-simple.e2e.mjs` checks the sentence for a machine that is behind, a
  refusal, the syncing state with one machine off and one paused, in sync with a
  machine off or paused, every machine off (it only promises to sync later), every
  machine paused (no button), an empty fleet and a read-only account. It runs at
  phone and desktop width in both themes.
- `sync-in-place.e2e.mjs` presses each of the three buttons and checks that the page
  stays where it is and the activity dock shows the fleet syncing. When there is
  nothing to start, one line says "Everything is in sync."; a refusal reads as a toast
  and the button is ready again. With no machine, or on a read-only account, the
  entry points still open Sync. With the in-place behaviour switched off, five of its
  sections fail.
- `fleet-software.e2e.mjs` checks the one sentence and one button, that pressing it
  starts one batch of exactly the machines that can update with no second
  confirmation, that a machine which is not connected is skipped and the button is
  offered again for it, that the states with nothing to press say why, that choosing
  by hand keeps its confirmation, that a stopped batch names the machine, and that a
  refused start says why. Two deliberate breakages each fail it.
- `fleetSync.test.mjs` and `software.test.mjs` cover the sentences: a machine between
  two of its folders is still syncing, automatic sync off outranks offline, and a
  machine that cannot be updated right now is named and left out of the button.
- `TestSyncAllMachinesTriesAgainAfterAFailedOrCancelledAttempt` pins that pressing
  Sync tries a machine again after a failed or cancelled attempt while the machine's
  own polls do not. It fails if the retry on press is removed.
- `terminal-browser.yml` now runs `sync-left-out.e2e.mjs`, `sync-in-place.e2e.mjs` and
  `fleet-software.e2e.mjs`; the first had been missing. `control.e2e.mjs` waits for
  the request it asserts on instead of reading it straight after the click, which
  made it fail intermittently.
- `first-skills.e2e.mjs`, `navigation.e2e.mjs`, `empty-states.e2e.mjs`,
  `skill-card.e2e.mjs`, `sync-activity.e2e.mjs` and the other Sync and Skills tests pass
  unchanged. `sync-vocabulary.e2e.mjs` now expects the button where the notice used to
  link.

## Ask once before the software update, 6 November 2026

The **Update N machines** button in Fleet software started a batch the moment it was
pressed. It now asks once first (*Update 2 machines?*), naming the machines in the order
they will be updated, and starts nothing until that is confirmed. The hand-picked path
(**Review batch** under Machines) asks the same question, so there is one confirmation
in one wording. This replaces the "no second confirmation" in the entry above.

- `fleet-software.e2e.mjs` checks that pressing the button opens the question with the
  machines in order and starts nothing, that **Cancel** changes nothing and leaves the
  button where it was, that confirming sends exactly those machines, that a skipped
  machine's button returns and asks again, that the hand-picked path asks for just the
  machine chosen, and that a refused start shows its reason inside the question, with
  the message gone the next time it is asked. It runs at phone and desktop width in
  both themes, and the screenshots were looked at. With the button starting the batch
  directly, three of its sections fail; with the question listing the hand-picked
  selection instead of its own, one does.
- `software.test.mjs` checks that the question and the button it came from share one
  label (*Update 2 machines*, *Install on 1 machine*).
- On a phone the question keeps each machine's number beside its name instead of on a
  line of its own.

## Home New session, and local skills in Use a skill (6 November 2026)

The board's **New session** button used to open the backlog composer ("A little
planning. Proper progress."). It now starts now in the standard **Start an agent**
dialog, the same one the project rail, machine cards, Machines and Sessions open.
Planning stays on the Backlog column's **+** and **Plan a session**. The board's
Active column **Start a session** uses the same dialog.

**Use a skill** no longer disables a skill that has no install source. A local
skill is inserted as `Use the <name> skill.` and its source reads `reet`; a skill
with a source keeps the fetch-and-run command. The inserted text stays ordinary
prompt text.

Validation:

- `web/tests/session-board.e2e.mjs` passes at desktop and phone widths, in light
  and dark: backlog planning now goes through the Backlog column, and the board
  remains inside the viewport with no browser errors.
- `web/tests/launch-options.e2e.mjs` passes on desktop and phone: Home's
  **New session** opens **Start an agent**, and its model and effort reach the
  session request.
- `skillPrompt.test.mjs` covers the sourceless prompt, the fetch-and-run prompt
  for a sourced skill, and a skill with no name.
- `npm test`, `svelte-check` (0 errors), and `npm run build` pass.

**Not checked.** No physical phone or screen reader. The local-skill path was
checked in unit tests; no live machine was scanned for one.

## Home's project list in the left workspace panel — 9 November 2026

Home used two left columns: the fixed workspace navigation (228 px) and the project rail (301 px, or its
folded strip), so roughly 530 px went to the left before the board. The project list now lives inside the
workspace panel, under the navigation, and Home is one content column.

- The panel is 300 px on Home by default and has its own remembered width (`reet.sidebar.home.width`,
  260–460 px) and separator, separate from the navigation-only panel. Other pages keep 228 px.
- The **Projects** heading folds only its own section: folded, it keeps the heading, **Add** and the fold
  control, and hides the cards. The fold is remembered in `reet.rail.collapsed`; the list starts open.
- Folding the whole navigation leaves the rail in Home's own column, where at 1100–1239 px it keeps its
  56 px strip and Open the project rail panel.
- The boot shell (`web/index.html`), the lazy-route skeleton (`RouteSkeleton.svelte`) and the Home grid all
  reserve the same 300 px, so the content does not move from HTML to auth-wait to the loaded page.
- Tablet and phone are unchanged: the rail is on the Sessions screen.

Validation, all against the production build in Chromium with synthetic answers:

- `home.e2e.mjs`, `projects.e2e.mjs`, `shell-fidelity.e2e.mjs`, `loading-width.e2e.mjs`,
  `compact-work-items.e2e.mjs`, `session-board.e2e.mjs`, `navigation.e2e.mjs` and `launch.e2e.mjs` pass.
- `npm test`, `svelte-check` (0 errors, 0 warnings) and `npm run build` pass.

**Not checked.** No physical phone or tablet, Safari or Firefox, and no screen reader.

## Sync is one sentence, and Advanced sync is its own page — 10 November 2026

The Sync page printed several status lines at once from separate components ("Syncing your machines…", "No
skills set to sync", "Sync has unresolved changes", "Nothing needs you", "Update complete · Done") and held the
whole sync-plan model in a fold, with a second copy of the skills picker under it.

- `/sync` now shows one status sentence (`fleetSyncStatus`, which also carries the library's "copying" and
  "left out" notes), a row per machine (`machineSyncRow`, sorted the same way as the sentence) and **Recent
  activity** with a plain heading. A plan waiting for review, a copy waiting for a file review and a finished
  update are said on the machine's row.
- The sync-plan controls are unchanged on `/sync/advanced` (**Advanced sync**), linked once from Sync, with
  **Back to Sync** and the **Sync** label above the title linking back.
- A Sync address carrying `machine`, `remove`, `list` or `#sync-selection` is sent on to `/sync/advanced` with
  what it carried (`syncRoutes.ts`); links that need the plan controls point there directly.
- The controller serves `/sync/advanced` to the interface on a reload (`web/embed.go`, and
  `WithHostedPages`, since the address has the shape of a public skill address).

Validation, against the production build in Chromium with synthetic answers:

- `skills-sync-simple.e2e.mjs` (extended: one status sentence, no plan controls, the row notes, the link, the
  advanced page, older links, a viewer and an open instance at both addresses, 390 and 1280 px),
  `sync-activity`, `sync-in-place`, `sync-left-out`, `sync-remove`, `sync-vocabulary`, `machine-skill-sync`,
  `first-skills`, `control`, `choose-entry`, `navigation`, `phone-layout`, `machines-fleet`, `skill-card`,
  `home`, `empty-states`, `supporting-nav`, `phone-zoom`, `selected-library`, `machine-add-skill`,
  `machine-import`, `machine-item-states`, `machines-search`, `skill-content`, `connect-flow`, `add-machine`
  and `chat` pass. `stage5-acceptance.e2e.mjs` passes through `TestStage5BrowserAcceptance`, its own harness.
- `npm run check` (unit tests and `svelte-check`, 0 errors), `go build ./...`, `go vet` and `go test` for
  `web` and `internal/api` pass.
- A locally run controller in accounts mode with one enrolled machine: `/sync`, `/sync/advanced` and
  `/sync?machine=demo` were loaded and reloaded at 1280 px and 390 px, light and dark, with no sideways scroll.

**Not checked.** No physical phone, Safari or Firefox, and no screen reader. On the local controller the
machine had no plan and the sentence stayed at "Syncing your machines…" for several minutes; how long that
state should last is decided in `fleetSync.ts` and was not changed here.

## Navigation in the top bar, and one project rail — 12 November 2026

The signed-in desktop shell had two navigation patterns: normal pages put the primary tabs in a fixed left
workspace sidebar, while the session screen put them in the top bar. Home additionally merged its project
list into that sidebar under the tabs, so the page had one panel doing two jobs with one width and two fold
behaviours.

- The primary tabs now sit in the top bar on every signed-in page, at every width (the tablet bar and phone
  bottom bar are unchanged), matching the session screen and the approved information architecture.
- The workspace sidebar is retired (`WorkspaceSidebar.svelte` removed). Supporting pages use the full width
  again, and the logo is 134 px on every desktop bar, the session's slim bar included.
- Home's project list is its own resizable, independently collapsible left column: 301 px by default,
  240–460 px, or its 56 px strip when folded (1100–1239 px is always the strip). It no longer shares a panel
  with navigation, so there is no second drag axis.
- Project rows are compact by default: two lines, a repository diamond or folder icon and name above, then a
  muted machine, base branch, state and worktree line. The boxed machine pill is gone; the full detail stays
  in each row's accessible name.
- The boot shell reserves the Home rail's width before the bundle arrives (`--boot-home-rail`) and the
  signed-in workspace is full width from first paint (`data-app-shell`), so the HTML shell, auth wait, lazy
  route and loaded page agree.

Validation, against the production build in Chromium with synthetic answers:

- `home.e2e.mjs`, `compact-work-items.e2e.mjs`, `shell-fidelity.e2e.mjs`, `loading-width.e2e.mjs`,
  `navigation.e2e.mjs` and `supporting-nav.e2e.mjs` pass.
- `npm run check` (unit tests and `svelte-check`, 0 errors) and `npm run build` pass.

**Not checked.** No physical phone, Safari or Firefox, and no screen reader.

## Where a session starts, said and confirmed — 13 November 2026

A session in a saved repository now works in a worktree cut from the base branch as GitHub has it. Where
the branch on the machine and GitHub's differ, every start a person makes in the browser says so and
asks before it sends anything: Home's launch bar, the **Start an agent** dialog (the project rail's
**+**, the machine cards, Machines and the Sessions screen) and **Start** on a backlog plan. All three
take the same step (`web/src/lib/baseGate.ts`) and show the same dialog
(`web/src/lib/home/BaseConfirm.svelte`, the sentences in `web/src/lib/baseNotice.ts`), and the
same sentence is kept with the session and shown on its Overview under **Where it's working** as
*Started from*.

Validation, against the production build in Chromium (Google Chrome for Testing 153) with synthetic
answers:

- `web/tests/launch-base.e2e.mjs` (new) passes for Home's launch bar and for the **Start an agent**
  dialog, each at 1280 px and 390 px in light and dark, the phone runs with a coarse pointer: a machine
  reporting `ahead` opens **Check where this starts** with the sentence, Escape and **Cancel** send no
  create and give focus back to the Start they came from, the keyboard never reaches the bar behind the
  dialog, **Start session** sends exactly one create with the project's base, and the dialog's buttons
  are 44 px on touch. It also covers **Start** on a backlog plan at 1280 px: the dialog opens, Cancel
  asks the controller for nothing and returns focus, and only after **Start session** is the plan
  started. A base that matches GitHub, a machine answering 409 `base_check_unsupported`, a read that
  fails with 500, and a folder that is not a repository all start with no dialog; the last never reads
  the check at all. Each case was seen failing against a build without the dialog first.
- `session-workspace.e2e.mjs` gains the Overview's *Started from* line (the stored sentence for a session whose base
  was `ahead`, and no such row for one that matched GitHub); it was seen failing without the line first. The whole file
  passes at 1600 px in dark, and its phone and tablet cases pass with it.
- `web/tests/launch.e2e.mjs`, `start-agent.e2e.mjs`, `start-agent-source.e2e.mjs`, `home.e2e.mjs`,
  `launch-options.e2e.mjs`, `session-board.e2e.mjs`, `projects.e2e.mjs`, `terminal-workspace.e2e.mjs`,
  `phone-dialogs.e2e.mjs`, `sessions-phone.e2e.mjs`, `chat.e2e.mjs` and `phone-zoom.e2e.mjs` pass
  unchanged.
- `baseNotice.test.mjs` (new) covers every relation's sentence, the branchless wording, the short
  commit, and when a start is asked about. `baseGate.test.mjs` (new) covers the shared step: the
  request it makes, a launch that will not be isolated making none, and what comes back as nothing to
  ask — 409 unsupported, 409 busy, 422 `base_missing`, 429, 403, a fetch that throws, a body that will
  not parse, a reply that never comes (the deadline, shortened to 40 ms in the test, with the
  ten-second default asserted) and a caller that gives up. The browser test runs the 409, the 500 and a
  route that never answers, which waits out the real ten seconds.
- The e2e also covers a confirmation that must not carry over: with the question on screen the machine
  stops taking sessions, so the start it was answering is refused before anything is sent; choosing
  another repository and pressing Start asks again, in that repository's own words, and nothing is
  created until that second yes. Both the launch bar and the Start an agent dialog; each was seen
  failing (the second question never appeared) against the build before the fix.
- `npm run check` (unit tests and `svelte-check`, 0 errors, 0 warnings) and `npm run build` pass;
  `gofmt`, `go vet ./internal/...`, `go build ./...`, `go test ./internal/store` and
  `go test ./internal/api` pass.

**Not checked.** No physical phone, Safari or Firefox, and no screen reader. No live machine was asked for a real base
check: every answer here is synthetic. The backlog path was checked at 1280 px in light only (its dialog is the same
component as the other two, which were checked at both widths and in both themes). A start in several projects and a
Factory outcome's launches do not ask, by design, and were not exercised here.

## Add a project From GitHub — 13 November 2026

The Add project dialog (`web/src/lib/home/AddProjectDialog.svelte`) now offers two ways in as tabs, **Folder on a
machine** (the default, unchanged) and **From GitHub** (`web/src/lib/home/AddFromGitHub.svelte`). From GitHub takes a
repository as `owner/name` or its github.com link, read as the controller reads it (`web/src/lib/githubRepo.ts`), a
machine from those that report `repoClone`, and an optional name. The page reads the clone every two seconds from the
rail's host (`web/src/lib/home/ProjectRailHost.svelte`), with the dialog open or closed.

Validation, after the final review's fixes, against the production build (`npm run build`, served by `npm run preview`)
in Chromium (Google Chrome for Testing 153) with synthetic answers:

- `web/tests/add-project-github.e2e.mjs` passes. At 1280 px and at 390 px with a coarse pointer, each in light and
  dark: the tabs by keyboard (the arrows move between them, Tab reaches the Repository field), only the machine that can
  clone is offered and is chosen already, an unreadable repository says the controller's sentence only once the field
  is left, the line naming `~/reet/repos/eyupio/reet.sh on studio` appears once it reads, **Clone and add** is disabled
  until then, Enter sends one start, the status line replaces the form (in a live region) with focus on **Close**, the
  clone is read every two seconds (the gap between the first two reads is at least 1.8 s) and not at all once it has
  ended, the dialog closes when it is done with focus back on what opened it (the rail's Add at 1280 px, studio's **+**
  at 390 px), the project is in the rail with the repository diamond and base `main` and is the chosen card (on the
  phone, the board's scope names it), the page has no sideways scroll, every control in the dialog is at least 44 px on
  touch, and nothing about the clone is in browser storage. At 1280 px in light only: closing mid-clone keeps the reads
  going and the project is chosen when done; reopening Add during the clone shows its status, not a second form; a new
  page load after leaving Home mid-clone reads nothing and finds the project in the list; a failure with the dialog
  closed is said in Home's status line; six failures with the dialog open (not signed in, no access, folder exists,
  timed out, git settings that send github.com over ssh, the machine refusing to clone) show the controller's sentence in the
  dialog's status line with the typed repository and name kept and focus on **Clone and add**; a clone the controller
  no longer knows (404) says "reet lost track of cloning eyupio/reet.sh. Add it again; if the clone finished, reet
  picks it up." in the dialog's status line with the repository kept, or in Home's status line with the dialog closed,
  and reads the project list again; while the start is on its way the header's Close is disabled and Close, Escape and
  a press outside all leave the dialog open, the tabs wait, and once the start answers the status line, **Close** and
  the reads follow; seven refusals of the start (`invalid_repo`, `repo_clone_unsupported`, `machine_offline`,
  `clone_limit`, `project_limit`, `name_taken`, `read_only`) show their sentence and start no reads; with two machines
  that can clone none is chosen and the button waits for one; `http`, another host, a trailing `owner/name/`, a port
  and an all-dot name keep it disabled; no machine that can clone shows the sentence and no form; a 401 at the start
  goes to sign in; a viewer sees no Add and no From GitHub; a project with `cloned: true` whose base check answers
  `behind` starts from the launch bar with no **Check where this starts** dialog. The held-dialog case and both
  lost-clone cases were seen failing against the build before this change first.
- `web/tests/phone-dialogs.e2e.mjs` passes for all 24 dialogs at 320 × 568, 360 × 640, 390 × 844, 412 × 915, 844 × 390
  and 915 × 412. It now includes the Add dialog on its From GitHub tab. Before this change the Add dialog failed at
  844 × 390 and 915 × 412 with the keyboard open (the focused folder field was cut off, and at 844 × 390 covered by
  the footer's button), on both tabs; on a short screen the dialog now hides its eyebrow, its header is 48 px and the
  footer's buttons are 44 px, so the field is whole above the footer at both sizes.
- `githubRepo.test.mjs` runs every case of the Go `TestParseGitHubRepo` with the same answer, plus Go's whitespace,
  case-insensitive `https://GITHUB.COM/` and look-alike letters; the clone watcher; and the lost-clone sentence.
- `web/tests/add-project.e2e.mjs`, `add-project-edit.e2e.mjs`, `projects.e2e.mjs`, `launch-base.e2e.mjs`,
  `home.e2e.mjs` and `sessions-phone.e2e.mjs` pass.
- `npm run check` (unit tests and `svelte-check`, 0 errors, 0 warnings) and `npm run build` pass.

**Not checked.** No physical phone, Safari or Firefox, and no screen reader (the live regions were checked as markup,
not heard). No real machine cloned anything: every answer here is synthetic, so the clone itself, `gh` on a desktop
keyring and the ten-minute limit were not exercised in a browser (the clone is covered by the Go tests with real git
against a local repository standing in for GitHub). The Sessions screen and Factory hold the same rail and read an
outstanding clone too; neither was exercised with one.

## Remove from reet offers to delete the clone — 14 November 2026

**Remove from reet** on a project reet cloned from GitHub opens `web/src/lib/home/RemoveProjectDialog.svelte` instead of
the plain confirmation. It reads what the clone holds (`GET /api/v2/folder-projects/{id}/clone`) when it opens, offers a
tick that also deletes the clone only when the machine says nothing would be lost, and otherwise shows the
controller's sentence saying why the clone stays. Every other project still gets the plain confirmation.

Validation against the production build (`npm run build`, served by `npm run preview`) in Chromium (Google Chrome for
Testing 153) with synthetic answers:

- `web/tests/add-project-github.e2e.mjs` passes. From the project's card menu, in Home's rail at 1280 px and in the
  Sessions screen's rail at 390 px with a coarse pointer, each in light and dark:
  - While the read is held back the dialog shows "Checking the clone on studio…" in a status region, no checkbox,
    focus on **Cancel**, and **Remove from reet** enabled. Once it answers removable: a native checkbox named "Also
    delete ~/reet/repos/eyupio/reet.sh from studio", not checked, described by "Files git ignores there, such as .env
    or build output, are deleted too."; both status regions are in the tree, empty and 0 px tall; the page has no
    sideways scroll; the dialog is inside the screen; on touch the buttons and the checkbox's label are at least 44 px.
    The keyboard reaches the checkbox and Space sets it. **Cancel** sends nothing. A second open reads the clone again
    and the checkbox is off again. With the tick, one DELETE goes out with `If-Match` and exactly `{deleteClone: true,
    fingerprint}`; the dialog closes, the page says "Project removed. ~/reet/repos/eyupio/reet.sh was deleted from
    studio." and the project leaves the rail.
  - A refused delete (409 `clone_changed`): the dialog stays with "The clone changed just now, so nothing was removed.
    Check again." in a status region, the clone is read a second time, the checkbox is back and off, focus is on
    **Remove from reet**, and the project is still in the rail. Then 409 `clone_unconfirmed` with a second look that
    says the folder is not there: both sentences show, there is no checkbox, and **Remove from reet** removes the
    project with no body. A `clone_kept` refusal whose sentence the second look repeats is shown once.
- At 1280 px in light and at 390 px in dark: each of the eleven sentences for a clone that stays (the two for sessions
  still open in it included) shows in the status
  region with no checkbox and no line about ignored files, without sideways scroll; a failed read shows "reet couldn't
  check the clone on studio just now."; the plain remove then sends a DELETE with no body.
- At 1280 px in light only: while the delete is on its way **Cancel**, the checkbox and the button ("Removing…") are
  disabled, and Cancel, four presses of Escape and a press outside leave the dialog open and modal, with one DELETE
  sent; with the read never answering, **Remove from reet** removes the project at once with no body; a project added
  by path and one adopted from GitHub without reet's marker show the old confirmation, no checkbox, and no request
  ending in `/clone` is made.
- At 1280 px in light only, added after review: a delete answered 504 with no body leaves the dialog open with "reet
  couldn't confirm whether the clone on studio was removed. Check again.", never "The terminal connection is
  unavailable.", no error on the page behind, the clone read a second time and focus on **Remove from reet**; a 500
  carrying the controller's `clone_deleted_project_kept` shows the controller's sentence in the dialog, which stays
  open. The 504 case was seen failing first (the dialog closed).
- Carried over from the From GitHub work, at 1280 px in light: a clone the controller lost (404) while the project is
  in the list says nothing about losing track, shows no error, closes the open dialog and stops reading; a start that
  gets no answer in 15 seconds says "reet didn't hear back about starting the clone. Check the project list in a
  minute." in the dialog's status line with the repository kept and focus on **Clone and add**; four presses of Escape
  while the start is on its way leave the dialog open and modal, and it is still open 300 ms after the start answers.
- Seen failing first against the build without this change: the checking line, the sentences, the refused delete, the
  held dialog, the lost clone that finished (both ways), the repeated Escape (the dialog was no longer modal), and the
  start with no answer (it said "That didn't reach reet. Check your connection, then try again.").
- `web/tests/phone-dialogs.e2e.mjs` passes at 320 × 568, 360 × 640, 390 × 844, 412 × 915, 844 × 390 and 915 × 412. It
  now includes this dialog twice, with the tick set and with the longest sentence for a clone that stays: a bottom
  sheet upright, inside the screen sideways, the page behind held still, and **Remove from reet** in view and not
  covered. The dialog has no text field, so the test's keyboard checks do not apply to it.
- Screenshots at 1280 px (dark with the tick, light with a kept clone, dark after a refusal) and at 390 × 844 and
  844 × 390 were looked at: nothing clipped or overlapping, and the refusal is in the error colour.
- `web/tests/add-project.e2e.mjs`, `projects.e2e.mjs`, `home.e2e.mjs` and `sessions-phone.e2e.mjs` pass.
- `npm run check` (unit tests and `svelte-check`, 0 errors, 0 warnings) and `npm run build` pass.

- After the final review (same build and browser): the sentences changed to say only what reet knows ("reet finds no
  clone it can delete at ~/reet/repos/eyupio/reet.sh on studio.", "…reet can't be sure the folder there is still a
  plain clone of eyupio/reet.sh.", "…it may hold work or files that aren't on GitHub.", and "reet couldn't check the
  clone on studio just now." for a failed read) and all show in the loop above; after the controller's 500 "was
  deleted, but…" nothing in the dialog says a clone is kept; `phone-dialogs.e2e.mjs` now uses the "can't be sure"
  sentence, the longest, for its kept case. `add-project-github`, `projects`, `home` and `phone-dialogs` pass.

**Not checked.** No physical phone, Safari or Firefox, and no screen reader (the status regions and the checkbox's
name and description were checked as markup, not heard). No real machine was asked: the clone's state and the delete
are synthetic here, and are covered by the Go tests (`internal/api` with a stand-in machine, `internal/terminalhost`
with real git). The same dialog opened from Manage projects and from the Factory's rail was not exercised. The real
60-second wait of a slow delete was not exercised in a browser.

## Factory: whether a stage's agent, model and effort were applied (16 November 2026)

Production build served with `vite preview`, Chromium through `web/tests/gaffer-factory.e2e.mjs` at 1440 px light and
dark and 390 px light, synthetic outcomes.

- A stage in hand whose session is on a lower effort than chosen shows **Applied: Not as chosen. You chose the effort
  high; the session is on low.** in the warning colour beside "Doing this stage"
  ([capture](images/ui/gaffer-factory-applied-1440-light.png)).
- "Who did each stage" lists each stage's effort, and under a checked stage says **Confirmed** with the model and
  effort the session is on, naming what was left to the agent.
- A pipeline whose stage has not been checked shows no Applied line.

**Not checked.** A real machine or agent: the read-back is covered by Go tests with a stand-in machine. The 390 px and
dark captures were made and not looked at one by one. No screen reader.

## Focus mode around a busy chat (16 November 2026)

Production build served with `vite preview`, Chromium as a touch phone at 390 × 844 and 844 × 390, light. A Factory
pipeline's chat with its agent working, Gaffer's instruction and one of the person's queued, and the context nearly
full; synthetic data.

- Before: upright, the header took two rows, the agent's state showed twice, the queue showed both messages with
  their buttons, and the composer had its settings row. The conversation had about 250 of 844 px; sideways, one line.
- After ([upright](images/ui/focus-chat-busy-390-light.png), [sideways](images/ui/focus-chat-busy-844x390-light.png)):
  one header row (Back, title, state, Ask Gaffer, Exit), one status strip, **Queued 2** with what goes next on one
  line, and the message field with Stop and Queue. The conversation has about 550 px upright and three messages
  sideways.

`terminal-focus.e2e.mjs` asserts it: one header row no taller than 52 px, the view switch, Details, Prompts, Skills and
the model control hidden and back after Exit focus, and the queue as one line of at most 56 px that says "1 not sent",
names Gaffer's instruction as what goes next, opens to all three messages with Retry and Stop and send, and closes.

**Not checked.** A real phone. The line under the header returning for a failure or a reconnect was built and not
looked at (a waiting approval is, in the same suite). Dark theme. A screen reader.

## Plan meters on Home, Sessions, a chat and a Factory card (16 November 2026)

Production build served with `vite preview`, Chromium, synthetic figures: one Claude Code account signed in on two
machines (12% of its week left) and a Codex account whose latest read failed three hours ago.

- **Home and the Sessions toolbar** at 1440 px: two chips, one per account, the low one in the warning colour and the
  kept one dimmed. A mouse over them shows a tip listing both accounts' windows
  ([Home](images/ui/plan-meters-home-1440-hover.png)); keyboard focus shows the same tip. Enter or a click opens
  **Plan limits** ([Sessions](images/ui/plan-meters-sessions-1440-open.png)) with focus on its close button; Escape
  closes it and returns focus; a click elsewhere closes it. Tip and panel stay inside the window.
- **A phone** (390 × 844, touch, light and dark): no tip on a tap; the panel fits the screen with a 44 px close button
  ([capture](images/ui/plan-meters-home-390-open.png)); no sideways scroll.
- **A chat's status strip** and **a Factory card** use the same control (`chat-usage.e2e.mjs`,
  `gaffer-factory.e2e.mjs`).
- A machine that does not read sign-ins is never asked, and with none that does nothing is drawn.

All of the above is asserted in `plan-meters.e2e.mjs`, which runs with the chat suites.

**Not checked.** A real machine's figures. A screen reader (roles and names were checked as markup: a button with
`aria-expanded`, a `tooltip`, a `dialog`, a `meter` per window). The +N fold with more than three accounts. Safari and
Firefox, which draw HTML popovers but were not run.

## Backup storage overview and standalone Move — 16 November 2026

Admin → Backups separates **Off-site copies** from **On this machine**, with a
unique total and links into the matching copy filters. The remote-only fixture
has 27 off-site copies and no local files. The overview also shows destination
readiness and last uploads, the saved storage policy, and incomplete counts when
a destination cannot be listed. Key details and informational guidance are under
**Encryption and recovery**.

Schedule settings group timing, storage and local retention separately from
protection. They explain that off-site retention belongs to each destination,
that successful remote-only uploads remove the local file, and that a failed
upload keeps a recovery copy. The phone overview puts both location counts side
by side. Admin → Move is a separate owner-only menu item and page; fence notices
link there, and the existing final-copy and import safeguards are retained.

The browser fixtures cover remote-only and mixed locations, unreadable
destinations, manual upload failure feedback, keyboard navigation, and the Move
flows. Captures use synthetic data at 1440 px and 390 px in both themes; the
layout assertions also run at 320 px. These are automated browser checks, not a
physical-device or screen-reader assessment.

![Backup overview, desktop light](images/ui/backups-overview-desktop-light.png)
![Backup overview, desktop dark](images/ui/backups-overview-desktop-dark.png)

[Phone light](images/ui/backups-overview-phone-light.png) ·
[Phone dark](images/ui/backups-overview-phone-dark.png)

## Putting a started outcome on YOLO (17 November 2026)

**Switch to YOLO…** sits beside Approvals in an outcome's facts, opens a confirmation, and after it the note says
which pipelines' sessions in hand could not be switched. Checked at 1280 in `factory-decision.e2e.mjs` against a
production build: the confirmation, the request (`revision`, `on`, `confirmed`), the note, and switching back.

![The YOLO switch beside Approvals](images/ui/factory-yolo-switch-1280.png)

## A desk above the on-screen keyboard (17 November 2026)

With a keyboard that overlays the page, an open desk ends above it. Checked at 834 wide in `desks.e2e.mjs` against
a production build with a stand-in visual viewport of 560 of 1000 px: the desk's bottom edge is at or above 560,
the panes keep more than 120 px, and the desk fills the window again when the keyboard closes. While a pane has
the keyboard, the site bar, desk bar and tool row are gone and the tab bar stays, leaving the panes more than
440 of the 560 px; a keyboard opened from the desk bar moves nothing aside.

![A desk fitted above the keyboard](images/ui/desks-keyboard-834.png)

## The Factory page as a list and one detail (17 November 2026)

The Factory page now has Waiting for you, Working, Finished or stopped and Other sessions as sections that open and
close, and one detail for the chosen pipeline. Checked against a production build in `factory-pieces.e2e.mjs`, with
`factory-decision`, `gaffer-factory-session`, `gaffer-factory`, `gaffer-outcome`, `gaffer-floor`, `gaffer-followed`,
`home-followups`, `session-end-gaffer` and `workbench` updated to the new structure and passing, and `gaffer-goal`
passing unchanged (it does not open the Factory page's list). `gaffer-settings`, `home`, `sessions`,
`session-workspace` and `calm-session` pass too.

- **1440 and 1280 (light and dark):** the list beside the detail, the first waiting pipeline open on arrival, the
  action bar resting at the foot of the detail, no sideways scroll, a link to a pipeline opening it, a section left
  open staying open after a reload, and the Projects panel saying how many pipelines wait and work.
- **834 (light):** the list with Waiting for you open, stage names under each item; Details opening the pipeline as
  its own screen, the focus moving to its title, the bar at the foot of the screen, previous and next stepping
  through what is waiting, and the browser's Back and Forward closing and reopening it. The Projects button narrows
  the page.
- **390 (dark):** stages as circles with a caption, buttons at least 44 px high, no sideways scroll with five
  pipelines of eight stages, and the same Back behaviour.
- **Final fix pass (same day):** an approval is answered with Allow once and Deny on the 834 card and in the detail
  at 1280 and 834, and posts what Home posts; an archived outcome's detail has no bar and its cards only Details; the
  waiting card says Gaffer's recommendation; eight named stages on a 390 detail keep their words whole and scroll
  inside their own box, every stage at least 44 px; four long part names wrap between words with no circle
  overlapping another; a pipeline with no stages lists and opens; the YOLO and merge-on-YOLO confirmations open from
  the Settings row; `?pipeline=` of an archived outcome shows it; History is read at every opening; the bar's four
  choices stay on one line at 1280 and 1440; the outcome menu closes on Escape and outside; a group chosen on the wide
  panel names the Projects button at 834; archiving from an 834 detail returns to the list.
- **The floating Gaffer button:** checked at 1440, 834 and 390 once it has settled: at none of them is a line of text,
  a control, a list item or the stage card under it (the test looks at what is on top under a grid of points across
  it). On a narrow detail it rests at the end of the bar's first line, and the bar sits at the foot of the screen (on
  the tab bar at 390) with no band under it, also when scrolled to the end. Over a narrow list it rests in a strip at
  the foot of the screen that the list scrolls under; on the wide page, in the page's last line.
- **Looked at, by eye, at twice the pixel density:** every capture below, retaken after the final fix pass. Nothing is
  clipped, overlapping or cramped, there is no blank band under the bar, and the floating button is over no text or
  control. No text is below 14 px.
- **Not checked:** a real machine, a real tablet or phone, or a screen reader. These are automated browser checks.

![Factory, 1440 light](images/ui/factory-rework-1440-light.png)
![Factory, 1440 dark](images/ui/factory-rework-1440-dark.png)
![Factory list, 834 light](images/ui/factory-rework-834-light-list.png)
![Factory detail, 834 light](images/ui/factory-rework-834-light-detail.png)
![Factory list, 390 dark](images/ui/factory-rework-390-dark.png)

(Retaken on 17 November 2026, after Home was reworked: the strip the Gaffer button used to rest in is gone, and the
button now floats over the page.)


## Home as one list of what waits (17 November 2026)

Home now opens on **Waiting for you**: Factory pipelines and sessions in one list, oldest first, each with its action,
then **Factory, working without you** and **Your machines** as closed sections, then the unchanged **Continue working**
and **Planning board** views. Checked against a production build in `home-waiting.e2e.mjs` (new), with `home`,
`home-followups`, `attention-contract`, `factory-pieces`, `factory-decision`, `gaffer-factory`,
`gaffer-factory-session`, `gaffer-outcome`, `shell-fidelity`, `phone-layout` and `navigation` passing, and
`npm run check` ending with 0 errors.

- **1440 (light and dark):** five entries oldest first (a merge, a decision with Gaffer's advice, a pipeline whose
  session holds a tool approval, a failed session and a session with a question); the header says "1 decision,
  1 approval, 1 merge, 1 question, 1 failed · oldest 50 min"; a finished session is not in the list and reads "not seen
  yet" in Continue working and on the board; the pipeline with an approval is listed once, as the pipeline, with Allow
  once and Deny; every Factory entry names its stage; the title reads "(5) Home · reet.sh" and the bell 5, and the bell
  lists the same seven entries (with an extra approval and a review) with a link to each pipeline; chips and stages
  start at one left edge and every row's buttons end at one right edge, within a pixel, whichever kind of entry; no
  sideways scroll.
- **Acting from Home:** the decision's filled button opens the Factory page's confirmation, and confirming moves the
  pipeline on once and the entry leaves the list; **Details** is a link to the pipeline on the Factory page; nothing
  waiting reads "Nothing is waiting for you." and has no Factory section.
- **Sections:** Waiting for you is open the first time and the others are closed; opening Factory, working without you
  keeps it open after a reload; both views switch and the choice survives a reload; paging shows ten, then more, and
  starts again at ten when the project changes.
- **834 (light), 390 and 320:** each entry is a bordered card with its buttons, **Answer in chat** at least 44 px high,
  no sideways scroll at any of them; **Projects** is at least 44 px high and narrows the list to a project's
  entries; a closed section still says what is inside, on its own line on a phone.
- **The floating Gaffer button:** over no button or link of any waiting item (Open, Details, Allow once, Deny, Mark
  seen, Answer in chat, Approve the merge) at 1440, 1250 and 1180 (with ten rows, where the gaps between rows are
  narrower than the button), 834 and 390, at the top of the page, with the end of the list in view and at the end of
  the page. On the Factory page the strip it used to rest in is gone, and `factory-pieces` checks the same over a
  grid of controls at 1440, 834 and 390; after archiving from a narrow detail one press of Back leaves the page.
- **Looked at, by eye, at twice the pixel density:** every capture below. Where the floating button sat on a line of
  text the capture was retaken at a window height where it does not, so the captures show no text covered. On a
  phone the button can still rest over card text (a long sentence on a card is the usual case); the tests check
  controls, not text. No text is below 14 px.
- **Not checked:** a real tablet or phone (widths are emulated), a real controller (every pipeline and session in the
  tests is a fixture), or a screen reader.

![Home, 1440 light: Waiting for you open, then Continue working](images/ui/home-rework-1440-light.png)
![Home, 1440 dark: the Planning board with every section closed](images/ui/home-rework-1440-dark.png)
![Home, 834 light](images/ui/home-rework-834-light.png)
![Home, 390 dark](images/ui/home-rework-390-dark.png)

The Factory page's five captures above were retaken in the same pass, now that its reserved strip is gone.

## A turn that ends with work still running (23 November 2026)

When a chat's turn ends while tool calls it started are still running (the agent never reported them finished), the
chat is not called finished. The machine holds those calls and reports how many on its idle status
(`acp-background-v1`), and only while the last status it sent is idle: a held call that finishes after a stopped or
failed turn sends nothing, so that turn is never reopened, and a count is never sent in the middle of a new turn. The
controller records the chat as `background` only after a turn that was running, stores when the hold began
(`heldSince`), and keeps its attention `working`, so no card, bell, push or "Ready to review" is raised. When the last
held call reports its end the chat is finished from that moment.

**Stopped waiting is not a finish.** The machine stops waiting after 30 minutes (`terminalproto.BackgroundHoldLimit`):
the chat says "{Agent} never said whether its background task finished. After 30 minutes reet stopped waiting; it may
still be running on {machine}." (the plural names the count) and the idle status that follows carries the code
`unwatched`. The controller keeps its own bound of the same length for a machine that falls silent, and writes its own
transcript line when it fires. Either way the chat is stored as `unwatched`, which survives a restart: it reads
**Stopped waiting** (with "Work it started may still be running." where a sentence fits, and the machine's name in the
Overview), draws no settled tick, is listed with what needs the person (its own card, not "Ready to review", with no
worktree check), the push says "Stopped waiting for its background work; it may still be running.", and Gaffer asks the
person to look rather than reviewing it as a clean finish. An older controller never sees the code, like the count.

One vocabulary: **In background** in lists, tabs, panes and the resume list; **Working in the background** where a
sentence fits (the session header, the Overview's "Right now"). Every surface gives a screen reader the full sentence
once ("Turn ended; work it started is still running."). The mark is a static hollow ring (`.status-ring`) in the
working colour, at the size of the dot it replaces. The chat's line says **Turn ended 12 min ago · 1 background task
running** with the ring instead of the turn's spinner, keeps "You can send your next instruction." at every width
(wrapping to a second row on a phone rather than dropping it), and hides its step counter while work is held. Gaffer's
card leads with the count. The Overview says "Turn ended 12 min ago; work still running." The Factory's "Doing now"
says "Working in the background · stops waiting in 10 min", and both move-on confirmations open with "{Agent} still has
work running (turn ended 12 min ago); moving on stops it." Moving on stays the person's call; Gaffer itself never
reviews, hands over or moves on a stage while the work runs. Status pill text mixes a fifth of ink into its status
colour and reaches AA on its wash in both themes, also over a tinted row, where the ring keeps 3:1; the Desk pane's word
uses the same text colour and keeps AA on a tinted pane. On a phone every row's word gets the same room (39%), enough
for "In background", so a held row's title gives up no more than a waiting row's.

Not held in this slice: turns an agent runs on its own outside a prompt (the OpenCode terminal view). Terminals, agents
that close every tool call before their turn ends, and machines or controllers without `acp-background-v1` behave
exactly as before. Which agents leave work running at the end of a turn has not been checked against a real agent; the
evidence is the agent's own unfinished tool calls and nothing else. Not in this slice: a control to stop background work.

- `web/tests/sessions.e2e.mjs`, "a turn that left work running", at 1280 light and 390 dark, twice the pixel density:
  the row's word, ring, tooltip and read-out sentence, the phone title against a waiting row's, the neighbouring rows,
  Home's row, the chat line with its time, sentence and no counter, the header, the tab, the workspace list, the
  Overview, Gaffer's card title uncut, and the stopped-waiting row, bell item and chat line. `desks.e2e.mjs` checks a
  held Desk pane on a tinted header, with the word's contrast computed from the resolved colours; `gaffer-factory.e2e.mjs`
  the Factory's "Doing now" and the move-on confirmation's first sentence. The pill and ring pairs are computed in
  `web/src/lib/theme.test.mjs`.
- Looked at, by eye: every capture of that pass (Sessions group, row, Home row, chat, Overview, Gaffer card, tab, Desk
  pane, Factory stage line, move-on confirmation, and the stopped-waiting row, bell item and chat line).
