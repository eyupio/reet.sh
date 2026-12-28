## PRUNE-MERGED-1: merged branches are pruned after every session, squash merges included, and pruning is hardened (28 December 2026)

Why. One repository had 169 local branches whose work was in main. The clean-up after a worktree is removed looked the
repository up by the project run that made the worktree (`RunMemberDirForWorktree`), so for a session started on its own
it returned without a word. Its proof also missed most squash merges, and a long list of kept branches could fill the
answer before one that could go.

What changed.

- `internal/store`: `WorktreeSourceDir` finds the repository from the create of the session the worktree was made for, its
  extra folders included, then from a project run.
- `internal/api/branch_auto_prune.go`: one repository at a time on each machine, which refuses a second request
  meanwhile, with one more go for worktrees removed while it is done; further passes for a long list; long-lived names (`terminalproto.LongLivedBranch`) left alone, and last among those that can go; what stops it is logged. A
  removal confirmed late, and an extra folder's, now start it too.
- `internal/terminalhost/branch_prune.go`: `branchProof` finds a branch's whole change as one commit of the base, or each of
  its commits as one, comparing exact lines. The base is the folder's own and origin's as last fetched. Branches that can go
  come first in a plan.
- Hardened: `update-ref -d` on an alias (symbolic ref) deleted the branch it stood for; `git cherry` ignores spaces, so a
  re-indent could pass as merged; a branch being rebased or bisected was not seen as in use; a deleted remote branch made
  git fail and kept the branch; the repository's hooks ran; `branch.<name>` settings stayed for the next branch of that
  name; a worktree made during the checks could lose its branch; and a prune whose answer was too long to send would have
  deleted and looked failed, so it is refused.

Checked.

- Six new tests in `internal/terminalhost` fail on the old code. The tests of terminalhost, terminalbroker, terminalagent,
  terminalproto, store, api and `cmd/reet`, `go vet ./...`, the web check, and the `branch-prune` browser suite pass.
- The 169 branches were put back in a throwaway clone with their upstreams gone and main 10 commits behind: 167 went in two
  passes of about 8 and 4 seconds, and one more after a fix to how binary files are compared. The last is a squash that main
  had to fit to newer work, and is kept.

Also fixed: four tests in `internal/api` left a server's workers running after they ended. One could write to its store
while the folder was being removed, which failed `TestTerminalRolloutFlagAndSecureOriginFailClosed` once in CI ("directory
not empty"). The failure itself was not reproduced in 384 runs; that the workers outlived the test was.

Not checked, and left.

- It has not run against a real controller and machine: the automatic run was tested with a stand-in machine.
- That the old clean-up never ran for these sessions was read from the code and not from a controller's records.
- A branch someone made and has not committed to is pruned like any other that main contains, as before, but now more often.
- An older machine keeps the old rules until its reet is updated.
