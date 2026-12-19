## FACTORY-LAUNCH-3B: Factory stages resolve like every other start, and a microVM pipeline never starts on the host (19 December 2026)

A route of stage 3B in [the roadmap](../../roadmap.md). It resolves the Factory half of finding 9 of
[start-matrix.md](../start-matrix.md), and adds the explicit guard that finding 10 asks for.

**This touches Factory microVM orchestration**, only where 3B's rule needs it: a required microVM that cannot start must never fall
back to the host. It adds one check to `runOutcomeSession` and changes nothing in how a VM is made, kept, woken or ended.

- **Factory launches.** `outcomeStarter.StartOutcomeSession` resolves through `resolveSessionStart`, as Start an agent and Gaffer's tool
  do. Its own project check and worktree call are gone. What changes is the destroyed-VM refusal: a stage on a destroyed VM is now refused
  with "… was destroyed …". Before, it was answered "terminal machine is reconnecting; retry after it reconnects", an uncertain launch the
  loop would wait on. A stage's model and effort were settled when the outcome was planned, so nothing is filled in here.
- **No host fallback.** `runOutcomeSession` reads the machine from `MachineFor`, which answers the outcome's own machine when a pipeline
  has no ready VM. A pipeline of an each-in-a-VM outcome reached that without a VM by one path. Its launch was recorded and never sent
  (`UnsureRequest`), so `prepareVM` was skipped. The launch then went to the host's folder.
  `TestAPipelineWithoutItsVMNeverStartsOnTheMachine` shows it did: both pipelines launched in `/work/billing`. Now such a pipeline fails
  with "Not started: this pipeline works in a microVM of its own and has none ready, so it was not started on the machine itself", and
  nothing is sent. Nothing ordinary makes that record without a VM, so this was latent, but nothing stopped it either.

**Checked:** `go vet ./internal/api ./internal/gaffer`. `go test -race` of the Factory, outcome, VM, pipeline and stage tests in both
packages. The two new tests fail without their change.

**Not done:** `AddPipelines` still checks VM room at the first launch rather than before saving (the rest of finding 10). The session
MCP a machine cannot take is still dropped silently (finding 11). No real VM was used. MicroVM provisioning, images, networking, fencing
and wake were not touched.
