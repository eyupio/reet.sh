## MULTI-REPO-1: a session can start with other projects beside its own (11 December 2026)

Why. A session was one folder on one machine. Work that spans two repositories (change both, or read one while
changing the other) had no way to start in a single agent. This is the first of three slices: the machine and launch
path (here), cleanup of the extra worktrees, then the Start an agent screen.

What changed.

- `terminalproto/with.go`: feature `with-dirs-v1`, `Create.With` (a JSON list in one string, so `Create` stays
  comparable), `WithDir` (folder, `change` or `reference`, optional base, worktree flag) and its validation: at most 4,
  terminal agent starts only, no resume or chat, no two worktrees with one repository name. Capabilities gain `with`.
- `terminalhost`: for each extra folder that asks for one, `Manager.Create` plans and makes a worktree under the same
  project and run token (`~/.reet/worktrees/<project>/<repo>/<run>`), and undoes all of them, with the session's own,
  if any step fails before the agent starts. Claude Code gets `--add-dir` per folder; every agent, Claude included, is
  also told the folders and their labels at the end of its opening prompt. Two names for one folder are refused.
- Controller: `POST /api/v2/terminal/sessions` takes `with: [{projectId, label}]`. Each project must be the account's
  and on the session's machine. A repository project gets a worktree only when the session has one, from its own
  base through the same code the session uses (`isolatedBase`, factored out of `isolateWorktree`). A resend keeps the
  list the first attempt recorded. A machine without the feature is refused (`with_unsupported`), never silently
  given fewer folders.

Decisions (the person's). Per session, picked at launch, reusing saved projects. `reference` is a label only: both
kinds are mounted alike, so a reference repository has a worktree too and the agent is merely told not to change it.
Codex is told the folders in its prompt only: its `--add-dir` was not confirmed against an installed CLI.

Not done, on purpose. The extra worktrees are not yet reported back to the controller. They are derivable (same
project and run, repository name from each folder) from the stored create, so slice 2 walks `Create.With` to check
and remove them when a session's own worktree is removed, in the scheduled clean-up and in Activity. Until it lands,
an extra worktree outlives its session and reet's own clean-up does not remove it (whether the Maintenance worktree scan lists it was not checked). No UI yet.

Tests. `terminalproto/with_test.go` (validation, capability), `terminalhost/with_test.go` (two real repositories,
argv and cwd, undo of all on a refusal, same folder twice, per-tool flag), `api/terminal_with_test.go` (resolution,
refusals, resend, older machine), and the feature list in `terminal_worktree_test.go`.

Not checked. No live machine with a real Claude Code or Codex; `--add-dir` was read from `claude --help` only.
A symlinked project folder gives the extra worktree its resolved repository name, which slice 2 must derive the same
way.
