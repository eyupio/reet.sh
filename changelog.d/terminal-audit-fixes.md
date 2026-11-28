- **Terminals hold up on a busy or long-lived machine**: a machine no longer stops starting sessions after its 4,096th
  (it forgets sessions that ended more than a week ago), refuses a 33rd running terminal with "capacity" instead of
  showing a running one as lost, and keeps its other terminals connected while a slow worktree is made or removed. A
  session with constant output no longer costs the machine its connection, and a browser that falls behind slows its
  own terminal instead of being cut off. An agent update that crashes as it starts is put back to the previous build
  the second time it starts. A locked machine no longer answers a worktree's status (its branch and changed files),
  and cleaning up branches deletes nothing when git cannot list the worktrees.
