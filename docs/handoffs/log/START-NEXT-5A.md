## START-NEXT-5A: Have a waiting pipeline start next, or stop it alone (22 December 2026)

Stage 5A, slice 5A-3, in [the roadmap](../../roadmap.md) and [stage-5.md](../stage-5.md).

- `GafferOutcomeSession.Next` is when the person had a waiting pipeline start next. `queuedBefore` puts it after work that
  has begun and before everything else, the latest choice first. It is cleared when the pipeline takes a place.
- `QueuePipeline` (now in `internal/gaffer/outcome_queue.go`) takes `choice` "next" beside "start" and "stop", on the same
  route. "stop" also stops one pipeline that waits for its turn, and is refused once any of its work has begun: that work
  has a folder and a branch, which **Stop starting sessions** and **Send back** already deal with.
- A pipeline's Details offer **Start next** and **Stop it** while it waits for its turn. Its note says it was moved.

Tests: `internal/gaffer/outcome_queue_test.go` (`...StartNextGoesBeforeOlderOnes`, shown to fail without the order rule with
`go test -overlay`, and `...StopsOneWaitingPipeline`), the `factory-pieces` browser suite and the route's refusals.

**Not done:** there are no priority levels, only what starts next. MCP cannot set it. No microVM code was changed.

**Also here:** `phone-zoom` failed once on this pull request, in the `home` suite: the page stopped answering for 4.6 s. The
cause is not found and it did not happen again locally ([flaky-tests.md](../flaky-tests.md)). `web/tests/home.e2e.mjs` now
says, when it fails, whether its last page still answers and which script it is running if not. No wait or limit changed.
