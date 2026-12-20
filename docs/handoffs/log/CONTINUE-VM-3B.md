## CONTINUE-VM-3B: Check VM room for pipelines added to a microVM outcome before saving them (19 December 2026)

A route of stage 3B in [the roadmap](../../roadmap.md): continuations. It resolves the rest of finding 10 of
[start-matrix.md](../start-matrix.md).

**This touches Factory microVM orchestration**, only as far as 3B needs: the check that already runs for a new outcome now also runs for
an add. Nothing changes in how a VM is made, kept, woken or ended.

Before this, `AddPipelines` (New Factory outcome's add and MCP `reet_add_pipelines`) saved pipelines for an each-in-a-VM outcome without
asking whether each could have a VM. A missing GitHub repository, too few free places, or a merge stage without a `GH_TOKEN` was found at
the first launch, which then failed. The pipeline never started on the host: FACTORY-LAUNCH-3B guards that. `addPipelinesOnce` now runs
`vmRoom` on the added pipelines before it saves them, with the same words a new plan gets. The places it counts are the added pipelines,
since the outcome's own pipelines hold their VMs already.

**Checked:** `go vet ./internal/gaffer`. `go test -race` of the outcome, VM and pipeline tests.
`TestPipelinesAddedToAVMOutcomeNeedRoomFirst` fails without the change.

**Not done:** no real VM was used. The session MCP a machine cannot take is still dropped silently (finding 11).
