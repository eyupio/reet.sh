# Automatic delivery verify: the pipeline checks its own criteria, the person is told

Date: 2026-12-03. Status: design, awaiting approval. Changes the delivery review of
`2026-11-28-factory-work-orders-design.md`.

## Why

A pipeline with acceptance criteria stops in `delivery_review` with every criterion `unverified` and no evidence.
Evidence is only ever written by a person (`AddDeliveryEvidence`, called only from the HTTP handler), and
`DecideDelivery` accepts a delivery with nothing verified. The stage agents see the criteria in their prompt but cannot
record anything against them. So every delivery arrives empty, and **Accept** is a rubber stamp.

## Decided with the owner

1. **Gaffer accepts by itself** when every criterion passed and the pull request's checks are green, then tells the
   person what was checked, challenged and fixed. This reverses the rule in `outcome_delivery.go` that accepting is
   "never Gaffer's or a model's to take". The person is stopped only when something still needs work or cannot be
   checked.
2. **A separate verify agent** checks the criteria, not the agent that did the work.
3. **The verify agent runs a chosen skill**, set at three levels, most specific first: the pipeline's own choice, the
   pathway's default, the person's overall default in their Gaffer settings.
4. **Two automatic send-back rounds**, then it stops for the person. A send-back already moves the stage up one tier,
   once (TIER-SENDBACK-1), so the second round runs on the heavier model.

## Design

### A `verify` stage kind

`verify` joins `skillbuddy.Stages`. It reuses everything a stage already has: crew tier, agent, model, session,
goal, hand-over, usage, send-back, and per-stage skills (`SkillGuidance`).

- **Placement.** A pipeline with criteria always has exactly one verify stage, after every work stage and before
  `merge`. `outcomePieces` inserts it when the pathway or plan did not; a pathway may place it explicitly to set its
  skill. `validPathwayOrder` allows `verify` only after the last non-custom work stage and before `merge`.
- **Without criteria** no verify stage is added, and nothing changes.
- **Prompt.** `stageWork["verify"]`: check each numbered criterion against the commit in this folder; do not change
  code; for each criterion say passed, needs work or cannot check, with what you looked at (a file and line, a command
  and its output, a check name). The criteria list with IDs comes from `criteriaPrompt`.
- **Default tier** standard.

### Skill at three levels

- Pipeline: the verify stage's `SkillGuidance`, editable while pending like any stage's skills today.
- Pathway: the verify stage's `Skills` in the pathway editor. A pathway with no verify stage uses the next level.
- Person: `GafferCrew.VerifySkills []string` (up to `MaxStageSkills`), on `/account/gaffer`.
- None of the three: the verify stage runs on its prompt alone.

### Recording verdicts

Gaffer's reviewing model already reads a stage's session and calls `hand_over{summary}`, one tool call per review.
For a verify stage its `hand_over` also takes `verdicts: [{criterion, verdict, note}]`, by criterion number, with
`verdict` one of passed, needs_work or unverified, and its system prompt lists the numbered criteria. (Built this way
rather than as a `record_verdict` tool called once per criterion: a review makes one call, and the verdicts belong to
the handover.) Each becomes a note `GafferEvidence` at the commit the machine reports, with `By: 0`,
`ByName: "Gaffer verify"`, written in the same record write that closes the stage. A criterion with no verdict is
recorded `unverified` with the note "The verify agent did not report on this criterion." Nothing is recorded while
the commit cannot be read. The person's evidence and the verify stage's share `addEvidence`, which makes room the same
way. Naming a GitHub check as evidence stays the person's: piece 3 reads checks for itself.

### What happens after verify hands over

`advancePipeline`, on leaving a verify stage, reads the delivery view at the live head (`readDeliveryHead`, as the
review does) and:

| Result | Action |
| --- | --- |
| Every criterion `passed`, checks green or no pull request | Record a decision `accept` with `ByName: "Gaffer"` and `By: 0`, set `DeliveryAccepted`, carry on to merge or done. |
| A criterion `needs_work`, fewer than 2 automatic rounds | `sendPipelineBack` to the last work stage with `sentBackWords` of the failing criteria. Count the round on the pipeline (`VerifyRounds`). |
| A criterion `needs_work` after 2 rounds, any `unverified`, checks red or pending, head unreadable | `delivery_review` for the person, as today, now with the evidence filled in. |

`acceptedStillStands` already guards the merge: a new commit after the automatic accept sends the pipeline back
through review, as it does for a person's accept.

### Telling the person

- A new notify event `factory.delivery_accepted` in the `catalogue`: "Gaffer accepted <pipeline>: 7 of 7 criteria
  passed, sent back once (criterion 3)." It links to the delivery review, which stays readable after the accept.
- The review page shows the automatic decision in its history: who (Gaffer), the rounds, and each criterion's evidence.
- When it stops for the person, the review's banner says why: "Criterion 3 still needs work after two rounds" or
  "Criterion 5 could not be checked".

### The person keeps

- **Send back** after an automatic accept, while the pipeline has not merged (today's send-back, allowed from
  `delivery_accepted`).
- Accepting by hand when Gaffer stopped. The **Accept** button is disabled while any criterion has no evidence, with
  the reason shown; the person adds a note first.

## Non-goals

- A per-pipeline switch back to "I accept every delivery myself". Can be added later as a crew setting.
- Changing the merge gate. Accepting is still not approving a merge.
- Verify for pipelines without criteria.

## Anti-goals

- The verify agent must not change the work. Its prompt forbids it, and a verify stage whose session leaves the head at
  a different commit records nothing and stops for the person.
- A verdict is never taken from the agent's own claim about a GitHub check. Checks are read from GitHub.

## Pieces

1. `verify` stage kind, placement, prompt, order rule. `internal/skillbuddy`, `internal/gaffer/outcome_runs.go`,
   `pathways.go`.
2. `record_verdict` worker tool and `recordEvidence`. `internal/gaffer/worker_tools.go`, `outcome_delivery.go`.
3. Auto accept / send back / stop in `advancePipeline`, `VerifyRounds` on the pipeline.
4. `GafferCrew.VerifySkills` and the settings page; the pathway editor shows `verify` in the palette.
5. Notify event, review page history and banner, disabled Accept.

Each piece is its own pull request; 1 to 3 together give the behaviour, 4 and 5 the choices and the telling.
