## PAUSE-AWAY-5A: Pause the queue, and wait for a machine that is away (22 December 2026)

Stage 5A, slice 5A-4, in [the roadmap](../../roadmap.md) and [stage-5.md](../stage-5.md). The person chose both rules.

- `queueHeld` (`internal/gaffer/outcome_queue.go`) is the one answer to "may anything start now": not while the account's
  queue is paused, nor while the pipeline's machine is away. `takePlace` asks it first, with or without a limit, so it comes
  before a microVM is made and before every launch. The pipeline keeps its turn (`Place` "waiting") and its note says why.
- A merge stage asks it before it reads GitHub, so a long pause does not keep asking. A merge nobody approved still goes to
  **Ready to merge** while paused, and every merge check runs afresh after it.
- **Pause:** `PUT /api/v2/gaffer/queue` with `{"paused": true|false}`; the outcome list carries `queuePaused`. It is a
  setting of its own per account, so saving the crew never resumes the queue. A session at work is left alone.
- **Away:** `OutcomeMachineAway` names a machine that is not connected. One that is locked, removed or has remote sessions
  off is not away: waiting would not help, so the launch fails with its reason, as before. A pipeline in a microVM waits
  only when neither its VM nor the host answers, since the host wakes a VM that was shut down.
- A launch refused because the machine had just gone, with nothing sent, waits for it too.
- A pipeline that waited and then starts with no limit set leaves the line, so it is not counted ahead of others if a
  limit is set later. Before this, one that waited when the limit was lifted stayed counted.

Tests: `internal/gaffer/outcome_queue_test.go` (`...WaitsForAMachineThatIsAway`, `...FoundItsMachineGoneWaitsForIt`,
`TestAPausedQueue...`), shown to fail without the check, without leaving the line and without the launch rule with
`go test -overlay`; `TestOnlyAMachineThatIsNotConnectedIsAway` and the route's refusals in `internal/api`; `factoryList`
unit test; `factory-pieces` browser suite.

**Known limits:** a launch reet is not sure started is still asked for while paused, since it may be running. After a
resume or a reconnection, work starts within about ten seconds. The pause is for the whole Factory, not one machine.
MCP cannot pause. No microVM code was changed. No real machine was disconnected to try this.
