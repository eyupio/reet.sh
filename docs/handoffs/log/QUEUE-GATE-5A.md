## QUEUE-GATE-5A: One backlog drains through every failure of the queue (22 December 2026)

Stage 5A, slice 5A-5, in [the roadmap](../../roadmap.md) and [stage-5.md](../stage-5.md). The roadmap ships stage 5 when a
backlog drains without duplicate work and a failed job can be recovered by itself. Each rule was tested on its own; nothing
chained them.

`TestABacklogDrainsOnceThroughEveryFailureOfTheQueue` (`internal/gaffer/outcome_queue_gate_test.go`) approves seven pipelines
in six outcomes for a machine with one place. The backlog then meets, in order: a controller restart; one waiting pipeline
stopped; a pause, with a restart during it; a launch that fails; the machine going away and coming back; a pipeline that
starts after another; and the failed one tried again by itself. Every launch is counted and named: each task starts once, in
its order, and only the failed one starts twice, when the person asks.

With the pause and away check, the limit, the order or the wait for another pipeline switched off in turn (`go test
-overlay`), it fails.

**Not done:** this is the fixture half. The supervised half, with a real machine, agent and GitHub, is checkpoint C's trial and
stays open. Required approvals are SHIP-GATE-4A's fixture, not repeated here. No product code changed.
