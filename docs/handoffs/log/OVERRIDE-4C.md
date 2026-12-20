## OVERRIDE-4C: The person overrides a project's delivery policy with a recorded reason (20 December 2026)

Stage 4C, slice 4C-2b, in [the roadmap](../../roadmap.md) and [stage-4.md](../stage-4.md). It follows DELIVERY-POLICY-4C,
which stored the policy per project.

- `store.DeliveryPolicy.AllowOverride` (off by default; the policy column is unchanged). `GafferDeliveryDecision.Override`
  records the reason and what it overrode: the failing check names, the open thread count and whether changes were
  requested.
- `policyFor` (`internal/gaffer/outcome_delivery.go`) replaces `deliveryAgainst` with `policyFacts`, which the merge gate,
  every acceptance and Gaffer's verify share. A pull request on another commit is never overridable, nor is a project
  whose policy cannot be read (DELIVERY-POLICY-4C's review fix holds it for the person; an override would need the
  project's permission, which nothing then gives). A named check waited for with no pull request yet stays a wait.
- The person's decisions for this slice (20 December 2026): an override covers only what it named, so a check that fails
  later, more threads, or a change request it did not see still hold the merge; and it stops counting if the project
  stops allowing overrides (`acceptedStillStands`). Only the person overrides: the MCP tool builds its decision input
  field by field and never passes one, and Gaffer's verify never does.
- `DecideDelivery` takes `override` (the reason, up to 2,000 bytes of plain text). Without it, or where the project does
  not allow it, the refusal stays `delivery_policy` and says which. The decision's audit row carries the override.
- The review read returns `policyAgainst` and `canOverride`. The card says what holds the delivery back, keeps Accept
  disabled with the reason when it cannot be overridden, and otherwise asks for the reason in the confirmation
  (**Override and accept** stays disabled until one is typed). The decision list shows the reason; Activity says
  "accepted over the project's delivery policy". The project editor has the tick.

Tests: `TestAPersonOverridesTheDeliveryPolicyOnlyWhereTheProjectAllowsIt` (not allowed, another commit, allowed and
limited to what it named, no longer allowed) fails without the change, and `TestADeliveryIsHeldWhenItsProjectsPolicyCannotBeRead` now also
refuses an override there. `delivery.test.mjs`, `events.test.mjs`,
`deliveryPolicy.test.mjs` and section 12 of `factory-delivery.e2e.mjs` (1440 px light, 390 px dark) cover the web.

**Review fix (Codex on #1272):** an override recorded what the policy held against the delivery when it was confirmed,
read afresh from GitHub, so a check failing or a change request arriving after the person looked was excused unseen.
`DeliveryDecisionInput.Overriding` now carries the card's `policyAgainst`, and the override is refused with
`delivery_policy_changed` (409; the card reads the review again and keeps the reason typed) while the policy holds
anything not in it. The "changed since the person looked" case of the override test fails without it.

**Not done:** overriding over MCP, on purpose. No microVM code changed.
