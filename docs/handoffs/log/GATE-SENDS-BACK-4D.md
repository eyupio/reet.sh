## GATE-SENDS-BACK-4D: A failed merge gate tells the worker (20 December 2026)

Stage 4D, slice 4D-2, in [the roadmap](../../roadmap.md) and [stage-4.md](../stage-4.md). It follows SEND-BACK-LIMIT-4D.

- `acceptedStillStands` (`internal/gaffer/outcome_delivery.go`) also returns `feedback`: what the project's policy holds
  against the merge when all of it is the worker's to put right on the accepted commit (failing required checks, open
  threads, a change request, less what an override named). A changed commit, reworded criteria, GitHub unreadable or a
  pull request at another commit give none and go to the person as before, and so does a project whose policy cannot
  be read (DELIVERY-POLICY-4C holds that delivery for the person).
- `gateSendsBack` sends the pipeline back to its work stage (the delivery view's `DefaultStage`, code where there is one)
  through the existing `sendPipelineBack`, by `gate`, so it is counted and logged, and records a `send_back` decision by
  **Merge gate** with what was found. Its check is that the pipeline is still the accepted delivery waiting at its merge
  with no session started; `sendPipelineBack` now lets the gate send back a pipeline the controller holds.
- The worker is told "Sent back from the merge gate of commit …" with every piece named. The acceptance and the merge
  approval are withdrawn, as for any send-back, so the delivery is reviewed and approved again.
- Past the limit the delivery goes to the person's review, its note adding the send-backs tried. No CI watcher was added:
  the gate is read where it was, just before the merge starts.

Tests: `TestThePullRequestIsCheckedOnGitHubJustBeforeTheMerge` (six cases now sent back, two still to the person),
`TestTheMergeGateLeavesThePersonThePipelineAtTheSendBackLimit`, the override test and the ship gate fixture
(`TestADeliveryThroughEveryFailureOfTheShipGateMergesOnce`) each fail with the gate's send-back disabled.

**Review fix (Codex on #1275):** the gate's check reads only the pipeline, and stopping an outcome changes only the
outcome, so a stop between the gate's read and its write was undone: the send-back set the outcome starting again.
`sendPipelineBack` now refuses a send-back by the gate unless the outcome is still running; the delivery is then held for
the person, and nothing starts. `TestTheMergeGateDoesNotRestartAStoppedOutcome` fails without it.

**A test from 4D-1 fixed here:** `TestASendBackReplayedAtTheLimitIsTheRecordedDecision` (merged in #1273) set the
pipeline's send-backs with the revision it had just read, and failed in CI's gaffer-2 shard when the controller wrote
first ("That outcome changed"). It now writes through `outcomeStep`, which reads again after a write in between, as the
controller does; the stop in `TestTheMergeGateDoesNotRestartAStoppedOutcome` reads again the same way. Both passed ten
runs under `-race`.

**Not done:** 4D-3. No microVM code changed.
