## MULTI-REPO-4: a linked folder with another name cannot be an extra project (11 December 2026)

Why. The controller names an extra worktree from the project's saved folder; the machine names it from the resolved
repository. For a symlink whose name differs from its target these differ, so removal and the maintenance sweep looked
at a path that does not exist and could leave the real worktree, and skip the unsaved-work hold. Found by review of
MULTI-REPO-2.

What changed. `terminalhost/launch.go` (`resolveWith`): an extra folder that asks for a worktree is refused, before
anything is made, when its resolved repository name differs from the saved folder's name. The message says to save the
real folder as the project. Test: `TestManagerWithRefusesALinkNamedDifferentlyFromItsRepository`.

Not done. A link with the same name as its target still works. Having the machine report the real worktree path back
would lift the refusal; it needs a protocol change and was not done. Only the targeted `terminalhost` tests were run.
