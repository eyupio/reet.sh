## MERGED-ONCE-4A: A merge GitHub already has is not made again (20 December 2026)

Stage 4A, first slice, in [the roadmap](../../roadmap.md). A merge stage's session could merge the pull request and then end
before it handed over. Tried again and approved again, the controller started a second merge session for work GitHub had
already merged.

Before a merge stage that already ran a session is started again, the controller now reads the pull request from the machine
with GitHub. When GitHub says it is merged at the commit the folder is at now, the stage is recorded done (closed by the
controller, with the pull request's address) and no session starts. A pull request merged at an earlier commit does not count,
so work sent back after a merge is still merged. When GitHub merged a commit the person had not accepted (the merge session
pushed one more, then merged), the delivery goes back to review with that reason instead of being called accepted; accepted
at the merged commit, the pipeline finishes with no merge session (review finding on the pull request). A first merge asks GitHub nothing, as before. When GitHub cannot be read, or
the machine does not report the pull request's head (an older machine), the merge session starts as it did.

The change is in `runOutcomeSession` (`internal/gaffer/outcome_runs.go`) and `mergedPull` (`outcome_delivery.go`). Tests:
`TestAMergeGitHubAlreadyHasIsNotStartedAgain` (fails without the change: a second merge session starts) and
`TestAPullRequestMergedAtAnEarlierCommitDoesNotStopTheMerge` in `outcome_gate_test.go`; `TestAMergeOfACommitNobodyAcceptedGoesBackForReview`
in `outcome_delivery_test.go` (fails without that part: the pipeline is marked done on an acceptance of another commit).

**Checked:** `go vet ./internal/gaffer`; `go test -race` on the gaffer merge, delivery, retry, verify, disconnect, orphan and
manage tests, and the api tests matching Merge, Delivery and Retry.

**Not done:** no real machine or GitHub. A merge stage that never ran a session but whose pull request someone merged by hand
still starts a session, which finds it merged. No microVM code changed.
