## MERGE-GATE-4A: The pull request is checked on GitHub just before an accepted delivery merges (20 December 2026)

Stage 4A, second slice, in [the roadmap](../../roadmap.md). Before a merge stage started, the controller checked that the
accepted commit and criteria still stood, reading only the folder on the machine. A pull request that had moved to another
commit on GitHub, gained a failing check, an open review thread or a reviewer asking for changes after the delivery was accepted
still had its merge session started.

`acceptedStillStands` (`internal/gaffer/outcome_delivery.go`) now reads with GitHub and, through `mergeGateHolds`, also requires
the pull request to be at the accepted commit, no check failing on it, no review thread open and no changes requested. When one
holds it back, or GitHub cannot be asked about it, the delivery goes back to review with that reason, the acceptance and merge
approval are cleared, and no merge session starts, as a changed commit already did. Checks still running do not hold it back:
the merge session waits for them. What an older machine does not report (the pull request's head, threads, reviews) is not held
against it. When the counts of reviews could not be read, the pull request's own review decision (`CHANGES_REQUESTED`) still holds it
back (review finding on the pull request). Pipelines without criteria are unchanged: nothing asks their machine.

Test: `TestThePullRequestIsCheckedOnGitHubJustBeforeTheMerge` in `outcome_delivery_test.go`, one case for each reason and one
with nothing against it that merges. Every held-back case fails without the change.

**Checked:** `go vet ./internal/gaffer`; `go test -race` on the gaffer merge, delivery, retry, verify, disconnect, orphan and
manage tests, and the api tests matching Merge, Delivery and Retry.

**Not done:** no real machine or GitHub. The required checks and permitted overrides of a project policy are 4C. No microVM code
changed.
