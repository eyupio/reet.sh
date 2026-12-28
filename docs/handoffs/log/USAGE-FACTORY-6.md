## USAGE-FACTORY-6: the Usage page says what Factory finished (28 December 2026)

Second slice of [stage 6](../stage-6.md). A **Factory** section on the Usage page follows the chosen period: figures over
every delivery that finished in it, then each delivery with its own.

- `DeliveriesIn` in `internal/gaffer/delivery_figures.go` reads the whole kept log, because a delivery can have started long
  before the period and one finished again belongs to its last finish. Route: `GET /api/v2/usage/factory`.
- **Under five there are no figures over them all**, and the usual time also needs five known starts.
- **Every figure names how many it rests on.** A delivery whose start the log lacks is left out of time, waits, first time
  and send-backs, because the log may lack more of it; the page says so.
- **Stopped or failed** is counted until the pipeline moves again. A retry does not end it by itself: it can be logged after
  the next failure. Stopping an outcome stops each of its pipelines that was at work and ends their waits.
- Recorded from now on: a microVM that could not be made (the person agreed to this one line in `outcome_vm.go`), and an
  outcome that stopped because its session was ended with it.
- A pull request merged at a commit nobody accepted logs its review before its session is ended, so that a stop in between
  is not read as undone.
- The dated reports have an index by session, and the log is read on the read connections.

Known limits: a pipeline cancelled before it started, or caught between two stages when only further starts were stopped, or
stopped in the up to 60 seconds between its first session starting and Gaffer following it, leaves no event of its own and is not counted as stopped.
