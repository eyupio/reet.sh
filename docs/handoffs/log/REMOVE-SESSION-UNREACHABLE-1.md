## REMOVE-SESSION-UNREACHABLE-1: remove a session whose machine or microVM is unreachable (21 December 2026)

Why. A session whose worktree was on a destroyed microVM (or any machine that could not be reached) could not be removed from history: `releaseSessionWorktree` always answered `worktree_unreachable` and kept the session. A stale VM record, such as one left by `reet agent vm destroy`, could never be cleared from the session page.

What changed.

- `releaseSessionWorktree` treats an enrolment record that no longer exists as gone, alongside a VM already marked gone.
- When `WorktreeStatus` is offline, `worktreeConfirm` accepts an explicit confirmation (`discard`, `force` or `forget`) to leave the session's own and extra worktrees where they are, marks them gone on the controller, and allows the session to be archived. Nothing is audited as removed.
- `archiveTerminal` in the web client asks a second confirmation for `worktree_unreachable` and resends `discard: true`. TerminalWorkspace and SessionActions show the dialog, which says the worktree and branch stay on the machine.
- `docs/machine-maintenance.md` says the offline case can be confirmed and leaves the worktree behind.

Checked. `TestRemovingASessionLeavesAnUnreachableWorktreeOnlyWhenConfirmed` covers the refusal, the confirmed removal and the absence of a `worktree-remove` event; the existing destroyed-VM archive test still passes. `go test ./internal/api` and `go vet ./internal/api ./internal/store` are run.

Not checked. No browser suite was run; the new confirmation dialog was not photographed at either theme or width. A kept VM shut down with its disk can also be confirmed away from the session page; its record is kept so it can still be started again.
