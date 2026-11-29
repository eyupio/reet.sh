# Work Order Round Trip Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A clean work order confirms on one screen, the work report's criteria are live, a follow-up can tell and
send back, both halves of the loop sit on the outcome, and the skill has a second address.

**Architecture:** The parser gains two section kinds that only a continuation may use. The report handler asks for the
delivery view before printing. The short sheet is a second view of the New Factory outcome dialog's existing state, so
one code path still builds every request.

**Tech Stack:** Go standard library, Svelte 5 + TypeScript, the `mcp/` package.

**Spec:** `docs/superpowers/specs/2026-11-28-work-order-round-trip-design.md`.

## Global Constraints

- `AGENTS.md` and `CONTRIBUTING.md` bind every task: British spelling, plain words, no em dashes in UI copy or docs,
  tokens for colours, 44 px targets on coarse pointers, light and dark, 390 px and desktop, `web/src/lib/api.ts`
  imports only `./inflight`, no other product named, no skipped tests or lengthened timeouts.
- A steering action is never applied by pasting alone and never to a pipeline or stage other than the one shown.
- Steering sections are refused without `continues:` and over MCP.
- The short sheet sends exactly the request the full review would send for the same state.
- The sheet steps aside for the full review when a stage cannot start, folder trust is required, the readiness read
  failed, or the saved crew could not be read.
- `/skills/integrated-outcome` is one fixed alias; nothing else under `/skills/` is served by it.
- The pull request adds `changelog.d/work-order-round-trip.md` and `docs/handoffs/log/WORK-ORDERS-4.md`.

## Review Focus

1. **A pipeline moves on between reading the work order and Approve.** Expected: its tell or send back is not applied
   and the result says so; the other actions still apply. Pinned in Task 3.
2. **Two pipelines with the same title in the outcome.** Expected: a problem naming the line, never the first match.
   Pinned in Task 1 (the check route) and Task 3.
3. **The live read fails or times out for one pipeline.** Expected: that pipeline prints recorded statuses with the
   recorded footer; the others print live; the copy still happens. Pinned in Task 2.
4. **A work order whose plan needs folder trust or has a stage that cannot start.** Expected: the full review opens
   with one line saying why, not the sheet. Pinned in Task 3.
5. **`/skills` and `/skills/abc` in the browser.** Expected: still the app's own pages. Pinned in Task 2.

---

### Task 1: Tell and Send back in the parser, check route and MCP refusals (Go)

- [ ] Tests first in `internal/gaffer/workorder_test.go`: both sections parse with `continues:`; refused without it;
  two Tells for one pipeline, an empty body, an unknown section spelling (`## Tell agent:`), a Send back with no
  ` / <stage>`, and over-limit text are problems with their line; a work order may hold only steering sections.
- [ ] `WorkOrder` gains `Tells []WorkOrderTell{Pipeline, Text, Line}` and `SendBacks []WorkOrderSendBack{Pipeline,
  Stage, Reason, Line}` (json: `tells`, `sendBacks`). Limits come from the existing tell and send-back validators.
- [ ] `POST /api/v2/gaffer/work-orders/check` resolves each against the outcome as it stands: answers
  `steering: [{kind, pipelineKey, pipelineTitle, stage, stageInHand, text, line}]`; no match, an ambiguous title, a
  stage the pipeline does not have, or a YOLO outcome is a problem with the line.
- [ ] MCP: `reet_check_work_order` reports steering sections with a note that they apply only on paste;
  `reet_add_pipelines` and `reet_start_outcome` refuse a work order that has them, naming the two tools.
- [ ] `go test ./internal/gaffer ./internal/api`, `cd mcp && npm test`. Commit:
  `Read Tell and Send back in a follow-up work order`.

### Task 2: Live criteria in the report, and the second address (Go)

- [ ] Tests first: the report handler and `reet_get_work_report` print live statuses and the live footer when the
  delivery read succeeds, recorded ones when it fails, per pipeline; `WorkReport` gains only what it needs to be told
  the live statuses (keep it pure: pass them in). Reuse the delivery review's read and its wait; add no new machine
  message.
- [ ] `GET /skills/integrated-outcome` and its `SKILL.md`, index and file routes serve the built-in skill; `/skills`
  and `/skills/abc` still fall through to the app; the page's own links and copied prompt on the alias page point at
  the alias.
- [ ] Commit: `Print live criteria in a work report and serve the skill at a second address`.

### Task 3: Web

- [ ] Short sheet for a clean work order (new outcome and adding), built on the dialog's existing state; **Edit the
  plan** opens the full review; the step-aside rules; unit tests for the pure summary function; e2e asserts the posted
  request equals the one the full review posts for the same order.
- [ ] Steering rows with checkboxes, applied in the order send back, tell, add; the result screen; e2e for Review
  Focus 1 and 2.
- [ ] The outcome detail's **Work with your agent** row with **Copy for your agent** and **Paste a work order**.
- [ ] Screenshots at 390 dark and 1440 light looked at; `npm run check`; the Factory suites; the design detector once.
- [ ] Commit(s): `Confirm a work order on one screen`, `Tell and send back from a pasted work order`,
  `Put copying a report and pasting a work order on the outcome`.

### Task 4: Words

- [ ] Skill topics (`continuing.md`, `work-order.md`, `work-report.md`, `SKILL.md` under 120 lines), `docs/factory.md`,
  `docs/mcp.md`, the changelog fragment and `WORK-ORDERS-5.md`; hooks tests and `scripts/check-docs.py`.
- [ ] Commit: `Document the work order round trip`.
