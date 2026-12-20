- **A merge is not made twice**: when a Factory pipeline's merge is tried again after its session ended, reet first asks
  GitHub whether the pull request is already merged at that commit. If it is, the merge stage is marked done and no new
  merge session starts.
