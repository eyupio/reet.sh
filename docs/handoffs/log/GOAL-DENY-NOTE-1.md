## GOAL-DENY-NOTE-1: A goal whose approval the person declined no longer says the request expired (2026-12-04)

When the person denied the working model's approval request (the web card, or `reet_answer_pipeline_agent` with
`allow: false`), the goal Gaffer follows the stage with stopped with "The working model’s request waited for you until
it expired". It had not: the person had said no. Seen on dev.reet.sh, where a denial about 12 seconds after the request
ended with that note.

**What changed**

- `internal/gaffer/goals.go`, `reviewHeldGoal`. The halted case still ends the hold and needs the person, but the note
  now depends on how the approval ended. A decline reads "You declined the working model’s request, so its turn
  stopped." and the expiry wording is kept for a request that really expired. Both end with the same line about reading
  the request in the session and resuming the goal.
- `internal/store/store_gaffer_goals.go`, `GafferWorkerDeclined`. The signal is the one the session already records:
  the last `permission_resolved` or `permission_cancelled` event in the chat transcript. `permission_resolved` with
  `allow: false` is a decline; `permission_cancelled` (reason `timeout` for an expiry) carries no `allow`, so is not.

**Checked**

- `internal/gaffer/goal_stuck_test.go`: a declined approval gives the decline note and never "expired"; an approval
  that expired (now seeded with a real `permission_cancelled` timeout event) keeps the expiry note and resumes as
  before. `stopWhileWaiting` is the shared set-up.

**Not checked / left**

- A halt with no permission event at all, or after an allowed request, still gets the expiry wording, as before. Nothing
  in the transcript says what else stopped the turn there, so the wording was left alone rather than guessed at.
- A request answered "allow" that the agent could only reject (no allow option on its card) is recorded as a decline,
  so the note says "You declined" for it.
- Not run against a live agent; the events in the test are the shapes `internal/acpagent/session.go` emits.
