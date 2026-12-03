## DELIVERY-VERIFY-3: A verify stage's verdicts are recorded as delivery evidence (2026-12-03)

Why. Piece 2 of `docs/superpowers/specs/2026-12-03-automatic-delivery-verify-design.md`: the verify stage's
findings reach the delivery review as evidence, so it no longer opens with every criterion unverified and empty.

What changed.

- `internal/gaffer/worker_tools.go`: a verify stage's review is offered `verifyHandOverTool`, `hand_over` with
  `verdicts [{criterion, verdict, note}]`, and its system prompt lists the numbered criteria and says to report the
  worker's verdicts as given. `handOverVerdicts` keeps one valid verdict per criterion and drops the rest without
  failing the handover. `goalQuestion` accepts the field.
- `chatJob.verify` (criteria, from `verifyCriteria`) and `chatJob.verdicts` carry them to `handOverStage`, which
  `stageHandedOver` now calls with nil. `followedStage` is shared by `pipelineStage` and `verifyCriteria`.
- `verifyEvidence` reads the head before the write and makes one note per criterion (`ByName: "Gaffer verify"`,
  unreported ones `unverified`); none while the head cannot be read. The handover's write keeps them only when the
  criteria revision is unchanged. `addEvidence` is shared with `AddDeliveryEvidence`.
- The review page labels an `unverified` verdict **Could not check**.
- The design now says verdicts ride on `hand_over` rather than a `record_verdict` tool, and why.
- Fixed `TestMCPStartsAWorkOrder`, which piece 1 broke: a work order with criteria now has a verify stage.

Tests. `TestVerifyVerdictsAreReadOnePerCriterion`, `TestAVerifyStagesVerdictsAreRecordedAsEvidence` (a fake model
hands every stage over; only the verify review gets criteria and verdicts; the review shows passed and not reported).

Not done. Pieces 3 to 5. A verify agent that commits anyway is not detected yet. GitHub checks are not attached as
evidence by the verify stage.
