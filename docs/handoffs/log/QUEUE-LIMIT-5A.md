## QUEUE-LIMIT-5A: A limit on the pipelines that work at once on a machine (21 December 2026)

Stage 5A, slice 5A-1, in [the roadmap](../../roadmap.md) and [stage-5.md](../stage-5.md).

- `store.GafferCrew` gains `PipelinesAtOnce` (JSON `pipelinesAtOnce`): how many pipelines may work at once on one machine,
  0 for no limit, at most 10 (`MaxActiveGafferGoals`). Off until the person sets it in **Your Factory crew**. The crew PUT
  keeps the saved limit when the field is absent, so a page from before it cannot lift it.
- `takePlace` (`internal/gaffer/outcome_queue.go`) runs just before a stage is launched, and before a pipeline's microVM is
  made. A pipeline with no place is `waiting` with a note, `Place` "waiting", and is passed over so it holds back no other
  pipeline of its outcome. With no limit nothing is recorded and nothing changes.
- **What holds a place** (`holdsPlace`): a stage being launched, a followed stage whose goal is active or whose agent is
  working, a launch reet cannot confirm (it may be running), and an unfollowed session whose agent is working. What waits
  for the person holds none, at the person's choice: delivery review, Ready to merge, a failure, a question.
- **Who goes next** (`queuedBefore`): work that has begun, then the older outcome, then the order in the plan. A pipeline
  keeps its place from one stage to the next.
- `Place` is on the pipeline's own record, so a queue survives a restart. The store clears it whenever the controller no
  longer has the pipeline in hand, so Try again joins the line like any other.
- A merge that waits for checks gives its place back while it waits. So does a pipeline that waits for a microVM place:
  the pipeline that will free that VM may itself be waiting for its turn, and neither would ever move.
- `CreateGafferOutcomeFor` refused a fourth outcome while three were `starting`. An outcome whose pipelines only wait for
  their turn starts nothing, so it no longer counts there; at most 30 outcomes may be open that way (`ErrGafferQueueFull`).
- `passOver` replaces the merge gate's own copy of the same wait.

Tests: `internal/gaffer/outcome_queue_test.go`. Shown to fail without the limit, the order, the lock around taking a place,
the microVM release and the count change, each with `go test -overlay`. `TestGafferCrew...` in `internal/api` covers the
absent field, and `gaffer-settings.e2e.mjs` the setting.

**MicroVM code:** one line in `prepareVM` (`outcome_vm.go`), the release named above. Pipelines in microVMs count against
the machine that hosts them.

**Known limits:** answering an agent's question lets it carry on at once, so for a while one more pipeline than the limit may
work. Outcomes approved within the same instant may start in either order. A machine that is not connected still fails its
waiting pipelines in turn, as before (5A-4). The limit is one number for all the account's machines.

**Not done:** dependencies, priorities and a pause (5A-2 to 5A-4). No real agent, machine or provider was used.
