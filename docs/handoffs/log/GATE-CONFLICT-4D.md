## GATE-CONFLICT-4D: A conflict at the merge gate goes back to the code stage (29 December 2026)

Follows [GATE-SENDS-BACK-4D](GATE-SENDS-BACK-4D.md). An accepted delivery whose pull request conflicted started a merge
session that was told not to fix it, and then came back asking to be accepted again.

- `mergeFacts` (`internal/gaffer/outcome_delivery.go`) adds a conflict to what `policyFor` finds, for the merge gate of an
  accepted delivery only. `policyFor` is unchanged: it also feeds acceptance, Gaffer's own accept and the hold on
  pipelines with no criteria, whose merge agent may resolve a conflict itself. No override excuses a conflict.
- The existing `gateSendsBack` does the rest, within the limit of 3 send-backs. The conflict is
  named first, and its first sentence says how to resolve it, so the 400 bytes a full prompt keeps still say both.
- With GitHub's auto-merge on, or not read (it comes with the review threads, from a second read), a conflict goes
  to the person: GitHub could merge the pushed fix before it is reviewed.
- A conflict is acted on before checks still running or missing: GitHub starts no pull request workflow while one stands.
- `UNKNOWN` (GitHub works it out again after the base moves) makes the merge wait, with no time limit, as a pull request
  with no head commit does. The person cannot send it back meanwhile: one that merges by itself can be
  set to **Wait for me** first, one whose merge they approved can only be stopped with its outcome. An empty value, as from
  an older machine, does not wait.

Tests: `TestThePullRequestIsCheckedOnGitHubJustBeforeTheMerge` (the conflict cases),
`TestAConflictThatIsNotResolvedStopsAtTheSendBackLimit`, `TestAConflictIsToldFirstWhenTheListIsLong`,
`TestAConflictDoesNotHoldAPipelineWithoutCriteria`.

**Not done:** a conflict that arrives after the merge session started still comes back to the review; accepting it again
meets the gate, which then sends it back. A failing check sent back with auto-merge on can still be merged by GitHub
before the new review, as before this change. No microVM code changed.
