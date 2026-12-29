## DELIVERY-LOG-ORDER-6: an acceptance is logged before what follows it, and the next session's handoff (29 December 2026)

The binary release of `b828de08` (#1454) stopped on `TestEveryFigureOfADeliveryIsTracedToItsEvents`: the log held
`gaffer-pipeline-done` before `gaffer-delivery-accepted`. The cause is older than #1454: under load the test also failed
at `cea62793`, 1 run in 40.

- `DecideDelivery` woke the controller and returned, and only then did its caller log the decision, so a quick pipeline
  logged its next step first. The caller now passes `Log`, which for an acceptance runs between the write and anything
  that follows. `Service.accepting` is held from the acceptance's write until it is logged, and `auditPipeline` takes it,
  so the controller cannot log a later step first even when it moves the pipeline at once. The page, MCP and Gaffer's own
  acceptance all go through it. A decision whose read-back failed is now logged too; it was not before.
- From #1454: on an outcome set to You decide, a delivery from a verify stage was marked as Gaffer's for a moment. A
  person who decided in that moment had no wait in the figures. It is now theirs from its arrival (`youDecideNote`).
- `TestAnAcceptanceIsLoggedBeforeWhatFollowsIt` fails without the lock. The You decide case is asserted on arrival, but
  the moment was too short for that test to fail reliably without the change.

[docs/handoffs/next-slice.md](../next-slice.md) is the live handoff: the state of main, the owner's settled choices, and
the candidates for the next slice, each checked against the code at `b828de08`.

**Not done:** a delivery sent back is still logged after its old session is ended, which can take up to 30 seconds, so the
stage started again can be logged first; its figures come out the same. A merge approval, a retry and a stage moved on are
logged after the controller is woken; that order has not been seen to break. No microVM code changed.
