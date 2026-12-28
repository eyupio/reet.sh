- **Accept a delivery without writing notes first**: **Accept delivery** no longer stays off while a criterion has no
  evidence for the current commit. It asks once, saying how many criteria are not Passed, and records them as Unverified.
  An MCP connection still cannot accept such a delivery.
- **Merging from a session keeps its delivery review**: when an agent merges the pull request while the delivery waits for
  you, the review stays on the commit that merged, with its evidence. Accepting it finishes the pipeline, and no merge
  session is started.
