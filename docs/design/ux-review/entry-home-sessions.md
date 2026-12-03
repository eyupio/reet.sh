# Entry, Home, Sessions and Desks: UX review

Date: 3 December 2026. Baseline: `31141380` (current `main`, built locally).
This is the entry, Home, Sessions and Desks part of the staged UX review. It changes no product code and adds no
changelog fragment. The other areas are reviewed in their own parts.

## What this part covers

- The signed-out entry pages: sign in, request invite, create account, owner setup, join, reset, welcome and the
  single-token sign-in.
- Home as first met after sign-in: Waiting for you, Continue working, Planning board, the project rail, launch and
  planning dialogs.
- Sessions: the list, the chat view, the terminal view, focus and context.
- Desks: the list, an open desk, tabs and panes, and the phone layout.
- The account menu, top and bottom navigation, the More sheet, FenceStrip and the page-frame error state, as met while
  walking these pages.

Out of scope, and left to their own parts: Machines, Sync, Skills and Library, Factory, Gaffer, Account and Admin,
cross-page shell uniformity and overdrive.

## Method

- Read `PRODUCT.md` as the brief, `AGENTS.md` for house style, and `docs/ui-verification.md` for the preview and
  fixture method.
- Built the client (`cd web && npm ci && npm run build`) and served it with
  `npx vite preview --host 127.0.0.1 --port 4791 --strictPort`. The preview was stopped by its own PID.
- Drove the built UI with Playwright 1.64.1 and the existing `web/tests/helpers/workspace.mjs` fixture API. Synthetic
  answers were shaped like the ones in `home.e2e.mjs`, `sessions.e2e.mjs`, `desks.e2e.mjs`, `empty-states.e2e.mjs`
  and `public-workspace.e2e.mjs`; no product code or test was changed.
- Each page was seen at 1440 px and 390 px, in light and dark, with realistic data, first-run or empty data, and a
  forced error where the page has one. Coarse-pointer checks used `hasTouch` at 390 px.
- Screenshots under `shots/` are kept only where a finding cites one. They were taken at `deviceScaleFactor` 1 and
  named `<area>-<page>-<theme>-<width>-<state>.png`.

### Matrix walked

| Surface | 1440 light | 1440 dark | 390 light | 390 dark | Empty or first run | Error | Notes |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Sign in (`/signin`) | yes | yes | yes | yes | n/a | invalid password | Also checked with the password form folded behind SSO |
| Create account (`/signup`) | yes | yes | yes | yes | n/a | n/a | |
| Owner setup (`/setup`, `/` when required) | yes | yes | yes | yes | n/a | n/a | Bootstrap token field shown |
| Join (`/join?token=`) | yes | yes | yes | yes | invalid token | n/a | |
| Reset (`/reset?token=`) | yes | yes | yes | yes | missing token | n/a | |
| Token sign in (`/` in token mode) | yes | yes | yes | yes | n/a | n/a | |
| Home | yes | yes | yes | yes | no machines, no sessions | first read fails | Fleet strip, rail and board also seen expanded |
| Home launch and plan dialogs | yes | yes | yes | yes | no machine | n/a | |
| Sessions list (`/sessions?view=list`) | yes | yes | yes | yes | no sessions | read fails | |
| Session chat | yes | yes | yes (focus) | yes (focus) | n/a | reconnect | |
| Session terminal | yes | yes | yes | yes | n/a | reconnect | |
| Desks list (`/desks`) | yes | yes | yes | yes | no desks | read fails | |
| Open desk (`/desks/<id>`) | yes | yes | yes | yes | empty desk | reconnect | |
| Account menu and navigation | yes | yes | yes | yes | signed out | n/a | Opened and measured |
| Load-error frame | yes | yes | yes | yes | n/a | forced 500 | All routed pages use the same frame |

No page overflowed its viewport (`document.documentElement.scrollWidth <= innerWidth`) in any cell above. No page
raised an uncaught error in the fixture runs.

## Use cases walked

The nine use cases are shared across the staged review. This part owns the first three.

### Use case 1: come to a fresh instance and create the owner account

Steps: 9. Waits: 1 (account creation and the first Home read).

1. Open the instance address.
2. The setup card appears with "Ey up. Start here." and the instance name.
3. Enter a name.
4. Enter an email address.
5. Choose a password.
6. Repeat the password.
7. Paste the bootstrap access token when the instance asks for it.
8. Choose "Create account".
9. Land on Home, with the project rail, Waiting for you and the board.

Dead ends: none. Where it breaks: the screen is headed "Create your account", the same heading and submit label as
the ordinary sign-up page (ENTRY-01). The first Home repeats the empty waiting count three times (HOME-03). A new
person also needs a connected machine before the start actions become live; Home offers "Add a machine" and "Plan a
session" in the meantime, which is honest.

### Use case 2: accept an invitation and join a team

Steps: 8. Waits: 1 (reading the invitation, then joining).

1. Open the invite link from the email.
2. Wait for "Checking this invitation…".
3. See the inviter's address and the role.
4. Enter a name.
5. Choose a password.
6. Repeat the password.
7. Choose "Join the workspace".
8. Land on Home.

Dead ends: an invalid, used or missing token is explained and offers "Go to your workspace" instead of a dead form.
Where it breaks: the role is printed raw in lower case ("Role: member"), against the capitalised role names used
elsewhere (see the vocabulary in [README.md](README.md#vocabulary)).

The sign-in page is the other door: 6 steps (email, password, sign in, wait, Home, open the account menu). A wrong
password leaves the typed email selected with an alert, which is the right recovery. When the instance allows
self-service, "Create an account" is offered; otherwise "Request an invite" is a mailto when an operator address is
known, and plain advice to ask the admin when it is not.

### Use case 3: return to ongoing work and carry it on

Steps: 10. Waits: 3 (session list, chat stream, terminal attach), plus the desk read.

1. Land on Home.
2. Choose "New session", or open Sessions to return to an old one.
3. In Sessions, choose the session from the list.
4. Wait for the chat stream to show the last turn.
5. Type in the composer and send.
6. Switch from Chat to Terminal with the view control.
7. Wait for the terminal to attach, or use "Retry now" after a reconnect.
8. Open Desks.
9. Open the desk that is waiting.
10. Continue in a tab or pane.

Dead ends: if every session belongs to a desk, the Sessions list says so and points at Desks. A disconnected terminal
says that input is paused and keeps the shell; it never replays keystrokes. Where it breaks: the phone's focus title
truncates to about ten characters (SESS-01); an open desk on a phone hides the save state and the ordinary bottom
navigation (DESK-01, DESK-02).

## Findings

Severity is one of critical, major, minor, polish, overdrive. Size is S, M or L.

### ENTRY-01: owner setup and ordinary sign-up share one heading

- Severity: polish. Size: S.
- Page: owner setup (`/setup`, and `/` when setup is required) and create account (`/signup`), both widths and themes.
- Use case hurt: 1 and 2 at the first impression.
- Problem: both pages render `title="Create your account"` and a submit button reading "Create account". The lede and
  eyebrow differ, but the heading, the document title and the button do not. A person who has both tabs open, or who
  comes back to the tab later, cannot tell "create the owner account for this installation" from "create a team
  member account".
- Evidence: `web/src/lib/Setup.svelte:59`, `web/src/lib/SignUp.svelte:53`; shots
  `shots/entry-setup-light-1440-default.png` and `shots/entry-signup-light-1440-default.png`.
- Fix brief: in `Setup.svelte`, head the card "Create the owner account" and label the button "Create owner
  account"; keep the sign-up page as "Create your account". Give the setup route its own document title. Check both
  routes at 1440 and 390: the visible heading, the submit label and `document.title` must differ.

### SHELL-01: the load-error frame escapes the page

- Severity: minor. Size: S.
- Page: every routed page when its first read fails. Seen on Home at both widths and themes.
- Use case hurt: 1 and 3, at the moment the connection is already in doubt.
- Problem: `PageLoadError` renders a bare `.notice` with no page frame. At 1440 the heading starts at x=0 instead of
  the page's 24 px inset; at 390 it touches the left edge. It also does not say which page failed, and offers only a
  reload: no "Back to Home" and no account context. It looks like a different product from the page that failed.
- Evidence: `web/src/lib/PageLoadError.svelte:5`; shots `shots/home-error-light-1440-error.png` and
  `shots/home-error-light-390-error.png`.
- Fix brief: render the error inside the same `PageHeader` and main padding the route uses, name the page ("Home could
  not load"), and add a "Back to Home" link beside "Reload page". Check a forced 500 on Home, Sessions and Desks at
  1440 and 390, both themes.

### SHELL-02: the Gaffer launcher sits on top of page content

- Severity: minor. Size: M.
- Page: Home, Sessions list and session chat. Seen at 1440 and 390.
- Use case hurt: 3, when reaching a link or a row action under the circle.
- Problem: the launcher is `position: fixed` at `right: 20px; bottom: var(--gaffer-floor)` with no page inset. It
  covers the end of "All session history" on Home, the right side of the Notes project card on the Sessions list at
  390, and the right end of the "Ready for a job" card in a chat at 1440. The page does not reserve room for it.
- Evidence: `web/src/lib/GafferChatWidget.svelte:543-544`; shots `shots/home-home-light-390-default.png`,
  `shots/sessions-list-light-390-default.png` and `shots/sessions-chat-light-1440-default.png`.
- Fix brief: add a bottom-right content inset on pages that show the launcher, or let the launcher dodge any
  focusable control whose box it overlaps. Check by hit-testing every link and button at 1440 and 390: no control's
  centre may sit under the launcher's box while it is closed.

### SHELL-03: one attention concept has two names, one ended state has three

- Severity: minor. Size: M.
- Page: Home, Sessions, Desks, the bell and the session header.
- Use case hurt: 2 and 3, learning what the counts mean.
- Problem: the same "a person is needed" state is called "Waiting for you" on Home, "Needs you" in the Sessions filter
  and the bell, and "needs you" in the desk chips and session rows. The same ended state is "Finished" in the board
  and the sessions chips, "Exited 0" on a row, and "Ended" in the sessions chip set. Nothing tells a reader these are
  the same concept.
- Evidence: `web/src/lib/home/Home.svelte:673,679`, `web/src/lib/sessions/SessionsPage.svelte:141-142`,
  `web/src/lib/terminal/SessionSidebar.svelte:126`, and the session pill in `web/src/lib/sessions/SessionScreen.svelte:436`;
  shots `shots/home-home-light-1440-default.png`, `shots/sessions-list-light-390-default.png` and
  `shots/desks-list-light-390-default.png`.
- Fix brief: choose "Waiting for you" for the attention state and "Finished" for a session that has ended. Change the
  Sessions filter and bell label to "Waiting for you", the desk chips to "1 shell waiting for you", and keep
  "Exited 0" only as the exit detail under a Finished row. Check that a screen reader hears one term per concept on
  Home, Sessions and Desks.
- Note: this is also recorded as a vocabulary decision in [README.md](README.md#vocabulary).

### HOME-01: horizontal control strips hide their last option at 390

- Severity: minor. Size: S.
- Page: Home's board view strip, and the Sessions status chips.
- Use case hurt: 3, when returning to a finished session.
- Problem: at 390 the board strip shows Board, Backlog, Active and a clipped "Finishe…"; the Sessions chips show All,
  Needs you, Running and a clipped "Finished". Both rows are `overflow-x: auto` with the scrollbar hidden and no edge
  fade, so there is no cue that the last option exists.
- Evidence: `web/src/lib/home/SessionBoard.svelte:565` and `web/src/lib/sessions/SessionsPage.svelte:503`; shots
  `shots/home-home-light-390-default.png` and `shots/sessions-list-light-390-default.png`.
- Fix brief: at 650 px and below, either let the strip wrap to two rows, or keep one row with an edge fade and a
  scroll affordance. Check at 320, 390 and 414 that the last child is either fully visible or visibly reachable.

### HOME-02: two stacked view controls with overlapping names

- Severity: minor. Size: M.
- Page: Home, both widths.
- Use case hurt: 3, choosing how to look at work.
- Problem: Home shows "Continue working / Planning board", then immediately a second strip "Board / Backlog / Active /
  Finished". "Planning board" and "Board" are both selected, the first set controls which view is shown and the second
  controls how the board is grouped, but the words do not say that. The two rows read as two tab bars for the same
  content.
- Evidence: `web/src/lib/home/Home.svelte:696-697` and `web/src/lib/home/SessionBoard.svelte:339-342`; shot
  `shots/home-home-light-1440-default.png`.
- Fix brief: fold the Continue/Planning choice into the board strip, or rename the outer pair to "Sessions / Board"
  and label the inner strip "Show". Check that only one strip is selected at a time and that its name says what it
  changes.

### HOME-03: the empty waiting state is said three times

- Severity: polish. Size: S.
- Page: Home, 1440 and 390.
- Use case hurt: 1, the first Home.
- Problem: the page header says "0 waiting for you", the section head says "Waiting for you · 0", and the body says
  "Nothing is waiting for you." Three lines carry the same fact before any action.
- Evidence: `web/src/lib/home/Home.svelte:188,673,679`; shot `shots/home-home-light-1440-default.png`.
- Fix brief: keep the count in the page header and let the section body carry the only sentence, or drop the header
  count when it is zero. Check Home with nothing waiting at both widths.

### SESS-01: a phone focus title truncates to about ten characters

- Severity: minor. Size: S.
- Page: session chat in phone focus mode.
- Use case hurt: 3, knowing which session is open.
- Problem: "Refactor the store layer" is shown as "Refactor th…". The measured title box is about 100 px wide while
  the state pill takes 128 px, the Gaffer entry and Exit take 88 px, and the remaining row has unused space.
- Evidence: `web/src/lib/sessions/SessionScreen.svelte:642,727`; measured at 390 in the built UI; shot
  `shots/sessions-chat-light-390-default.png`.
- Fix brief: in focus mode give the title two lines, or move the state pill below the title, before truncating. Check
  a 30-character title at 320 and 390: at least 18 characters and the word "layer" must be visible.

### DESK-01: the desk save state disappears on a phone

- Severity: minor. Size: S.
- Page: an open desk at 390.
- Use case hurt: 3, trusting that changes were saved.
- Problem: the desk header carries "2 tabs · 1 machine · saved" on a desktop, but at 700 px and below `.sub` is hidden
  entirely, so "Saving…", "Not saved yet" and "last change not saved" are all invisible. A refused save can only be
  discovered by leaving the page.
- Evidence: `web/src/lib/desks/DeskScreen.svelte:955,1216`; shot `shots/desks-desk-light-390-default.png`.
- Fix brief: keep a compact save word beside the desk name on a phone (for example "Saved" or "Not saved"), hiding
  only the tab and machine counts. Check that a refused autosave is visible at 390 without opening a menu.

### DESK-02: an open desk on a phone has no way back to the desk list

- Severity: minor. Size: S.
- Page: an open desk at 390.
- Use case hurt: 3, moving between desks.
- Problem: an open desk takes the compact shell: the bottom tab bar is not rendered, the top tabs are gone, and the
  desk header offers only the desk switcher and its menu. The only routes out are the logo (Home) and the compact
  More sheet. There is no "Desks" or back control in the desk itself.
- Evidence: `web/src/App.svelte:195`, `web/src/lib/shell/AppShell.svelte:162`; shot
  `shots/desks-desk-light-390-default.png`.
- Fix brief: add a back-to-Desks control to the desk header at 700 px and below, as the session screen has a back
  control. Check that /desks is reachable in one tap from an open desk at 320 and 390.

### DESK-03: the disabled template control explains itself only on hover

- Severity: polish. Size: S.
- Page: Desks list, both widths.
- Use case hurt: 3, understanding how to start a second desk.
- Problem: "From a template" is disabled when no template exists, and the only explanation is a `title` attribute.
  A touch user gets no explanation at all, and the control still takes the primary position beside "New desk".
- Evidence: `web/src/lib/desks/DeskList.svelte:100-101`; shot `shots/desks-list-light-390-default.png`.
- Fix brief: hide the control while there are no templates, or show the one-line reason under the header. Check that
  the reason is reachable on a coarse pointer.

## Prior audits, rechecked

### `docs/design/agents-home/fidelity-audit-1.md`

This audit describes the old Home against the approved mock-up. The session board has since replaced In flight, Needs
you and the docked launcher, so most of its Home-specific rows no longer describe a surface that exists.

| Ids | Status in this pass |
| --- | --- |
| X4 (footer on Home) | Fixed: Home draws no site footer. |
| F2 (raw GOOS) | Fixed: the fleet strip says Linux and macOS. |
| F3 ("sessions running") | Fixed: the fleet card now says "Agents 2". |
| F6 (worktrees figure) | Fixed: with none it says "no worktrees in use" rather than a zero count. |
| R1 (rail width) | Fixed: the rail border is at 300 px at 1440. |
| X1 (body line-height) | Fixed: Home and the shell bar use 1.3; paragraph text keeps 1.55. |
| X2 (missing tokens) | Fixed: `--bg-sunk`, `--line-mid`, `--faint` and `--accent-wash` are in `app.css`. |
| X3 (root font 15 px) | Partly fixed: the shell and tabs use 15 px at tablet and phone widths; the root size is still 14 px. |
| S1-S6 (shell bar) | Fixed: the 28 px bar gap, 326 px search, 14 px tabs with a full-width underline, 36 px avatar and a bell badge only above zero. |
| F1 (visible "online"/"offline") | Still open: the fleet strip still prints the state word after the machine name. |
| F4 (separate CPU row) | Still open: CPU and its value are on separate rows rather than on the figure's baseline. |
| F5 ("checked" age on the fleet strip) | Still open: the footer has the skills line but no age. |
| F9 (idle CPU bar) | Still open: an idle machine's bar is still green. |
| F10 (Add-a-machine tile) | Still open: it is still 150 px, not the mock-up's 152 px. |
| F7-F8 (old fleet-card measurements) | Superseded by the rebuilt fleet strip; they do not measure the current card. |
| I1-I7, N1-N3, L1-L2, T1-T10, P1-P9, R2-R12, H1-H9 | Superseded by the session board and the current Home, or owned by the session screen and cross-page parts. Not re-reported as new findings. |

### `docs/desk-terminal-ux-audit.md`

- W-001 to W-004 and W-006 to W-010 remain open. No hyperlink handling, restored tab strip, remappable keys, shell
  marks, multi-session search, command palette, per-session appearance, scrollback setting or readable pane log was
  found in the current build.
- W-005 is partly implemented: the live search form counts matches and shows `n / total`, but it still has no regex
  option.
- Q-1 to Q-6 remain open product questions; none is settled in the UI under review.
- Capability gaps C-017 to C-021, C-035 and C-036 remain "not found in repo".
- The session and desk surfaces were re-walked for this review: the findings above add entry, Home, navigation and
  phone evidence, and do not restate W or Q items as new.

### `UI_AUDIT.md` and `docs/ux-review.md`

- `UI_AUDIT.md` is the Machines audit. Machines belongs to another part and is not reconciled here.
- From `docs/ux-review.md`, the dead components are gone (1), the account section is Sign-ins (2), the Setups name is
  fixed (4) and the date-format fixes are present where they were made (5). The Sync name (3) still misses the two
  Commands links (MACH-02); the same date-format class remains on Admin (ADM-01), the import history (MACH-03) and
  Activity (ACT-01). The many sync entry points (6) are fixed because the old sync controls are gone. The bell and
  Home waiting list (7) and the Home fleet strip (8) remain deliberate duplicates of state; finding 9 remains an open
  product question.

## Overdrive ideas, not recommended for this pass

| Idea | Why it would help | Cost |
| --- | --- | --- |
| One "return to work" strip on Home with the last chat, the last terminal and the last desk | Removes a trip through Sessions or Desks for the most common return | M; needs a per-account recent list and a clear empty state |
| Live pane previews on the desk list | A desk card could show its tab and pane names without opening it | M; needs bounded session reads on the list |
| A single attention vocabulary chip used by the bell, Home, Sessions and Desks | Makes the count mean one thing everywhere | S once SHELL-03 is agreed |
| An explicit "Saved just now" line on the phone desk header | Removes the silent-autosave doubt | S, part of DESK-01 |

## Coverage register

Every page in this part is either a finding above or reviewed with no findings.

| Page or surface | Disposition |
| --- | --- |
| Sign in, including the SSO-folded password form | Reviewed, no findings. The wrong-password recovery, focus and invite mailto are sound. |
| Request invite | Reviewed, no findings. Falls back to advice when no operator address is known. |
| Create account | ENTRY-01 (shared heading with owner setup). |
| Owner setup | ENTRY-01. |
| Join | Reviewed, no findings beyond the raw role term recorded in the [vocabulary](README.md#vocabulary). |
| Reset | Reviewed, no findings. A missing token leaves the submit disabled, and the help line explains the next step. |
| Welcome redirect | Reviewed, no findings. A signed-in person is sent to Home. |
| Token sign in | Reviewed, no findings. |
| Home with data | HOME-02, HOME-03, SHELL-02, SHELL-03 (and SHELL-01 on a failed read). |
| Home first run and empty | HOME-03; the first-session guide and the Add a machine path were reviewed with no further findings. |
| Home launch and plan dialogs | Reviewed, no findings. The dialog states its scope, prompt, machine, agent, effort and approvals in one place. |
| Project rail | Reviewed, no findings. Collapsed and expanded forms both keep Add and the project menu reachable. |
| Sessions list | HOME-01 (chips), SHELL-02, SHELL-03. Grouping, search, row actions and the desk note were reviewed with no further findings. |
| Session chat | SESS-01, SHELL-02. Composer, status, focus and reconnect copy were reviewed with no further findings. |
| Session terminal | SHELL-02. Toolbar, paused input, retry and earlier output were reviewed with no further findings. |
| Session context and details | Reviewed, no findings. |
| Desks list | DESK-03, SHELL-03. Waiting and other desks, templates and row menus were reviewed with no further findings. |
| Open desk | DESK-01, DESK-02. Tabs, panes, layout, the command bar, the on-screen keys and the reconnect card were reviewed with no further findings. |
| Account menu | Reviewed, no findings. Personal settings, instance administration, theme, notifications and sign out are all present at both widths. |
| Top tabs, bottom tabs and More | Reviewed, no findings beyond the terms in the [vocabulary](README.md#vocabulary). |
| FenceStrip and page headers | Reviewed, no findings on the pages in scope. |
| Load-error frame | SHELL-01. |
