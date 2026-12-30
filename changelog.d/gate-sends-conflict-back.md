- **A merge conflict goes back to the work, not to you**: when a delivery you accepted is about to merge and GitHub says
  its pull request conflicts with the base branch, the pipeline goes back to its code stage, and the agent is told to
  merge the base branch in without rebasing or force-pushing. It counts towards the 3 send-backs, then comes to you. If
  auto-merge is on for the pull request on GitHub, or reet cannot read whether it is, it comes to you at
  once. Until GitHub says whether there is a conflict, the merge waits. Pipelines without acceptance criteria are unchanged.
