## OUTCOME-SHEET-1: a Gaffer plan opens on the short sheet, with access in a drawer (21 December 2026)

Why. A plan from Gaffer opened on the full editor: a long page beside a side panel that scrolled by itself, so the
person scrolled two things and still could not see the whole plan or what held it. A work order already opened on a
short sheet. Of the three layouts in `docs/design/factory-outcome/layouts.html` the summary sheet (C) was chosen.

What changed, all in `GafferOutcome.svelte`.

- A plan Gaffer drafts sets `view = 'sheet'`, as a read work order does. The sheet shows Gaffer's summary with
  **Reply to Gaffer** (which opens the full plan on its reply box), and has **Decline proposal** beside **Edit the
  plan** and **Back**. A plan the person writes themselves still opens in full, and so does a plan that something
  holds (the existing `asideReason` rules, now for both sources).
- The sheet is laid out in labelled rows: **Plan**, **Ready**, **Access**. **Ready** carries the microVM blocker and
  the launch line. With more than one pipeline each pipeline's stage table is folded under **Who does each stage**.
- Decisions, limits and trust were a fold on the sheet; they are now a drawer: a modal `<dialog class="sheet-launch">`
  opened by **Change** and by a limit out of range (`launchOpen`, as before). Escape closes the drawer, not the plan.
  Approvals stay in the open on the sheet (YOLO-SWITCH-1).
- The sheet's status line and start error are in its sticky row with the buttons.
- The full plan's side panel no longer has a height and scroll of its own: the page is the one scrolling area.

No Go or API change.

Tests. `tests/helpers/workspace.mjs` gains `fullPlan(outcome)`, which goes through **Edit the plan** where a test is
about the full plan. `gaffer-outcome.e2e.mjs` checks the Gaffer sheet and its buttons; `work-order.e2e.mjs` drives the
drawer, Escape included. `pathways-choice`, `factory-controller` and `factory-templates` pass unchanged or with the
helper.

Not done. The template plan and the agent-through-MCP start keep their own screens. The pathway choice is only in the
full plan. A held plan still opens in full instead of saying so on the sheet's row. No live machine.
