## GAFFER-DELIVERY-TEST-RACE-1: the acceptance test waits for the state Gaffer's decision leads to (5 December 2026)

Why. The `image` workflow on `main` failed on the merge of the list-install pull request in `go (gaffer-1)`:
`TestGafferAcceptsADeliveryEveryCriterionOfWhichPassed` stopped at `delivery_review` with no deliveries. That pull
request touched nothing in `internal/gaffer`, and the same shard passed on its own run (about 17 minutes, against 46 on
`main`, where `go (api-2)` also ran into its 50 minute limit), so the runner was slow, not the code wrong.

Cause. The pipeline reaches `delivery_review` first and Gaffer's verify decision (`outcome_verify.go`) is recorded a moment
later, which moves it on to `ready_to_merge`. The test waited for `ready_to_merge` or `delivery_review`, so on a slow
machine it could read the state in between and fail its own check that the delivery was accepted.

What changed. One line of test: the wait in that test is for `ready_to_merge` only. No production code changed. The
neighbouring tests that wait for either state need no change: one reads the result with a second wait, and the others
only match a `delivery_review` whose note says why Gaffer left the decision.

Checked.

- Reproduced: with a 400 ms pause put in front of the decision in `outcome_verify.go` (not kept), the old test failed with
  the same message as CI. The same pause with the new wait passed.
- The delivery tests and `go vet ./internal/gaffer` pass without the pause.
- Eight busy loops on a 4-CPU box and 60 runs of the old test did not fail it, so the load alone did not reproduce it;
  the pause is what shows the window.

Not checked / left.

- Whether `go (api-2)` hitting its 50 minute limit on `main` was the same slow runner or a slow test: not looked into.
- The `image` run on `main` for the next commit was still in progress when this was written.
