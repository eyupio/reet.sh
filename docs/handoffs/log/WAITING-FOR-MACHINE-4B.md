## WAITING-FOR-MACHINE-4B: A failure on a machine that is away waits for it (20 December 2026)

Stage 4B, third slice, in [the roadmap](../../roadmap.md) and [stage-4.md](../stage-4.md). A pipeline that failed because its
machine could not be reached showed as "Failed" with "Try again", which could only fail again while the machine stayed away.

`factoryItems` (`web/src/lib/factory/factoryList.ts`) now takes the machines known not to be connected, by agent id, and a failed
pipeline whose machine is one of them is its own kind of item, `unavailable`: "Waiting for <machine>", waiting, counted in Home's
summary as "waiting for a machine", saying the machine is not connected and that Try again is offered once it is back, followed
by the pipeline's own note. It has no action but Details; the detail offers no Try again either. The machine is the one the
controller would start the next stage on (`machineOf`, as `MachineFor`): the pipeline's microVM once it is ready, else the
outcome's machine. Home (`whatWaits`, from the health report it already reads) and the Factory page (from the same report) pass
the machines that are away; where the health report cannot be read, or a machine has no state (a VM named only from the
sessions), nothing is taken to be away. Once the machine reports again the pipeline is "Failed" with its note and Try again, as
before. An uncertain launch is still "Not sure it started" (UNCERTAIN-LAUNCH-4B), whatever its machine.

The "retryable" half of the slice was already there: a failure on a reachable machine shows its note (the reason) and Try
again. No server change.

Tests: `whatWaits.test.mjs` (disconnected, connected, no state, and a ready microVM that is reachable while the outcome's
machine is away); the summary in `homeWaiting.test.mjs`; a `home-waiting` browser case at 1440 light and 390 dark with the
machine disconnected (chip, reason, no button, Details link, no sideways scroll) and at 1440 dark connected (Failed, the note,
Try again). Each fails without the change.

**Not done:** an uncertain launch on a machine that is away still offers Check the machine, which then says the machine has not
answered. No real machine. No microVM code changed; the microVM is only read to choose which machine a pipeline waits for.
