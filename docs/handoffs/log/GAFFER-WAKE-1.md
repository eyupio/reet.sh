## GAFFER-WAKE-1: A worker's change is looked at at once, not at the goal's next timed look (3 December 2026)

A factory session that finished, asked a question or was answered was noticed by Gaffer late. Nothing told the goal
supervisor: a goal that found no new progress put its next look 15 seconds off (`observe(..., 15*time.Second)` in
`reviewGoal`; a goal held for the person's answer rechecks on `heldGoalRecheck`, also 15 seconds), and the supervisor
only picks due goals up on its 10 second tick. So a change waited 0 to 25 seconds, and the same wait stood between the
person answering an approval and the held goal carrying on. The hand-over that follows a review already wakes the
outcome supervisor at once; this was the gap before it.

What changed.

- `store.QuickenGafferGoals(uid, session, at, active)`: one `UPDATE` that makes the goals following that session due by
  `at`, as `setGoalNextLook` does (next look only, and never later than it was: no revision, note or updated time
  moves). A goal held for the person's answer (`needs_user` with `waitingOnWorker`) is always taken; an `active` goal
  only when `active` is set. A goal in the middle of a review, one that needs the person for another reason, and one
  that is over are left alone. It counts a goal that was already due, so Gaffer wakes the supervisor for it and it does
  not wait for the next 10 second tick.
- `Broker.OnChatChange(fn)`: told from `saveChatAttention` once the chat's state is stored, with the new state, and only
  when the state differs from the last one told (`chatLog.told`). So a status change, and an approval or question
  asked, answered or cancelled, are told; streamed text and a state stored again unchanged are not.
- `gaffer.Service.WorkerChanged(uid, session, state)` quickens that session's goals to `now + workerSettle` (2 seconds)
  and wakes the supervisor then. A state other than working, waiting, starting or background (the turn is over) takes
  active and held goals; any other change takes held goals only. `api.go` hands it to the broker after the supervisor
  starts.

Why the two parts that review found.

- The agent forwards the "asked" approval even when YOLO answers it (`terminalagent/chat.go`, `deliver` runs after
  `process.Allow`), so the chat flips working, waiting, working for every tool a YOLO agent uses. Telling only on a
  state change was not enough; waking an active goal on those would have made one machine round trip
  (`ChatControl "get"`) per tool. A turn that has not ended now wakes held goals only, of which there are few.
- The broker sends a message queued for the person a second after a turn ends (the queue worker's ticker), and Gaffer's
  review does not read that queue. A look in the same instant would review the pause between two turns and spend one
  of the goal's reviews. The 2 second settle lets the queued message start first; the goal then reads the worker as
  busy and looks again at the next turn's end. Each change that finds a goal to take sets one wake.

Checked.

- New tests: `TestAWorkersChangeMakesOnlyItsFollowingGoalsDueAtOnce` (store, including held-only),
  `TestAChatsStateChangeIsToldToWhoWatchesIt` (broker), `TestAWorkersChangeBringsItsGoalsNextLookForward` (gaffer:
  settle, turn-not-ended and other-session changes leave the goal alone, a goal already due still wakes the supervisor)
  and `TestTheEndOfAFollowedSessionsTurnBringsItsGoalsLookForward` (api: a chat event through the real server, the one
  test that fails if the line in `newServer` that connects the broker to Gaffer is removed; checked by removing it).
  The first three also pass under `-race`.
- `go test` for `internal/store`, `internal/gaffer`, `internal/terminalbroker` and `internal/api`, all passing.

Not checked, and left alone on purpose.

- The delay was read from the code, not timed on a running controller, so the gain is not measured. The Gaffer review
  itself (a model turn) is unchanged, and a change now takes up to 2 seconds more than an instant look.
- A review already running when the change lands reads the worker as it was, finds nothing new and puts its own next
  look 15 seconds out over the quickened one (`ObserveGafferGoal`). Keeping the earlier look needs a stamp on the goal
  that every writer of the next look compares, so it is left; the cost is the old wait, never a longer one. Likewise a
  change that lands while Gaffer's own review turn runs is not taken (the goal is mid-review) and the goal waits the
  60 seconds that follow a review.
- The screens still poll: the Factory page every 5 seconds, the bell and rail every 15, notifications about 13 seconds
  after a change (5 second sweep, 8 second settle). A shown notification is never closed once the thing is answered
  (`web/public/sw.js` only shows; it never closes one), so a stale one stays until tapped or replaced by tag. The person
  chose this change to cover the Gaffer side only; pushing changes to the screens and closing notifications is open.
- A goal that needs the person for another reason (`reviewStoppedGoal`, which also rechecks every 15 seconds) is not
  woken.
- The `UPDATE` scans `gaffer_goals` (its only index is on state and next look) for every state change of every chat, a
  few per turn.
