## DELIVERY-FIGURES-6: a finished pipeline says what it took (28 December 2026)

First slice of [stage 6](../stage-6.md). **Usage and budget** on a finished pipeline now gives its time to finish, how long
it waited for the person, how often it was sent back and by whom, and the cost its agents reported.

- `deliveriesIn` in `internal/gaffer/delivery_figures.go` reads a pipeline's events in order. Nothing is stored: the figures
  are worked out from the activity log each time, at `GET /api/v2/gaffer/outcomes/{id}/deliveries`. No gate, limit or start
  reads them.
- **What is missing is said.** A log without the start gives no time, and "at least" for the waits. A cost names how many of
  the sessions reported one. Currencies are never added.
- Time between being done and being sent back again is not counted. Time in the queue before the start is not either.
- A session's stored total is its agent's last count, and goes when the session is removed from the history. Its dated
  reports hold every count, so each figure is the larger of the two. A removed session older than those reports are kept
  (90 days) gives none, because some may be gone.
- A cost that arrives after its session was removed is compared with the dated reports, so it is not dated twice.
- A held goal is logged once however many requests wait, so an answer to one of them does not end the wait: the release does.
- Recorded from now on, because the log lacked it: the place of the stage that started (`index`), the title of a pipeline
  that finished, and the decision an agent made on a delivery over MCP. For an older MCP decision, the stage that started
  next tells which it was.

An independent review of the first version found that waits which Gaffer or a backup had ended were counted as the person's,
that a session started but not followed was left out, that a cost which began again was cut to its last count, and that the
page read the figures again at every refresh. Each has a test.

Known limit: a wait ends when its answer is logged. If an agent carries on with no answer logged, the wait runs until its
stage is handed over or another starts.

Tests: `delivery_figures_test.go`, `deliveryFigures.test.mjs`, the browser suite `gaffer-factory`, and additions to the
audit, usage and MCP decision tests. No microVM code is changed.
