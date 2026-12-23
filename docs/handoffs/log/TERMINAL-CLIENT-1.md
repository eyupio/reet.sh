## TERMINAL-CLIENT-1: Desks and Sessions as one terminal client (23 December 2026)

**Why:** the owner asked for a professional terminal client on both pages, with more choice for the person using it. The
design ([spec](../../superpowers/specs/2026-12-23-terminal-client-design.md), with a mock-up) was approved before any of
it was built, and the plan is [beside it](../../superpowers/plans/2026-12-23-terminal-client.md).

**What changed:**

- **The frame.** Both pages have a side panel that starts with the machines, one row, and a status bar. The parts are
  shared: `sidePanel.svelte.ts`, `MachineList`, `StatusBar`, `paneTools.ts` with `PaneToolButtons`. `DeskToolbar`,
  `DeskTarget` and `DeskHost` are gone. Pressing a machine starts a shell in the folder last used there.
- **The palette** (`CommandPalette`, `palette.ts`) takes Jump's place on a desk and in Sessions. It runs the same handlers
  as the buttons and never sends anything to a shell by itself.
- **Looks** (`appearance.ts`, `themes.ts`): eight themes, one for each machine if wanted, and line spacing. Above 1.0 the
  box-drawing characters come from a small font face with taller metrics, so borders still join.
- **Keys** (`shortcuts.ts`, `ShortcutsDialog`): each can be changed, and a clash is refused with its reason.
- **Comforts.** Links (`linkify.ts`), pattern search (`search.ts`) and tabs that come back (`tabs.ts`). Pattern search has
  its own finder because the search add-on finds `\d+` once for each digit of a number and steps back to the wrong one.
- **10,000 lines** in tmux for each new shell (`historyLimit` in `internal/terminalhost/layout.go`).

**Found on the way:**

- An open dialog reserved a scrollbar's width on these two pages, so each one resized every open shell twice.
- `POST /api/v2/terminal/sessions` said a plain shell's folder could not be opened as `tool_not_installed`. It says
  `folder_unavailable` now, which is what sends a press on a machine to the home folder.
- A toast that came in under a resting pointer never left, and could sit on the button just pressed.
- `terminal-focus` failed on `main` and passes.
- `Page.keyboard` in a browser test does not wait for a terminal. A session just chosen is still connecting, and what is
  typed then is dropped, so wait for `data-connection-state="live"` on its own pane first.

**For the next change:** what is fixed over a page with the status bar adds `--status-bar` to its place at the foot
(`Toast.svelte`, `GafferChatWidget.svelte`). A session's lesser tools are in Session actions, so a browser test opens that
first.

**Where the terminal's text starts**, at 1440 × 900: a desk 140 px, a session 147 px. A desk at 390 px: 149 px. The design
asked for 140, 150 and 160 at most.

**Checked:** `npm run check`, `go vet ./...`, and the tests of `internal/api`, `internal/terminalhost`,
`internal/terminalbroker` and `internal/desk`. All 127 browser suites that need no live server ran against the built page:
124 passed, and three had checks that were out of date, were corrected and pass. The test that drives a real shell in tmux
through the browser passes. Desks, a desk, Sessions and its start page were looked at in light and dark, at 390 px and
1440 px.

**Not checked:** a machine over a real network, Firefox, a real Mac, a real phone, and a screen reader.

**Not done:** a toast in the right corner covers part of the chat's row of controls for its few seconds, and the plain
search can move to another match when the terminal changes size while you search. Both were so before.
