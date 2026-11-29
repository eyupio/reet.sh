## MOBILE-3AM-1: a review of reet on a phone and a tablet for an operator with no laptop, with the small gaps closed (29 November 2026)

The question: it is 3am, something is down, and the person on call has only a phone or only a tablet. Can they sign in,
see what needs them, find a machine, type in a terminal on it, use a Desk, talk to an agent, decide a Factory pipeline,
and read Activity and Backups?

### Verdict

- **Phone, upright (390 × 844, 360 × 740): good enough.** Every step of the path works with a thumb, nothing scrolls
  sideways, and the terminal has the keys a phone keyboard lacks.
- **Phone, held sideways (844 × 390): a single session only.** A session's terminal and a chat work, with 6 or 7 rows
  in view above the keyboard. A Desk shows no terminal at all (see left, 1). Turn the phone upright.
- **Tablet, upright (820 × 1180): good enough.** It gets the desktop top bar and the tablet touch rules.
- **Tablet, held sideways (1180 × 820): good enough after this change.** It gets the desktop layout. Before, the session
  workspace's touch rules stopped at 1099 px, so its toolbar and sessions panel had 22 to 40 px targets, and Jump in the
  top bar was a 14 px field.

### The path walked

Chromium with touch, a coarse pointer and `isMobile`, at 390 × 844, 360 × 740, 844 × 390, 820 × 1180 and 1180 × 820, with
the suites' fixtures; the on-screen keyboard is the suites' shrunk visual viewport (500, 430, 200, 820 and 460 px left).
Light everywhere; dark for the chat, the Factory decision, a zoomed Desk and the terminal.

- **Sign in**: one screen upright; held sideways the form starts below the fold and needs one scroll.
- **What needs me**: Home leads with Waiting for you; the bell opens a sheet of the same items with their actions.
- **Find a machine**: Machines has a search, a status list and "N need attention"; a card says online or offline and
  holds Open terminal. Sessions groups by machine.
- **Taps from Home to a live shell on a named machine**: 2 (Machines, Open terminal), 3 with the search, and one more on
  the terminal to raise the keyboard. The same on a tablet.
- **Terminal**: Esc, Tab, Ctrl, Alt, Shift, Ctrl+C, `/`, `|`, `-`, `~` and the four arrows in one row, the arrows and
  the second row's button always in view; the second row has Enter, Backspace, Delete, Home, End, Page Up and Down,
  symbols, Ctrl combinations and function keys. Compose takes a long command in a normal field; Paste, Search and
  Earlier output (scrollback) are in the toolbar. With the keyboard up the keys sit on it: 21 to 26 rows at 390 × 844,
  16 at 360 × 740, 6 or 7 at 844 × 390 (the host is told 8, the floor), 38 at 820 × 1180, 16 at 1180 × 820.
- **Desk**: a phone shows one pane with the pane names as chips (no splits, no zoom, by design); a tablet shows the
  split, each pane with its own keys; Zoom in the pane's menu fills the area with one pane and Show all panes
  brings the rest back (tried at both tablet sizes).
- **Agent chat**: the approval card's three buttons are 46 px or taller and the command wraps; the composer and Send sit
  on the keyboard.
- **Factory**: the decision card fits 390 px with its recommended action first, and can be minimised.
- **Activity, Backups**: readable, one column, no sideways scroll.

### Fixed

1. **Fields under 16 px on a touch screen wider than 560 px** (a phone held sideways, any tablet): sign-in's email and
   password, Home's board search and sort, the Machines search and Jump in the top bar were 14 px, and a touch browser
   zooms the page in to a smaller field when it takes focus. `web/src/app.css` now sets 16 px for any coarse pointer;
   Jump and Home's board, which set their own size, do the same.
2. **A tablet held sideways had desktop-sized targets in the session workspace**: the two touch-tablet rules
   (`SessionSidebar.svelte`, `TerminalWorkspace.svelte`) stopped at 1099 px and now reach 1366 px, which is what
   `TOUCH_TABLET` in `terminal/sizing.ts` already calls a tablet.
3. **A focused phone terminal did not say which machine it was on**: focus, which is how a phone opens a session, hid
   the line with the project and machine, and the pane's own header, which names the machine, is hidden there too. A
   shell opened from a machine's card read "Terminal" and nothing else. The slim header now shows the location line
   under the title, with the keyboard up too, in the same 44 px row.
4. **A dark band under the terminal in the light theme**: xterm's sheet paints `.xterm-viewport` black; it showed below
   the last row (3 to 12 px). `DeskPane.svelte` already cleared it; `TerminalPane.svelte` now does.
5. **Controls under 44 px on touch**: Activity's filters (36), Forgot password on sign-in (32), and the Machines page's
   folds (Show the steps 22, Projects and Advanced machine maintenance 32).

Tests: the new `web/tests/tablet.e2e.mjs` (in `ci-terminal-ui.txt`) holds 1, 2 and 5; `terminal-phone.e2e.mjs` holds 3
and 4. Each assertion was seen failing against a build of the commit before.

### Left, by how much it would hurt

1. **A Desk on a phone held sideways shows no terminal.** At 844 × 390 the top bar, the desk's header, the tab bar, the
   pane chips, a two-line toolbar and the pane's header take all 390 px; the terminal and its keys have no height, with
   or without the keyboard. Upright it works. It needs the layout thought again for a short screen (fold the header,
   tabs and chips into one row, or open the pane as a session), not a rule: making the toolbar one line alone still
   leaves nothing.
2. **A phone held sideways does not name the machine in a focused terminal.** The heading there is 100 px wide and one
   line; the fix in 3 above is upright only.
3. **Paste and Ctrl+C start out of view on a phone.** Paste is the eighth tool in a toolbar that scrolls sideways, and
   Ctrl+C the sixth key. Both are reachable (the rows fade where there is more, and Ctrl then C works). Their order is
   a product choice.
4. **The terminal toolbar's tools are icons without words on a phone** (they have names for a screen reader and a
   tooltip a finger cannot open). Earlier output and Show sessions are labelled.
5. **A session row's project, branch and agent are in its tooltip only**, which touch cannot open.
6. **A chat on a phone held sideways with the keyboard up** has its composer 7 px under the keyboard's edge in the
   simulation: the header, the approval line, the skills line and the composer need more than 200 px. Hiding the skills
   line while typing there would fix it.
7. **The chat's model list and star are 36 px on touch**, set so on purpose in `ChatPane.svelte`; left as they are.
8. **`web/tests/loading-workspace.e2e.mjs` fails on main** ("/sessions 390: toolbar moved horizontally", 1 px) before
   and after this change. It is in no CI list.

### Not checked

Real iOS Safari and real Android keyboards cannot be run here. The zoom-on-focus, keyboard and touch-size findings rest
on Chromium's emulation and on the rule that a touch browser zooms to a field under 16 px; an iPhone is known to, an
iPad was not confirmed. Not seen at all: how a real keyboard's autocorrect and composition behave in the terminal, the
clipboard prompt for Paste, selecting terminal text with a long press, safe areas, and the real keyboard heights.
