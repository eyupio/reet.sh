## START-PAGE-1: A person is told when their session could not start (24 December 2026)

Follows [START-PAGE-0](START-PAGE-0.md), from the same [plan](../../superpowers/plans/2026-12-24-session-start-page.md), tasks 1 and 2.
Server only: no page posts a start yet, so nobody can be told of one. The notification settings have a new row.

What changed.

- The registry of starts has a file of its own, `internal/api/start_registry.go`.
- `GET /api/v2/terminal/sessions?session=<id>` also names the start that began that session, until it is dismissed or let go of.
- A `browser` start that fails, or asks its person something, tells them in the notification centre when its page has not read it
  in the ten seconds after (`internal/api/start_tell.go`). The kind is `session_not_started`, in a new group, Sessions. It is
  never emailed.

Worth knowing.

- What a person is told names the agent and the repository or folder, as in “Claude Code · site” could not start, or
  “Claude Code · site” may not have started for one that is `uncertain`. It never uses the start's title: the form makes that
  from the prompt, and a start's prompt must not reach the database, where notifications are.
- For the page: only `GET …/starts/{id}` counts as having read a start. So read it while the page is visible, and once more after
  it failed or asked something. The listing, an answer, a stop and a try again do not count.
- The notification opens `/sessions?view=terminal&agent=<machine>&start=<id>`. `agent` is the machine that the start was asked for,
  as `machine.agentId`, also when its session would be in a microVM.
- Its link can outlive the start, which is held for a day at most and not over a restart. The page then gets 404 `start_not_held`.
- Skills and YOLO are two questions, and each can tell. An answer, a stop, a dismissal or a try again within the ten seconds
  keeps it quiet.
- The wait counts in `sessionStarts.tells`, not in `active`: a test that waits on `active` after a failure does not sit it out. To
  look at what was told, wait on both, in that order.
- `browseAPIFixture` now has a notification centre, given as the server is built. Set later, it races with the storage monitor
  (see [flaky-tests.md](../flaky-tests.md)).
- Not checked in a browser: the new row in the settings, and the notification in the centre.
