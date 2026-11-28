## WORK-ORDERS-1: Continue an outcome from a work order, and copy its work report (28 November 2026)

Why. The second half of Task 6 (reading a pasted work order into the plan review): a work report an outside agent
read back names `continues: <id>`, and the person needs a way to get that report in the first place and a way to
approve the added pipelines it asks for.

What changed.

- `web/src/lib/GafferOutcome.svelte`: a new `continuing` state (distinct from `Factory.svelte`'s own unrelated
  `adding`) holds the outcome a clean work order's `order.continues` names, read with the existing `getGafferOutcome`.
  Setting it changes the dialog's title to `Add to "<objective>"`, seeds the plan's project and single agent from
  that outcome (the server refuses a work order that names both `continues` and `crew`, so there is never a crew
  suggestion to apply instead), and hides what only a brand-new outcome needs: the project/agent/model/effort
  fields, the saved-crew block and crew editor, the image attachment, and the access/limits/approvals/decisions
  settings. The primary button becomes **Approve and add**, which calls the existing `addGafferPipelines` with the
  same `stagePlan(...)`-derived stages, tiers, parts and criteria the start path already builds, instead of
  `createGafferOutcome`. `ask()`, `writeOwn()` and a fresh `readWorkOrder()` all clear `continuing`, so a stale
  target never survives into an ordinary plan. `AddPipelines.svelte` is untouched, as the plan said.
- `web/src/lib/api.ts`: `addGafferPipelines`'s `stages` parameter is widened to the same shape `GafferOutcomeInput`'s
  sessions already send (tier, tierWhy, backup, moreBackups, part, brief), matching what `AddPipelinesInput.Sessions`
  on the server already accepts. The narrower type was not actually stopping the richer plan data from reaching the
  wire (the values passed are typed variables, not object literals, so TypeScript's excess-property check never
  applied), but the declared type now says what the function actually sends.
- `web/src/lib/factory/PipelineDetail.svelte` / `Factory.svelte`: the outcome's **⋯** menu gets **Copy for your
  agent**, for a non-archived outcome only (an archived one still offers nothing but Restore, as
  `factory-pieces.e2e.mjs` already fixes). The detail only asks; `Factory.svelte`'s new `copyReport` reads
  `getWorkReport`, writes it to the clipboard and reports "Copied" or the failure in the page's own notice banner,
  the same way every other menu action already does, rather than copying `CopyButton`'s own feedback into the menu.

Tests. Two browser scenarios added to `web/tests/work-order.e2e.mjs`: copying the work report, and pasting a
`continues` work order through to **Approve and add**'s POST, with the hidden controls checked by absence. Run
against the pre-change build, the suite failed at the first new scenario for the right reason (the "Copy for your
agent" button does not exist yet); `web/tests/helpers/workspace.mjs` gained
a `{text}` answer shape so a route can serve a plain-text body (the work report) instead of always JSON-encoding it.
`gaffer-factory.e2e.mjs`'s exact menu-contents assertion was updated for the new item. Full browser suite run:
`work-order.e2e.mjs`, `gaffer-factory.e2e.mjs`, `factory-pieces.e2e.mjs`, `gaffer-outcome.e2e.mjs`,
`gaffer-factory-session.e2e.mjs`, `factory-delivery.e2e.mjs`, all green at 1280/1440/390 px. `npm run check`
(135 unit test files, `svelte-check`) passes.

Not done. Continuing an outcome keeps every tier on that outcome's own single agent; the richer per-tier crew editor
is not offered, so a continuing work order cannot ask for a different agent per tier the way a new outcome's plan
can. The MCP side of `continues` (`reet_add_pipelines`) is Task 8's, not this one's.
