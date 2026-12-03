## DELIVERY-WHO-DECIDES-1: Gaffer decides a delivery only when the outcome says Gaffer decides (3 December 2026)

Why. While testing the Factory over MCP, an outcome set to **You decide** (`decisions_by: you`) still had its delivery
accepted by Gaffer, with no way to turn that off. `verifyDecides` ran on every pipeline arriving from a verify stage and
never read the outcome's setting, so the settings line said "You decide" while Gaffer decided. You chose to make the
delivery decision follow the setting.

What changed.

- `verifyDecides` (`internal/gaffer/outcome_verify.go`) returns early on an outcome whose `Automation` is off. It reads
  nothing from the machine and records no decision; it sets the pipeline's note to "Delivery review. The verify stage has
  finished, but this outcome is set to You decide, so the delivery waits for you. Nothing merges until you accept it." The
  review card shows that note under "Gaffer left this decision to you".
- The note-setting code the other "left to you" cases used is now one closure (`leave`), shared with the new case.
- The **Gaffer decides** hints (Factory card and outcome dialog) and `docs/factory.md` say that Gaffer also decides a
  delivery on its verify stage's evidence, and that on You decide it does not.

Behaviour change. New outcomes start on You decide (the saved default is Ask me), including every outcome started over
MCP, so a verified delivery now waits for the person unless the outcome is switched to Gaffer decides. Before, it was
accepted, or sent back at most twice, without being asked.

Checked.

- `TestGafferTakesNoDeliveryDecisionWhenYouDecide` failed before the change (Gaffer accepted: `ready_to_merge`, one
  `accept` decision) and passes after it.
- Two existing tests that expected Gaffer to decide (`verifyInput` and the verify-evidence test) now give the outcome
  Gaffer's decisions. `go test ./internal/gaffer` passes.

Not checked.

- Not seen on dev.reet.sh. `gaffer-outcome.e2e.mjs` (the Gaffer decides hint) and `factory-delivery.e2e.mjs` pass against a
  built UI, but both use a mocked API, and the hint's new sentence was not looked at in light, dark or at 390 px.
- An outcome already sitting in delivery review when the setting is switched to Gaffer decides is not decided then; it
  waits for the person. Only a pipeline arriving from its verify stage is decided.
- Outcomes that were running before this change and are on You decide will, from now on, stop at their next delivery.

Left for later. A separate switch for delivery decisions, if some people want verify decisions without Gaffer taking stage
stops.
