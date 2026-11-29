## WORK-ORDERS-5: The work order round trip: a short sheet, live criteria, steering and the outcome row (2026-11-28)

A clean work order confirms on one screen, the work report says what is true now, a follow-up can tell and send back,
and both halves of the loop sit on the outcome. Design: `docs/superpowers/specs/2026-11-28-work-order-round-trip-design.md`;
plan: `docs/superpowers/plans/2026-11-28-work-order-round-trip.md`.

**Grammar, check route and MCP (`internal/gaffer`, `internal/api`)**

- `## Tell: <pipeline title>` and `## Send back: <pipeline title> / <stage name>` (split at the last ` / `), only with
  `continues:`. At most one of each per pipeline; a near miss (`## tell:`, `## Send-back:`) is refused, never read as
  something else. A continuation may hold only steering sections.
- `POST /api/v2/gaffer/work-orders/check` answers `steering: [{kind, pipelineKey, pipelineTitle, stage, stageInHand,
  stageIndex, text, line}]`, resolved against the outcome as it stands; no match, two pipelines of one title, a stage
  not reached, a send back in delivery review and a YOLO outcome are problems with their line.
- The browser's tell and send-back routes take optional `stageInHand` and `stageIndex`; the service refuses with 409
  (`*gaffer.StageMoved`) once the pipeline has moved on, part of a split stage included, checked inside the write.
- Over MCP steering is paste only: `reet_check_work_order` lists it with a note; `reet_start_outcome` and
  `reet_add_pipelines` refuse it, naming `reet_tell_pipeline_agent` and `reet_send_pipeline_back`.

**Live criteria and the second address**

- The report route and `reet_get_work_report` ask each pipeline in or past delivery review for its delivery view, all
  at once within the review's own wait; a pipeline whose read fails prints what was recorded, read with its evidence
  (`Service.WorkReportOutcome`), so a recorded `passed` and `needs_work` now show. Footers: `Statuses are live, read
  from the branch just now.` and `Statuses are as last recorded; the delivery review in reet is the live view.`
- `/skills/integrated-outcome` (page, `SKILL.md`, index and files) serves `factory-contract`; every other `/skills…`
  path is still the app's.

**Web (`web/src/lib`)**

- `GafferOutcome.svelte`: a clean read opens the short sheet (`view = 'sheet'`), a second view of the same state. Its
  Approve calls `approve()` or `addToOutcome()`, as the full review does. `asideReason` puts it aside, with one line at
  the top of the full review and the focus on it, when the saved crew could not be read, a stage cannot start, Google
  Antigravity needs folder trust, or the machine's sign-ins or model lists could not be read. Anything else holding
  Approve is said on the sheet and **Edit the plan** becomes primary. A pathway is shown by name with its stages.
- Steering rows (`steeringRows`): real checkboxes, ticked by default, the label naming the action and the stage in
  hand, the text as plain text (`aria-describedby`). `applySteering` runs send backs, tells (fresh `requestId` each),
  then the add (on the outcome re-read, as a send back moves its revision), each failure a row of its own; the result
  is a focused `role="status"` region. With only steering the button reads **Approve N actions**.
- `addTo` prop: opened from **Paste a work order**, the box is focused; a paste with no `continues:` is sent with the
  `objective:` line replaced by `continues: <id>` and `crew:` blanked, so every line keeps its number (`withContinues`);
  one that continues another outcome is refused on its `continues` line, naming that outcome.
- After the branch review: from **Paste a work order** the dialog only adds to that outcome. A `project:` other than
  the outcome's (or one the person does not have) is refused on its line, and a read that does not come back as a
  continuation of that outcome is refused on line 0; nothing opens. Every helper that walks a paste's lines splits on
  `\r\n`, a lone `\r` and `\n` alike (`orderLines`), as the parser does. A tell or send back lost on the network reads
  **Not known.** with "It may have arrived", by `mayHaveArrived`, not **Not done.**
- `PipelineDetail.svelte`: the **Work with your agent** row (not for archived outcomes; Paste only while running);
  `Factory.svelte` copies the report with `copyLater` and shows **Copying…** until the live read returns.
- Pure helpers in `gafferOutcome.ts` with unit tests: `sheetSummary`, `sheetStages`, `pipelineTiers`, `tierReasons`,
  `steerLabel`, `steerOrder`, `continuesOf`, `withContinues`; `workOrderKind` names the outcome it will add to.

**Words.** Skill topics (`continuing.md`: Tell and Send back with an example and every refusal; `work-report.md`: both
footers; `work-order.md`; `SKILL.md`, 87 lines, names the second address once), `docs/factory.md`, `docs/mcp.md`,
`changelog.d/work-order-round-trip.md`. `TestIntegrationSkillEveryWorkOrderShownParses` now also requires a Tell and a
Send back that parse; `TestIntegrationSkillEntryIsShort` keeps `SKILL.md` under 120 lines with the address once.

**Checked.**

- `cd web && npm run check`: 136 test files passed, svelte-check 0 errors.
- Browser suites against a built UI: `work-order` (28 cases, new: the sheet at 390 and 1440 px in both themes with the
  Approve button on screen unscrolled at 390x844; the same request from the sheet and from **Edit the plan**, deep-equal
  without the request id, new and adding; the three step-aside cases with focus; a pathway on the sheet; steering ticks
  and unticking; Review Focus 1 (a moved pipeline is not told, the send back and the add are done, in order); Review
  Focus 2 (an ambiguous title is `Line 10:` and nothing opens); the outcome row at 390 and 1440 px with the phone menu
  still on screen; paste on an outcome, another outcome refused, no paste on finished or archived; a slow report copied
  from inside the click), `factory-pieces`, `gaffer-factory`, `gaffer-outcome`, `factory-delivery`,
  `factory-templates`, `pathways-choice`: all exit 0.
- `go test ./internal/api -run 'IntegrationSkill|Hosted|Builtin'`: ok.
- After the review fixes: `npm run check` (136 test files, 0 errors); `work-order` (30 cases, new: another project, an
  unknown project and a read that is not a continuation, each refused from the outcome; a tell aborted on the network),
  `factory-pieces` and `gaffer-outcome`: exit 0. A unit test covers lone `\r` text.
- Hooks tests: `Ran 31 tests … OK`. `mkdocs build --strict` and `python3 scripts/check-docs.py`: `Docs checks passed:
  77 pages`.
- The design detector on the changed files: no findings. Screenshots of the sheet, the steering rows, the result list
  and the outcome row at 390 px dark and 1440 px light were looked at.

**Not checked.** A live controller with real machines and agents; a screen reader; Safari and iOS (the in-click copy is
checked in Chromium with a stubbed clipboard).

**Known limits.**

- The steering code landed in the first web commit with the sheet, as they share the dialog's state; the second web
  commit holds its tests.
- The sheet's step-aside is one way: once the full review is open, approval happens there.
- A work order pasted on an outcome whose `project:` names another project is not warned about; the pipelines join the
  outcome's project, as on any continuation.

**Two failures that passed when run again, and their causes.** Both were first recorded here as unexplained, which
the review of this pull request rightly refused. Each was then reproduced on purpose and fixed at its cause.

- `web/tests/gaffer-goal.e2e.mjs` (CI for #992): the image block clicked **Chat options** before the session had
  loaded, so on a slow run it opened a general chat's options, which the chat closes when it moves to the session.
  Delaying `/api/v2/terminal/sessions` by 3 seconds failed it every time. The block now waits for the chat to be about
  the session, as the suite's other blocks do. The product was right and is unchanged.
- `TestSkillBuddyFutureStagePinsReviewedGuidanceAndRefusesRunningStage` (one local run): a real race in the product.
  Choosing a skill for a stage wrote on the revision it had read, and the outcome supervisor writes the same record as
  it launches a pipeline, so a choice made in that moment was refused with "The stage changed… Refresh and choose
  again" though nothing the person chose had changed. 5 of 300 runs failed before; the route now reads again and judges
  the stage on the record as it stands, and 300 of 300 pass. The test is unchanged.

**Send back, from the same review.** A send back stopped the stage's goal before its last check, so one refused at
that check (the pipeline moved on, or the outcome went to YOLO or was archived in between) left Gaffer no longer
following the pipeline. The Factory page's own send back had the same fault. The goal is now stopped only once the
send back is saved.
