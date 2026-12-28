## DELIVERY-ACCEPT-1: a person can accept without adding evidence (28 December 2026)

Why. The person asked the verify session to merge while the delivery waited for review. `gh pr merge --squash
--delete-branch` moved the worktree to `main`, so every verdict became evidence of an earlier commit and **Accept delivery** asked for ten notes. The person
only wanted to accept.

What changed. This reverses part of [DELIVERY-VERIFY-6](DELIVERY-VERIFY-6.md) for a person only.

- `DecideDelivery` refuses a criterion with no current evidence only for `ByMCP`. Gaffer's own accept is unchanged.
- `acceptBlocker` no longer looks at evidence. The confirmation that was already there ("Accept with 10 not Passed?")
  is what the person sees, and the decision records each status as it was.
- The delivery policy, a commit that cannot be read and the merge gate still hold a delivery back.

- `readDeliveryHead` (`mergedAndLeft`): a merged pull request whose folder is now on its base branch is reviewed at the
  commit that merged, so its evidence and checks still count. Work started again since the merge is read from the folder.
- The merge stage asks GitHub whether the work is already merged once a pull request is known, not only when it ran
  before, so accepting then finishes the pipeline with no merge session.
- The `oneCommit` fake in `internal/api` had an old method signature after #1424, which failed
  `TestFactoryMCPDeliveryDecisionIsOfTheReviewAsItWasRead` on `main`. It has the new one.

Not done. A pipeline that waited for review before #1424 was deployed has no remembered pull request number, so its
review stays on the folder's commit; it can be accepted, and a short merge session then finds the merge. A merge without
an accept still waits for the person.
