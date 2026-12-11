## MULTI-REPO-2: clean-up follows a session's extra worktrees (11 December 2026)

Why. MULTI-REPO-1 let a session start with extra folders and made a worktree for each repository among them, but
nothing removed those worktrees: they outlived the session and reet's clean-up never asked about them.

What changed.

- The extra worktrees are not reported by the machine. `Create.WithTrees(primary)` derives them from the stored create
  and the session's own worktree path: same project and run, one repository slug per extra folder. A symlinked project
  folder is slugged from its saved path, not the resolved one the machine used.
- Removing a session (`releaseSessionWorktree`) first checks and removes each extra worktree, then the session's own.
  Only a clean extra goes. The confirmation to discard unsaved work covers the session's own worktree only, so an extra
  with unsaved work holds the removal (`worktree_extra_unsaved`) and nothing is removed; the person sorts it out in
  that repository.
- The scheduled and manual clean-up (`WorktreeCandidatesFor`) lists one item per worktree, extras flagged `extra`. A
  session whose own worktree is gone stays listed while an extra is not, and a marker (`<path>#with` in
  `worktree_cleanups`) ends that once all are gone.
- A removal is now identified by repository and run, not run alone (`MarkWorktreeGoneByRun` takes the repository):
  an extra shares its session's run, so removing it would otherwise have marked the session's own worktree gone.

Tests. `terminalproto/with_test.go` (derived paths), `api/terminal_with_cleanup_test.go` (scan lists extras, cleaning
one leaves the other, nothing relisted once all are gone; session removal removes extras first and holds on unsaved
work).

Not done. No UI yet (slice 3): the Maintenance list shows an extra as another worktree of that session, with `extra`
set and nothing drawn from it. A held removal for an extra's unsaved work names the repository but offers no discard.
Not checked with a live machine.
