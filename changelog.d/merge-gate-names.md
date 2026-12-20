- **The merge gate names everything and waits for running checks**: when a Factory delivery goes back to review just
  before its merge, the note names every failing check, every open review thread and any change request, not only the
  first. A check still running no longer lets the merge go ahead: the pipeline waits as "Ready to merge. Waiting for the
  check …" with your acceptance kept, and merges once every check has passed.
