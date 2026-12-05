## DESK-SESSIONS-OFF-SESSIONS-1: a desk session never shows in Sessions, in the list or the session panel (5 December 2026)

After DESK-WAITING-OFF-HOME-1 the owner, looking at dev.reet.sh/sessions, saw five desk sessions ("PROD_Snicket · Needs
you") under "Pick up where you left off" and said only the Desks page should show desk terminal sessions.

### Why they were there

DESK-WAITING-OFF-HOME-1 left this on purpose: the Sessions page and the session sidebar still kept a desk session that
needed the person, with its desk chip, and said to say so if the owner wanted that gone too. They do now. The
workspace's "nothing open" screen and its panel read the same list as the Sessions page, so one change covers the list,
the panel, "Running now" and the badge counts.

### What changed

- `SessionsPage.svelte` and `TerminalWorkspace.svelte` call `offDesks(sessions, desks)` with no `keep` set, so a session
  on a desk is left out in every state. The workspace no longer computes the needs-you cards at all, since only that
  exception used them.
- The desk chip on a Sessions row, the reads of each desk's pane and colour (`places`, `loadPlaces`, `deskPlaces`) and
  the desk-pane colour of `sessionColourOf` are removed. After Add to a desk the page reads everything again (`load(true)`),
  which refreshes its desk list.
- The empty-state sentence no longer promises that sessions needing you "will be listed here too".
- `sessions.e2e.mjs`, `terminal-workspace.e2e.mjs` and `desks.e2e.mjs` now expect a desk session that needs the person
  to stay off both pages. The move and failed-move checks that went through the Sessions page moved to the desk's own
  Add a running session dialog, which shares `addSession` with it (a desk session is no longer listed to start a move
  from).
- `docs/desks.md`, `docs/session-board.md` and `docs/control-centre.md` say so.

### Left as they were

- With no desk list read (a failed read), every session shows, as before desks. Add to a desk from Sessions still
  offers Move here in the rare case its page list is older than the dialog's fresh read.
- A Factory pipeline's session on a desk is still the pipeline's item on Home.
- A session opened by its address (`/sessions?agent=…&session=…`) still opens, desk or not; only the lists leave it out.

### Checked

`npm run check` in `web/` (144 files, `svelte-check` 0 errors), `npm run build`, and against that build
`sessions.e2e.mjs`, `terminal-workspace.e2e.mjs`, `home-waiting.e2e.mjs` and `desks.e2e.mjs` (Chromium from
`/opt/pw-browsers`) all pass. The new desk case in `sessions.e2e.mjs` fails on the old source, listing "Desk deploy check".

Not checked: the other browser suites, the Go suite, and the page on dev.reet.sh itself.
