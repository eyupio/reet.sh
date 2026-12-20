## INDEPENDENT-VERIFY-4C: Gaffer accepts only a verify on another agent or model (20 December 2026)

Stage 4C, slice 4C-1a, in [the roadmap](../../roadmap.md) and [stage-4.md](../stage-4.md). The person chose the delivery policy
defaults, among them review independence: the agent that did the work does not accept it. The person, and an MCP connection
allowed to decide deliveries, decide as before. Gaffer accepts a delivery only after its verify stage passes. Until now that
verify ran on the crew's standard tier, the same worker as the code stage, so Gaffer was accepting work checked by the agent
that did it.

- `verifiedIndependently` (`internal/gaffer/outcome_verify.go`) is true when the latest verify stage ran on another agent, or
  another model of the same agent, than every earlier stage that worked on the delivery. "Ran on" is what the session was read
  back to be running, else what was chosen. A model changed in the session's own chat after launch was only on the session, so
  `handOverStage` now keeps what the session is confirmed to be on with the stage as it closes (`keepConfirmedChoice`,
  `outcome_usage.go`, shared with the page's live read); otherwise a verify switched to the work's model would pass as independent. Plan and design stages wrote none of the delivery and are not compared. An agent
  or a model that is not known is not independent. Gaffer's acceptance needs it. Without it, the delivery waits in delivery
  review with "Every criterion passed in the verify stage, but it ran on the same agent and model as the work, so it is not an
  independent review…".
- `DefaultStageTier("verify")` is now heavy (`outcome_runs.go`, and `STAGES` in `web/src/lib/gafferOutcome.ts`), so a crew
  whose heavy and standard workers differ gets an independent verify by default. Where they are the same, or there is no crew
  and every stage runs on the outcome's agent, the acceptance is the person's. The crew settings hint says so.

Tests: `TestGafferDoesNotAcceptAVerifyOnTheAgentThatDidTheWork`, an end-to-end run with verify on the code stage's model, fails
without the change (Gaffer accepts). `TestVerifiedIndependentlyComparesTheAgentAndModelOfTheWork` is the table test. `TestAStageKeepsALaterChangeOfModelWhenItCloses`
fails without the handover change.
`TestGafferAcceptsADeliveryEveryCriterionOfWhichPassed` now gives verify another model (`verifyInput`). The default tier
expectations are updated in `TestEachStageKindHasADefaultTier`, `TestAPipelineWithCriteriaGetsOneVerifyStageBeforeItsMerge`
and `gafferOutcome.test.mjs`.

`TestMCPCrewReachesTheVerifyStage` and `TestMCPVerifyStageKeepsTheSavedCrewWithNoCrewLine` now expect the heavy tier, and
`TestStartMatrixDelivery` records one new difference. With the crew switch on, MCP gives the verify stage the work order's
heavy suggestion. New Factory outcome applies a work order's suggestion in the browser to the stages it shows, and leaves the
verify stage, which the server adds, on the outcome's agent. That verify is the code stage's worker, so Gaffer leaves its
acceptance to the person.

**Not done:** the policy is not stored or editable yet (4C-2): every project has the defaults. New Factory outcome does not yet
carry a work order's crew to the verify stage (above). A verify stage a pathway or a
plan puts on the same worker as the code is not changed; only Gaffer's acceptance of it is held back. No real agents. No
microVM code changed.
