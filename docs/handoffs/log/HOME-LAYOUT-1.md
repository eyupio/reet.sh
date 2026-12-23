## HOME-LAYOUT-1: Home leads with your work, with side panels you can arrange (23 December 2026)

**Asked for.** A better laid out, more professional Home, with options, so the person feels at home. Two choices were put
to the owner and settled: a main column with a side panel (over one long column, or a grid of cards), and a Customise
menu for panels, order and density (over fixed layouts, or free dragging). This entry is the design record; there is no
separate spec.

**What changed** (web only; no route, no server read and no setting is new).

- `Home.svelte`: the head is the greeting with the person's first name over one line of counts, then Projects (narrow
  screens), the way back to a desk, **Customise** and **New session**. The page's heading for a screen reader is still
  "Home". The counts line leaves out what is zero and says "All quiet" when nothing is left.
- The body is `.main` (Waiting for you, the first-run card, Your work) and `aside.side`. The side goes beside the main
  column when that column has 948 px for the list or 1088 px for the board (`beside`, from the measured width, because the
  project rail can be folded or resized); otherwise it follows the work. It is sticky and scrolls on its own.
- The side panels are Your machines, Factory working without you, Plans and On your Desks. A panel with nothing to show is
  not drawn. Machines and Factory working now start open; a browser that saved them closed keeps them closed.
- `homeLayout.ts` and `HomeCustomise.svelte`: the order, the hidden panels and the density, under
  `reet.home.layout.<user id>`. A read takes only what it knows and puts an unknown panel at the end, so adding a panel
  later needs no migration. The menu is an HTML popover, a sheet on a phone. Waiting for you is not offered.
- The two views are **List** and **Board** under the heading **Your work** (they were Continue working and Planning
  board), and the board's own first tab is **All** (it was Board, under a button also called Board: HOME-02 in
  `docs/design/ux-review/entry-home-sessions.md`). The list's region is still named Continue working for a screen reader.
- `SessionBoard.svelte`: one toolbar in place of two rows. In a narrow stage a compact card is a column: the title
  (two lines at most), its state and age, then where it runs.
- `WaitingItem.svelte`, `SessionWaitingItem.svelte`: the row starts at 600 px of its own width (it was 720), stacked in two
  columns below 900. Only the first entry on Home has a filled button.
- `glance.ts`: the hover card of a full-width row opens as far right as it fits. At the row's left it covered the names of
  the next rows, and in the narrower column a pointer moving down the list landed on the card.

**Checked.** Unit tests and `svelte-check`; the browser suites that open Home (listed in the pull request); by eye in light
and dark at 1920, 1440, 1280, 834 and 390 px, busy, calm, empty, compact and with the menu open.

**Not done.** Dragging panels, and keeping the layout on the server so it follows the account to another browser: like every
other Home choice it stays in this browser. The Home pictures replaced in `docs/images/workspace/` are left in place, as
`capture-docs-workspace.mjs` does.
