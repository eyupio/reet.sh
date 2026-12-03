## DELIVERY-VERIFY-2: A verify stage for pipelines with acceptance criteria (2026-12-03)

Why. Piece 1 of `docs/superpowers/specs/2026-12-03-automatic-delivery-verify-design.md`: a separate agent checks each
criterion before the delivery review, instead of the review arriving with nothing checked.

What changed.

- `verify` is a stage kind (`skillbuddy.StageVerify`), between babysit and merge in `skillbuddy.Stages`, default tier
  standard, with its own `stageWork` (check each criterion by number, change nothing) and `stageDeliverable`.
- `withVerifyStage` (`internal/gaffer/outcome_runs.go`), called from `outcomePieces`, adds it to a pipeline approved
  with criteria, before a closing merge, unless the plan or pathway already has one. A pipeline whose only stage is
  the merge gets none and is refused for its criteria as before.
- `hasWorkStage` no longer counts verify, and the delivery review never offers it as a send-back target or default.
- `validPathwayOrder` and the web `orderBreak` refuse a built-in work stage after verify. The web stage lists
  (`STAGES`, skill pickers) and the skill recommender know the kind.
- Tests that counted stages or launches of the criteria fixture moved by one; a template saved from it keeps verify.

Tests. `TestAPipelineWithCriteriaGetsOneVerifyStageBeforeItsMerge` (placement, order rule, the prompt, send-back
offers) and web `pathways.test.mjs` cases. `go test ./...` and `npm test`, `npm run check` in `web/`.

Not done. Pieces 2 to 5: verdicts are only in the stage's handover, not recorded as evidence; nothing accepts or sends
back by itself. Criteria added after a pipeline started do not add a verify stage, and a verify stage whose
pipeline's criteria were all removed still runs with nothing to check. The planner's tool schemas do not offer
verify: it is added, not proposed.
