## DELIVERY-VERIFY-4: Gaffer accepts or sends back a delivery on its verify stage's evidence (2026-12-03)

Why. Piece 3 of `docs/superpowers/specs/2026-12-03-automatic-delivery-verify-design.md`. The owner chose that Gaffer
accepts a delivery whose criteria all passed with green checks, sends back what needs work twice, and otherwise stops
for the person. This reverses the old rule that a delivery is never Gaffer's to accept; the comment at the top of
`internal/gaffer/outcome_delivery.go` says what holds now.

What changed.

- `internal/gaffer/outcome_verify.go`: `verifyDecides` runs when `advancePipeline` puts a pipeline into delivery
  review straight from a done verify stage (`review` in `advancePipeline`). It reads the head with GitHub, builds the
  review view and:
  - accepts (a `GafferDeliveryDecision` by "Gaffer", `By` 0, `DeliveryAccepted`, state `advancing`) when nothing
    needs work or is unverified and checks are green or there is no pull request;
  - sends back through `sendPipelineBack` with a `check` and `record` (decision `send_back`, `VerifyRounds++`) to
    the review's default stage, with `sentBackFrom("the verify stage", …)`, while `VerifyRounds < 2`;
  - otherwise leaves it in review and sets a note saying why.
  Every write checks the review and criteria revisions it read, so a person's decision taken first stands; a stopped
  or archived outcome is left alone. Decisions are audited as `gaffer-delivery-accepted` / `-sent-back` with
  `by: gaffer`.
- `store.GafferOutcomeSession.VerifyRounds` (new, kept across later send-backs: a person's send-back does not reset it).
- `sentBackWords` is `sentBackFrom` with the person's review as the source.
- `docs/factory.md` (Delivery review) and the audit table in `docs/gaffer-ai.md` say so.

Tests. `TestGafferAcceptsADeliveryEveryCriterionOfWhichPassed` (accepted, merge still waits; not accepted with a red
check), `TestTheVerifyStageSendsWorkBackTwiceThenStopsForThePerson` (two rounds, the rework prompt, then the note), and
the unchecked case in `TestAVerifyStagesVerdictsAreRecordedAsEvidence`.

Not done. Pieces 4 and 5 (skill defaults; notification, review banner, disabled Accept). The decision runs only on
arrival from verify: a controller restart between arriving and deciding leaves the delivery to the person. A verify
agent that commits is not detected. Checks still running read as not green, so the person decides rather than
Gaffer waiting for them.
