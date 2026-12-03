## DELIVERY-VERIFY-7: accepting deliveries yourself (2026-12-03)

Why. The design left "I accept every delivery myself" for later, as a crew setting. The person chose that only the
acceptance becomes theirs: Gaffer's automatic send-backs stay.

What changed.

- `store.GafferCrew.AcceptDeliveriesMyself` (JSON `acceptDeliveriesMyself`, omitted when false), taken by the crew PUT.
- `verifyDecides` reads the crew: with it set, the accept case is skipped and the pipeline waits in delivery review
  with "Every criterion passed in the verify stage. Your Factory crew says you accept deliveries yourself." Send-backs
  are unchanged. A person with no saved crew reads as an empty crew, so nothing changes for them.
- Crew settings (`GafferCrewSettings.svelte`): a **Gaffer accepts / I accept** choice under **Deliveries that pass the
  verify stage**, sent only when on, as `verifySkills` is.
- Docs: `factory.md` (crew and Gaffer's decision list), `gaffer-ai.md` (crew). Also rewraps the decision-list bullet
  DELIVERY-VERIFY-6's review follow-up left long.

Tests. Fourth case in `TestGafferAcceptsADeliveryEveryCriterionOfWhichPassed`; the opt-out set in
`TestTheVerifyStageSendsWorkBackTwiceThenStopsForThePerson`, which still sends back twice; the choice and its save in
`web/tests/gaffer-settings.e2e.mjs`.

Review follow-up. **Save as my crew** in the outcome dialog (`rememberCrew` in `GafferOutcome.svelte`) sent only what
the dialog shows, and the crew PUT replaces the whole crew, so it turned **I accept** off and dropped the verify skills
(the latter already on main since DELIVERY-VERIFY-5). It now carries both from the saved crew; the Cline saved-crew
scenario in `web/tests/gaffer-outcome.e2e.mjs` checks it, and fails without the fix.

Not done. No per-pipeline or per-outcome switch: the crew is per person, as the design proposed.
