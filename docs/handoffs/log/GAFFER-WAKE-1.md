## GAFFER-WAKE-1: A worker's change is looked at at once, not at the goal's next timed look (3 December 2026)

A factory session that finished, asked a question or was answered was noticed by Gaffer late. Nothing told the goal
supervisor: a goal that found no new progress put its next look 15 seconds off (`observe(..., 15*time.Second)` in
`reviewGoal`; a goal held for the person's answer rechecks on `heldGoalRecheck`, also 15 seconds), and the supervisor
only picks due goals up on its 10 second tick. So a change waited 0 to 25 seconds, and the same wait stood between the
person answering an approval and the held goal carrying on. The hand-over that follows a review already wakes the
outcome supervisor at once; this was the gap before it.

What changed.

- `store.QuickenGafferGoals(uid, session, at)`: one `UPDATE` that makes the goals following that session due now, as
  `setGoalNextLook` does (next look only: no revision, note or updated time moves). It takes goals that are `active`,
  or `needs_user` only because the working model waits for the person (`waitingOnWorker`), and leaves alone a goal in
  the middle of a review, one that needs the person for another reason, and one that is over.
- `Broker.OnChatChange(fn)`, told from `saveChatAttention` after the chat's state is stored, so for a status change
  (a turn began or ended, stopped, or went unwatched) and for an approval or question asked, answered or cancelled.
  Streamed text does not call it.
- `gaffer.Service.WorkerChanged(uid, session)` quickens that session's goals and, if any moved, calls `wakeGoals`.
  `api.go` hands it to the broker after the supervisor starts.

Checked.

- New tests: `TestAWorkersChangeMakesOnlyItsFollowingGoalsDueAtOnce` (store), `TestAChatsStateChangeIsToldToWhoWatchesIt`
  (broker), `TestAWorkersChangeBringsItsGoalsNextLookForward` (gaffer).
- `go test` for `internal/store`, `internal/gaffer`, `internal/terminalbroker` and `internal/api`, all passing.

Not checked, and left alone on purpose.

- The delay was read from the code, not timed on a running controller, so the gain is not measured. The Gaffer review
  itself (a model turn) is unchanged.
- The screens still poll: the Factory page every 5 seconds, the bell and rail every 15, notifications about 13 seconds
  after a change (5 second sweep, 8 second settle). A shown notification is never closed once the thing is answered
  (`web/public/sw.js` only shows; it never closes one), so a stale one stays until tapped or replaced by tag. The person
  chose this change to cover the Gaffer side only; pushing changes to the screens and closing notifications is open.
- A goal that needs the person for another reason (`reviewStoppedGoal`, which also rechecks every 15 seconds) is not
  woken. Each extra look would only read the store, but the review-failed goals defer on purpose.
- Every status or approval event now costs one `UPDATE` that matches nothing when no goal follows the session.
