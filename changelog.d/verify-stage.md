- **A verify stage checks a pipeline's acceptance criteria, and Gaffer acts on it**: a pipeline with criteria now
  runs a **Verify** stage after its work and before its merge, in which a fresh agent checks each criterion and
  reports what it looked at, changing nothing. Its verdicts arrive in the delivery review as evidence by **Gaffer
  verify**. When every criterion passed and the pull request's checks are green, Gaffer accepts the delivery itself
  and tells you (**Gaffer accepted a delivery** in Notifications); when one needs work, it sends the work back, at
  most twice. Anything else waits for you, and the review says why. The merge still waits for its own approval.
  **Accept delivery** stays off while a criterion has no evidence for the reviewed commit. Choose the skills the
  verify agent runs with under **Verify skills** in your Factory crew, or on a pathway's or pipeline's verify stage.
