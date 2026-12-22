## START-AFTER-5A: A pipeline can start after another is done (22 December 2026)

Stage 5A, slice 5A-2, in [the roadmap](../../roadmap.md) and [stage-5.md](../stage-5.md).

- A planned pipeline may carry `after`: the title of an earlier pipeline of its outcome, in the plan or already running
  (`OutcomeSession.After`). `orderAfter` (`internal/gaffer/outcome_after.go`) keeps it as that pipeline's key
  (`GafferOutcomeSession.After`) and refuses any other title. It only looks backwards, so there is no loop to detect.
- `waitsForAnother` runs before a pipeline's microVM is made and before it asks for a place. Until the other is `done`, the
  pipeline is `waiting` with `Place` "after" and a note. It is then not in line for a place (QUEUE-LIMIT-5A), so it holds
  back nobody. A pipeline that has begun never waits, whatever later happens to the other.
- **When the other stops short** (failed, no longer followed, stopped or deleted) the pipeline stays waiting and its note
  says Blocked, at the person's choice. It starts by itself if the other is tried again and finishes.
- `POST …/sessions/{key}/queue` with `choice` "start" or "stop" (`QueuePipeline`): the person starts it without the
  other, or stops it before it began. **Try again** on a stopped one has it wait again.
- The Factory list and Home show a blocked pipeline as **Blocked** under Waiting for you with both choices. One that waits
  for a pipeline still at work is under Working, and its Details offer the same two.
- In a plan, **Starts** is a choice on every row but the first. A reply to Gaffer keeps it where both titles remain.
- An outcome with nothing but such waits does not count towards the three that may be starting.

Tests: `internal/gaffer/outcome_after_test.go`, shown to fail without the wait, with a blocked pipeline left in line, and
with the old count, each with `go test -overlay`; `gaffer-outcome` and `home-waiting` browser suites; `factoryList` and
`gafferOutcome` unit tests.

**Known limits:** the pipeline after has the first one's work only once that is merged, and the plan says so. A pipeline
cannot wait for one in another outcome. When the other finishes, the wait ends at its next look, within about ten seconds.

**Not done:** a work order, a template, a pathway and `reet_start_outcome` cannot set it. No real agent or machine was used.
No microVM code was changed.
