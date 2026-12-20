## MERGE-GATE-NAMES-4C: The merge gate names everything and waits for running checks (20 December 2026)

Stage 4C, slice 4C-1b, in [the roadmap](../../roadmap.md) and [stage-4.md](../stage-4.md). The person chose "every check
reported on the pull request's head passes" as the default required checks. The gate just before a merge (MERGE-GATE-4A,
`mergeGateHolds` in `internal/gaffer/outcome_delivery.go`) stopped at the first thing against the merge. It also let a check
still running through: only a failure held the merge back.

- Every failing check (sorted, "the checks “lint” and “test” fail on the commit you accepted"), the number of open review threads
  and a change request are named together in one note. The delivery goes back to review, as before, with the acceptance and the
  merge approval undone.
- With nothing else against it, a check still running makes the merge wait: the note reads "Ready to merge. Waiting for the
  check “lint” to finish on the commit you accepted.", the acceptance and approval stand, no merge session starts, and the gate
  is asked again every `outcomeFollowEvery`. Meanwhile `runOutcome` passes over that pipeline (`mergeHolds`), so the outcome's
  other pipelines start and hand over as usual; it sleeps only when every pipeline that could move is waiting. When the check passes the merge goes ahead. When it fails, the delivery goes back
  to review with the reason. A skipped or neutral check counts as passed.
- A pull request at another commit, or one GitHub could not be asked about, goes back to review on that reason alone, as before.

Tests: `TestThePullRequestIsCheckedOnGitHubJustBeforeTheMerge` gains "a check still running" (waits with the acceptance kept, starts
nothing, then merges once the check passes), "everything against it" (two failing checks, two open threads and a change request,
all named) and "a check running and a thread open" (back to review). Both new cases fail without the change. The base fixture's
second check is now passed, since a running check holds the merge by design.
`TestAMergeWaitingForAChecksLetsTheOtherPipelinesMoveOn` hands over another pipeline's stage while a merge waits, and fails
without `mergeHolds` (Codex's finding on the pull request).

**Not done:** the same policy at acceptance (4C-1c), and storing and editing it per project (4C-2). A check that never finishes
keeps that pipeline's merge waiting, with the note saying which; the outcome's other pipelines carry on. No microVM code changed.
