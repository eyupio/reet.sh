## WORK-ORDER-STAGE-AGENTS-1: a work order names the agent, model and effort of a stage (10 December 2026)

Why. An outside agent could only suggest a crew per tier; it could not say who runs one stage or at what effort, and an
agent whose levels are per model (OpenCode) had no effort word to write.

What changed.

- `internal/gaffer/workorder.go`: `### Stage: <stage>` sections (`woStage`) and `agent:`, `model:`, `effort:` lines
  under a part, read by `workOrderStageAgent` into `OutcomeStageInput` `Tool`, `Model` and `Effort`, which the start
  already honours. A part's own lines win over its stage's. Refused: no `agent:`, an agent reet cannot run, a stage the
  pipeline lacks, a stage twice, an empty section, other text, effort `default`, and any of it on a pathway.
- Effort is a plain word, not checked against a list here; the start and `effortNotReported` already move an unoffered
  level to the nearest lower one.
- `web/src/lib/gafferOutcome.ts`: `planRatings` carries a stage's or part's `tool`, `model` and `effort` into the plan's
  `workers` and part `worker`, so a pasted order keeps them through the plan review (found by the PR review).
- `internal/api/builtin_skills/factory-contract/work-order.md` documents it.

Not done. `reet_check_work_order`'s plan does not yet list the agents; the Factory page shows them once started.
`internal/gaffer` work order tests pass; the rest of the Go suite was not run.
