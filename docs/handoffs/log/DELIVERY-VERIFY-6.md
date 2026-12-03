## DELIVERY-VERIFY-6: telling the person, and no accept without evidence (2026-12-03)

Why. Piece 5, the last, of `docs/superpowers/specs/2026-12-03-automatic-delivery-verify-design.md`.

What changed.

- Notification kind `factory_delivery_accepted` (group Factory, on by default with email, like other people kinds)
  and mail template `delivery_accepted` (`mail.Data` gains `Pipeline` and `Detail`). The API emits it from Gaffer's
  audit hook on `gaffer-delivery-accepted` (`internal/api/gaffer_delivery_notify.go`), keyed on outcome, pipeline and
  commit. The audit's detail now also carries `title`, `criteria` and `rounds`. The spec's `factory.delivery_accepted`
  became `factory_delivery_accepted` to match the catalogue's keys.
- `DecideDelivery` refuses `accept` while any criterion has no non-historical evidence ("Add evidence for criterion 2
  before accepting…"), after the commit and status checks, so conflicts still come first. The verify stage records
  evidence on every criterion, so this bites only when nothing ran or the commit moved. MCP's
  `reet_decide_delivery` description says so; MCP cannot add evidence.
- Review card (`DeliveryReview.svelte`, helpers in `factory/delivery.ts`): `acceptBlocker` keeps **Accept delivery**
  off with the reason as its description; `verifyStopped` shows the note Gaffer leaves when it stops after the verify
  stage as **Gaffer left this decision to you**; a delivery Gaffer accepted says so when closed (`byGaffer`). The
  history already showed **Accepted … by Gaffer** with its notes.
- Gaffer tests that accept now add evidence first (`evidenced` helper in `outcome_delivery_test.go`).

Tests. `TestGafferAcceptingADeliveryTellsThePersonOnce` (API); the refusal in
`TestAPipelineWithCriteriaWaitsForItsDeliveryReviewAndTheMergeStaysSeparate`; `delivery.test.mjs`; scenario 8d in
`web/tests/factory-delivery.e2e.mjs`.

Not done. No notification when Gaffer stops for the person: the pipeline already waits on Home and in the bell. Send
back after Gaffer's accept is the plain **Send back** from Ready to merge, as for a person's accept. `verifyStopped`
matches the note's words, as `changedAfterAccept` does.

Review follow-up. Two gaps let Gaffer accept on too little, both fixed with a test that fails without the fix:
- `handOverStage` now takes the criteria the verify review was given (`chatJob.verify`) and records verdicts only when
  the pipeline's criteria are still exactly those; before, numbered verdicts were mapped onto criteria edited during
  the review and stamped with the new revision (`TestVerdictsOnCriteriaEditedDuringTheReviewAreNotKept`).
- `deliveryHead.githubUnread` marks `github_unavailable` from a GitHub remote. `verifyDecides` treats it as not green
  and leaves the delivery to the person, saying GitHub could not be asked; before, a missing pull request read as
  green whatever the reason (third case in `TestGafferAcceptsADeliveryEveryCriterionOfWhichPassed`).
