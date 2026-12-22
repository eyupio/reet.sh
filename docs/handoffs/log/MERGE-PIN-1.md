## MERGE-PIN-1: The merge is held to the accepted commit (22 December 2026)

A finding from checkpoint C's trial (Trial 3). The merge gate reads the pull request once, just before the merge stage starts. A
commit pushed five seconds after the approval was merged with nobody having reviewed it: the merge agent was never told which
commit was accepted, looked at the pull request's head, noticed nothing and ran `gh pr merge 3 --merge`. The pipeline then
finished as "Every stage is done".

The person chose to pin and double-check, over pinning alone or watching the pull request throughout the stage.

- `pinnedMerge` gives the merge stage's prompt and its goal the accepted commit and `--match-head-commit`. A change pushed first
  ends the stage without a merge. It is in the goal too, or Gaffer's review would send a stage that rightly stopped back to merge.
- `mergedAsAccepted` runs in `advancePipeline` when a merge stage is handed over, by whoever. Another commit, or a pull
  request not merged at all, goes to delivery review with the acceptance and approval withdrawn. An unmerged stage is reset, so accepting asks for a new merge
  session; a merged one stays done, so accepting finishes the pipeline.
- A pull request that cannot be read then does not stop the pipeline: its note says reet could not check.

Limits: the pin is an instruction the agent follows, and the check is what catches one that does not. If others' commit was merged,
the pipeline's folder is not at it, so it cannot be accepted there: the note offers sending back or stopping following. A pipeline
with no criteria has no accepted commit and is unchanged. A merge queue or
auto-merge that has not merged yet when the stage hands over also comes back to review; accepted and approved once GitHub has
merged it, the pipeline finishes without merging again.

Tests: `TestTheMergeStageIsToldTheAcceptedCommit`, `TestAMergeStageThatHandsOverAtAnotherCommitGoesBackForReview`.
