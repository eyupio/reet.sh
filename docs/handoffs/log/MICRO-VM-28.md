## MICRO-VM-28: A Factory stage in a kept VM starts it again (16 December 2026)

Why. A Factory outcome can run in a reet microVM (FACTORY-MICROVM-1 and 2). A failed pipeline counts as finished, so
its VM can be shut down and kept with its disk while Try again is still offered; a stage then started on a VM that
is not connected and the launch went unanswered. MICRO-VM-25 made a session start boot a kept VM and MICRO-VM-27 did
the same for a run of projects; the Factory's own starter did neither. No plan file: one call.

What changed. `outcomeStarter.StartOutcomeSession` (`internal/api/gaffer_outcomes.go`) calls `wakeKeptVM` after its
checks and before it reserves the session, unless the request was already recorded (a replay). A VM that cannot be
started answers a plain error ending "No session was started.", so the stage fails with that sentence and Try again
asks again.

Rulings.

- A plain error, not `LaunchUnknown`: nothing was sent, so the Factory need not ask the same request again.
- This PR first carried its own Factory microVM choice; #1211 landed the same feature while it waited, so the choice,
  its helper and its docs were dropped in favour of that one. One review finding on that code (the plan step reading
  the machine list without VMs) is not fixed here: check the plan step in a VM by hand, since #1211 may differ.

Checked. `TestAFactoryStageInAKeptVMStartsItAgain` (seen to fail first); the related Go tests in `internal/api`.

Not checked. Nothing ran on a real VM. The whole Go suite and the browser suites are left to CI.

Left. Whether the plan step in a VM keeps the VM as the outcome's machine after the machines are read again; the
pipeline VM's own end and keep rules were not read for this change.
