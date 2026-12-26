## CONTINUE-HISTORY-1: Continue with history works for a chat in a worktree (26 December 2026)

The fault left open in [FACTORY-START-3](FACTORY-START-3.md). Found while testing that change. Nobody has reported it.

Causes, both in `internal/store/store_terminal.go`. The page sends the folder and the project it shows for the chat, and for a chat given a worktree the
folder is the worktree.

- `CanResumeACPToolSessionFor` compared that with the folder the launch had named, so it answered "That reet session's history is no longer available on
  that machine." With a worktree its machine never named the two agreed, and the continued chat started in the project's own folder.
- `projectOnMachine` refused a project with any folder but its own (`project_folder_mismatch`). It runs first, so a chat in a project was refused there.
  FACTORY-START-3 names only the first cause.

What changed.

- The history check compares with the folder the session worked in, as `terminalSessionCols` reads it, and refuses a chat whose worktree is not on record.
- A project also takes the worktree of a session already listed under it: the rule `LinkTerminalSessionProjectFor` has for a pipeline's later stages. So
  the continued chat stays in its project.
- A worktree is not removed while any session that has not ended works in it (`WorktreeInSession`). Only the finished session that made the worktree was
  looked at, so a clean-up, or removing that session, could take the folder from under the chat continued there. The test had this happen. It holds for
  the page's Remove worktree, for the clean-up in both its steps and for removing a session (`worktree_in_session`), and a clean-up lists the worktree as
  kept. A terminal session continued in a worktree had the same gap and is covered.
- That also closes a known limit in `docs/terminal-worktrees.md`: the server let a worktree go while the session it was made for was running, and only the
  page asked first. Two tests of project runs relied on it without meaning to. They end the session now.

Left as it is.

- A chat whose worktree has been removed is still offered Continue with history. The machine refuses it, because the folder is not there.
- Use is checked again just before the machine is asked to remove. A chat continued in the moment that the machine is removing the folder can still lose
  it. Only a worktree the machine finds unchanged from what the person was shown goes, so no work is lost.
- A continued chat works in its own worktree only. Extra folders the first one was given (`with`) are not named again, as before.
- **Reconnect** (in place) was not affected: it does not go through these checks.

Checked.

- `TestAChatContinuesInTheWorktreeItWorkedIn` goes through the routes as the page does: it failed at each cause in turn, then at each removal.
  `TestAChatWhoseWorktreeIsUnknownIsNotContinued` failed by starting in the checkout. `TestTerminalProjectNeedsItsFolder` holds that no other project
  can claim the worktree.
- `TestAWorktreeTakenUpWhileItIsCheckedIsKept`, after the pull request's review: removing a session looked only before it asked the machine.
- All of `internal/store` with `-race`, and the route tests for worktrees, sessions, projects, runs and chats. The whole suite is left to the pull
  request's runs.
- Not checked: a real machine and agent, and the page itself, which needed no change but the words for a kept worktree.
