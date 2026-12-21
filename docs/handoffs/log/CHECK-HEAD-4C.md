## CHECK-HEAD-4C: a pull request without a head commit makes the merge wait (21 December 2026)

A follow-up to CHECK-CAP-4C (#1294), chosen by the person on 21 December 2026 after its independent review. `policyFor`
(`internal/gaffer/outcome_delivery.go`) reads a pull request's checks only when GitHub's head commit (`HeadOID`) is
the work's (`atHead`). One with no head commit was held for nothing: its checks were not read and nothing else waited
for them, so the merge could start on checks nobody read.

- `policyFacts.headUnknown` marks a pull request with no `HeadOID`. The merge gate of a pipeline with
  criteria (`mergeGateHolds`) and of one without (`requiredChecksHold`) then wait, with the approval standing and the
  note "Ready to merge. Waiting for GitHub to say which commit the pull request is at, so its checks can be read.",
  read again each follow interval, as for a check still running. Acceptance is not refused by it, as a running check
  does not refuse it; the merge then waits.
- No machine is known to reach it. `HeadOID` and the folder's commit (`InspectResult.Head`) came in the same change
  (#1240); a machine too old to report one does not report the other, and every gate already waits for the folder's
  commit ("Update reet on that machine"). A current machine leaves `HeadOID` empty only when `gh` answers an open
  pull request without a valid `headRefOid`. So this is a guard, and no changelog fragment: nobody running reet would
  notice it.
- `policyFor`'s comment now says so: what an older machine does not report is still not held against it, but a pull
  request without a head commit is.

Tests: `TestAPullRequestWithoutAHeadCommitMakesTheMergeWait` (`internal/gaffer/outcome_check_cap_test.go`): the
criteria gate waits on a pull request with no head commit and a failing check, and a pipeline without criteria waits at
its merge with the approval standing and no merge session started. Each half fails without the change (the gate holds,
and the merge stage starts). The gate groups of `internal/gaffer` pass under `-race`, with
`TestAPipelineWithoutCriteriaNeverStopsForADeliveryReview` and
`TestAPullRequestMergedAtAnEarlierCommitDoesNotStopTheMerge`.

**Not done:** A merged pull request without a head commit is not found by `mergedPull` (it needs `atHead`), so such a
merge would wait rather than be recorded; that is the failing-closed side, and as unreachable. No microVM code changed.
