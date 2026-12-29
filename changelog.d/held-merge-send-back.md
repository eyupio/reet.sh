- **A merge that GitHub keeps waiting no longer strands the pipeline**: when a check never ends or never reports, **Send
  back…** now works while the merge waits, and withdraws the approval. After an hour the pipeline moves to **Waiting for
  you** as **Merge waiting**, on Factory and Home, and says what it waits for. The merge still goes ahead by itself if the
  wait ends.
- **Wait for me and Stop hold a merge that has not started**: choosing either just as reet was checking GitHub could still
  start the merge. It no longer does.
