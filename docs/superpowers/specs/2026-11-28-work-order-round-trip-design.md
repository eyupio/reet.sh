# Work orders: the round trip on the outcome, a short sheet, live criteria and steering

Date: 2026-11-28. Status: design, awaiting approval. Builds on `2026-11-28-factory-work-orders-design.md` and
`2026-11-28-work-order-crew-design.md`.

## Intent

Five ideas raised while building work orders and not built. Together they make the round trip with an outside agent
shorter to use and more truthful: a clean work order confirms on one screen, the report says what is true now, the
follow-up can correct running work, and both halves of the loop sit on the outcome they belong to.

## Decided with the owner

1. **Steering by paste** covers two actions: tell a pipeline's working agent something, and send a stage back with a
   reason. Moving on, retrying, stopping and merging stay on the Factory page.
2. **A short sheet** opens for a clean work order, with **Edit the plan** opening today's full review.
3. **`/skills/integrated-outcome`** is a second, fixed address for the `factory-contract` skill. The copied prompt keeps
   `/eyupio/factory-contract`.

## Goals

- Approve a clean work order without scrolling, on a phone.
- A work report's criteria say what the delivery review says now, when the machine can be asked.
- A follow-up work order can tell and send back, and nothing happens until the person confirms each action.
- Copy a report and paste a follow-up from the outcome itself.

## Non-goals

- Steering over MCP by work order: a connected agent already has `reet_tell_pipeline_agent` and
  `reet_send_pipeline_back`, under their own rules. A work order sent over MCP with steering sections is refused,
  naming those tools.
- Move on, retry, stop, merge or approvals by paste.
- A general `/skills/<name>` namespace. One alias only.
- Changing what the full plan review looks like.

## Anti-goals

- The short sheet must not hide anything the person would have had to act on in the full review: a stage that cannot
  start, an unmatched project, a pathway, YOLO or folder trust being needed. If the plan needs a choice the sheet does
  not offer, the sheet says so and **Edit the plan** is the primary action.
- A steering action must never be applied by pasting alone, and never to a pipeline or stage other than the one shown
  to the person when they confirmed.

## 1. The short sheet

Opens instead of the plan step when a work order reads clean. One screen at 390 px for a typical order.

```
Work order                                  Close

✓ Read: 1 pipeline, 5 stages, 2 criteria.
  Nothing starts until you approve.

Add CSV export to the reports page
in reports-api on workshop

Export endpoint
  Plan › Code (2 parts) › Review › Test › PR
  Heavy: Claude Code · opus · high   suggested
  Standard: Codex                    suggested
  2 acceptance criteria

✓ 5 of 5 stages ready on workshop

Approvals: Ask me · Decisions: Ask me

[ Approve and start ]   Edit the plan   Back
```

- It shows, per pipeline: title, the stage line, the tiers a crew was suggested for with who, the count of criteria
  (expandable to read them), and a tier's reason when the order gives one. Then Launch readiness's one-line count, and
  the approvals and decisions the outcome will start with (the account's defaults, never YOLO).
- **Approve and start** sends exactly the request the full review would send for the same state. One code path builds
  it; the sheet is a different view of the same dialog state, not a second form.
- **Edit the plan** opens the full review with everything as read. Coming back from the full review to the sheet is
  not offered: once editing, the full review is where approval happens.
- The sheet steps aside for the full review by itself, with one line saying why, when: a stage cannot start; folder
  trust is required (Antigravity); the readiness read failed; or the saved crew could not be read.
- Adding to an outcome (`continues:`) gets the same sheet, headed **Add to “…”**, with **Approve and add**.

## 2. Live criteria in the work report

`WorkReport` stays pure. The handler that serves **Copy for your agent** (and `reet_get_work_report`) first asks for
the pipeline's delivery view the way the delivery review does, for each pipeline that has criteria and is waiting in or
past delivery review, within the same wait the review uses. Where that read succeeds the report prints the live status
and the footer line reads `Statuses are live, read from the branch just now.`; where it fails or does not apply, the
report prints what it prints today, with today's line. One pipeline's failed read does not fail the report.

## 3. Steering by paste

A work order with `continues: <id>` may carry, beside or instead of `## Pipeline:` sections:

```markdown
## Tell: Export endpoint

Use the existing CSV writer in internal/export; do not add a dependency.

## Send back: Export endpoint / review

The review missed the permission check on shared reports.
```

- `## Tell: <pipeline title>` then the text; `## Send back: <pipeline title> / <stage name>` then the reason. Titles and
  stage names are matched exactly, any letter case, against the outcome as it stands when read; no match, or two
  pipelines of that title, is a problem with its line. Limits are the existing ones for a tell and a send-back reason.
- At most one Tell and one Send back per pipeline per work order. Without `continues:` these sections are refused.
- The sheet (or full review) lists each action as a row with its own checkbox, ticked by default, showing the pipeline,
  the stage in hand as reet reads it now, and the text. **Approve** applies the ticked ones through the calls the
  Factory page's own buttons make, in order: send back first, then tell, then add pipelines. Each is tied to the stage
  the person was shown: if the pipeline has moved on since, that action is not applied and the result says so.
- The result screen says, per action, done or not done and why. A YOLO outcome refuses tell and send back by paste,
  as it refuses them over MCP.
- Over MCP: `reet_check_work_order` reports these sections as understood but not applicable; `reet_add_pipelines`
  refuses a work order that has them, naming `reet_tell_pipeline_agent` and `reet_send_pipeline_back`.

## 4. The round trip on the outcome

The outcome detail gains one row, **Work with your agent**, with two actions side by side: **Copy for your agent**
(as now, also kept in the ⋯ menu) and **Paste a work order**, which opens the dialog on its first step in adding mode
for this outcome, textarea focused. A work order pasted there without `continues:` is offered as "Add to this outcome"
with the id filled in, since the person chose the outcome; one with a different `continues:` id is refused, saying
which outcome it names.

## 5. A second address

`GET /skills/integrated-outcome`, its `/SKILL.md`, and its `/.well-known/agent-skills/...` index and files serve the
built-in `factory-contract` skill exactly as `/eyupio/factory-contract` does. Fixed path; no other name under
`/skills/` is served by this. The signed-in app's Skills page is a client route and keeps working; a test proves
`/skills` and `/skills/<anything else>` still reach the app.

## Parts to build

1. Parser: Tell and Send back sections (Go, `internal/gaffer/workorder.go`); refusals over MCP.
2. Live criteria: the report handler and MCP read; report footer wording; skill topic.
3. The alias route and its tests.
4. Web: the short sheet; steering rows and results; the outcome's **Work with your agent** row.
5. Skill topics, `docs/factory.md`, `docs/mcp.md`, changelog fragment, handoff entry.

## Left to the builder

The sheet's exact layout within the dialog's existing look; result wording; where the row sits in the outcome detail.

## Risks

- The sheet could hide a needed choice. Mitigation: the step-aside rules above, each with a test.
- Steering applies real changes to running work. Mitigation: per-action confirmation, tied to the stage shown, existing
  server rules, no MCP path.
- The live read adds a machine round trip to copying a report. Mitigation: the review's own wait, per-pipeline
  fallback, and the copy still starts inside the click.
