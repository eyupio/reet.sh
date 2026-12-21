## MERGE-CHECKS-NO-CRITERIA-4C: a pipeline without criteria waits for its required checks at the merge (21 December 2026)

Follow-up to DELIVERY-POLICY-4C (#1270), the gap stage-4.md recorded as "the project's delivery policy holds only
pipelines with acceptance criteria". The person chose it on 21 December 2026, while the checkpoint C trial waits, and
chose its two rules:

- **What holds:** the project's required checks only (its named checks, or every check when it names none). Review
  threads and a change request stay the merge stage's instruction to weigh, as before.
- **On a failing check:** the pipeline goes back to the person at Ready to merge, with the check named and the merge
  approval taken back. Nothing is sent back to the work and no delivery decision is recorded, since there was no
  acceptance.

`requiredChecksHold` (`internal/gaffer/outcome_delivery.go`) is the gate for a pipeline with no criteria, called from
`acceptedStillStands` on every path into the merge stage (after an approval, or for a pipeline that merges by itself).
It reads the folder's commit and pull request from the machine as the delivery gate does, and runs `policyFor` with
threads and change requests set aside:

- A check still running, or one the project names that the open pull request has not reported, makes the merge wait
  with the approval standing: "Ready to merge. Waiting for the check “test” to finish on commit …", read again each
  follow interval, as an accepted delivery waits.
- A failing check, or what `policyFor` holds against any delivery (a policy that cannot be read, a pull request GitHub
  could not be asked about, an open one at another commit), puts it at `ready_to_merge` with "Merge held. …", the
  approval withdrawn (`outcome_runs.go`). A pipeline that merges by itself then waits for the person too.
- A folder the machine cannot read now, or one whose commit an older machine does not report, makes the merge wait with
  that reason; it never merges on checks it could not read.
- Not held, as before: a pipeline with no folder yet, a folder that is not a Git repository, a repository with no
  GitHub remote, and one with no open pull request (none yet, or one merged or closed earlier). This differs from a
  pipeline with criteria, whose merge waits for the named checks when there is no pull request: here there are no checks
  of this work to read, nothing would end that wait, and the merge stage is told to merge only once every check passes.
  `TestAPullRequestMergedAtAnEarlierCommitDoesNotStopTheMerge` caught this in the first version of the change.
- The Factory's waiting list (`waitingDecisions`, `web/src/lib/gafferOutcome.ts`) shows the "Merge held." note in
  place of the fixed "Ready to merge" words, so the failing check is named there too.

Tests: `TestTheMergeGateHoldsAPipelineWithoutCriteriaOnItsRequiredChecks` (a check failing, the same when it merges by
itself, a check running, a named check not reported, a failing check the project does not name, threads and a change
request open, an open pull request at another commit, no pull request yet with a named check). The four holding
cases that existed then (failing, failing by itself, running, named and not reported) failed before the change: the merge session started ("The merge stage is under
way"). The waiting-list assertion in `gafferOutcome.test.mjs` failed before its one-line change.

`TestAPipelineWithoutCriteriaNeverStopsForADeliveryReview` asserted that such a pipeline's machine is never asked,
merge included; that is the behaviour this slice changes, so it now expects exactly one read, by the merge gate, and
still none before the merge (no delivery review, no criteria fields).

**Not done:** the 40-check cap (a required check past the machine's first 40 reads as not reported, so the merge
waits), and the MCP tools for "check the machine" and "stop the worker", stay unscheduled. No microVM code changed.
