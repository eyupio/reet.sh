## STOPPED-MERGE-1: a merge approved and then stopped is approved again (29 December 2026)

- **The fault:** approve a merge, press Stop starting sessions before it starts, then Try again: the merge stage started on the
  old approval. Stop following already withdrew it; Stop starting sessions writes only the outcome's state.
- **The fix** is in `retryPipeline` (`internal/gaffer/outcome_manage.go`), not in the stop: whatever is tried again with no
  session, and no launch that may still be running, loses its merge approval. That also covers outcomes stopped before this
  change, and a stop while the merge waited for its checks.
- A launch that was sent and not answered keeps its approval, because Try again takes that same launch up.
- A pipeline set to merge by itself is unchanged.

**Checked:** `TestRetryingAnApprovedMergeStoppedBeforeItStartedWaitsForApprovalAgain` starts the merge without the fix, both
before and after the pipeline reaches its merge stage. On fixtures only; no real agent or pull request.
