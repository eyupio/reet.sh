## MICRO-VM-27: A run of projects starts a kept VM again (16 December 2026)

Why. MICRO-VM-25 made a session started on a kept VM boot it first, and left a project run out: its precheck saw
a VM that was not connected and waited 30 seconds, then said the machine was unavailable. No plan file: one hook
and one lock.

What changed.

- `projectrun.Config.Wake` (`internal/projectrun/run.go`): when a member's machine is not connected, `precheck`
  asks for it to be woken once and then checks again. Nil keeps the old wait. The answer's sentence is not used: a
  machine that did not come back is `machine_unavailable`, as before.
- The controller wires `Wake` to `wakeKeptVM`, which now takes a lock for each VM, so two runs (or a run and a
  session start) asking at once start it once; the second finds it back.

Rulings.

- The wake sits in the precheck, which runs after the run's project and machine checks and before any create, so a
  run refused for its own reasons boots nothing.
- Members of one run on one machine already start one at a time, so a run of several projects in one VM wakes it once
  without the lock; the lock is for runs and starts that overlap.
- Cost if wrong: a VM is booted for a member the broker then refuses (the session limit); it is kept again after
  about 30 minutes, as in MICRO-VM-25.

Checked. `TestARunWakesAMachineThatIsNotConnected` (projectrun, seen to fail first), `TestARunInAKeptVMStartsItAgain`
(seen to fail without the wiring) and `TestTwoWakesOfOneKeptVMStartItOnce` (crashes without the lock) in
`internal/api`; `go vet` on both packages.

Not checked. Nothing ran on a real VM. The whole Go suite is left to CI. A retry of a run member
(`projectRunRetry`) goes through the same precheck but has no test of its own.

Left. Factory Try again, Send back and restoring an archived pipeline do not start a new VM; the projects bar,
desks and start flows still read a kept VM project as "machine not ready"; Activity has no sentence for `vm-keep` or
`vm-start`, and the wake's event says "a session was started on it" for a run too.

Review. One fresh reviewer (not the usual one: its model was at its limit) found no critical issue and six important
ones. Fixed: the wake's context ends at the member's own wait (`TestAWakeCannotHoldAMemberPastItsWait`, seen to
hang first), the check made in a slot never wakes and a paused controller never wakes, the lock is a channel a
waiter can leave when its own context ends, the connect wait also ends at shutdown, and a wake that fails is
logged with its sentence. Not fixed: `startKeptVM` still uses the controller's own context, so the host's answer
can take up to 3m15s past a member's wait (the member gives up on time, the VM still starts); waiters on a VM
that never connects each ask again; a wake is tried once per check, so a host that reconnects a moment later is
not asked again until the next Start or Retry; the failure sentence is not shown on the member; a machine that is
not a VM costs one lookup per check; `vmWakes` is not pruned. No test covers the in-slot check or a paused wake.
