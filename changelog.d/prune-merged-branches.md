- **Merged local branches now go by themselves after any session**: the clean-up after a worktree is removed only ever
  ran for project runs, so branches of ordinary sessions piled up. It now runs for every session and finds branches
  merged with a squash, with their remote branch deleted, or while another branch was checked out. The first time it
  runs in a repository it may delete many at once; **Settings › Admin › Repository maintenance** turns it off.
- **Pruning is safer**: a branch that differs from main only in spaces is no longer taken as merged, a branch being
  rebased or bisected is kept, and an alias of a branch can no longer take the real one with it.
