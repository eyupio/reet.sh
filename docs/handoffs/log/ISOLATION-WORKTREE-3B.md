## ISOLATION-WORKTREE-3B: a project can require a worktree (28 December 2026)

- `folder_projects.isolation` is blank or `worktree`. A microVM level is the next slice; the person chose both, worktree first.
- `isolationRefusal` (`internal/api/isolation_required.go`) is the one rule. It is asked as a start resolves, so
  that what a route says of a start before making it is true, and again in the start gate every session is reserved through. A start in several
  projects is refused as a whole first, and a member that is refused later stores `isolation_required`.
- Reconnecting a stopped chat makes no session, so the broker asks the rule (`OnChatReattach`) once it knows the chat has
  stopped; asked earlier, it answered for chats that were running again.
- An unreadable rule has its own code, `isolation_unread`, and a run keeps its request: an earlier try may have started.
- An edit that leaves the setting out keeps the one stored, read in the same transaction, as the delivery policy does.
- The person's choices: continuing in the project's folder is refused with the reason, and work already running carries on.
  Defaults: the rule is for agents, not terminals; it is offered only on a git repository; an unreadable setting refuses.
- The setting stays when a folder stops being a repository: the save is refused until the person turns it off.

**MicroVM code touched:** the start gate in `folder_projects_temporary.go` now gets the request id, so three calls in the
VM lifecycle and start tests changed. A project on a microVM is not held to the rule: it is already isolated.

**Not done:** a link to the project's folder under another path, other capitals on a Mac and an unusual home folder are not
recognised (the last until machines report theirs). The launch bar's disabled choice has a unit test, no browser test. Switching a running session between
chat and TUI is not refused.
