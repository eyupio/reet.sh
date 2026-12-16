## MICRO-VM-22: a VM that holds work is shut down, kept and started again (15 December 2026)

Why. A VM whose clone has work that is not on GitHub is never destroyed, which is right, but it also ran for good:
it held the machine's memory and one of its VM places until somebody destroyed it by hand, work and all. The second
half of "Ending one" in `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`. The plan is
`docs/superpowers/plans/2026-12-15-micro-vm-kept.md`.

What changed.

- Protocol (`internal/terminalproto`): feature `vm-again-v1`. `VMMake.Again` starts a VM that exists from its disk
  and never makes one; `VMEndResult.DiskBytes` is the kept disk's size; `Capabilities.VMAgain`. Each travels only
  where the feature was agreed (`agreedControlFeatures`, the agent's advertised list, `bodyFeatureError`).
- Machine (`internal/scan/agent_vm.go` `vmAgain`): refuses while VMs are off or the machine is locked, says "This
  machine has no VM called NAME.", answers at once for one that is running, and otherwise starts it and hands it the
  sign-ins again. A VM that does not take them is shut down again. A keep answers with the disk's size.
- Store (`internal/store/store_sync_control.go`): `kept_at`, `kept_because`, `kept_bytes` on a VM's record, with
  `MarkVMKept` and `ClearVMKept`. They are in the sync state as `keptAt`, `keptBecause`, `keptBytes`.
- Controller (`internal/api/folder_projects_temporary.go`): the clean-up that finds a VM's clone not removable now
  times how long nothing has used the VM. After `temporaryGrace` (30 minutes) it sends `VMEnd{Keep: true}`, marks the
  VM kept with the clone's sentence, writes event `vm-keep` and adds "reet shut NAME down and kept its disk. Start it
  again on Machines." to the project's sentence. A kept VM found answering again is un-kept.
- `PATCH /api/v2/sync/agents {"id", "action": "start"}` (`internal/api/sync_control.go`): only for a kept VM, with
  the access a destroy needs. It asks the host with `VMMake{Again: true}`, clears the kept mark, writes `vm-start`.
  What the host refuses comes back as a 409 with a sentence that names `reet agent vm start NAME` where that helps.
- Machines (`web/src/lib/MachineFleet.svelte`, `vmsOf` in `web/src/lib/vmHost.ts`): a kept VM's row says **kept**
  with the size and the reason beneath, and has **Start it again**. **Destroy…** names the reason in its question.
- `docs/reet-microvms.md` has the section "A VM that holds work is kept".

Rulings.

- The 30 minutes are counted in the controller's memory from the clean-up's first look that found the VM idle. A
  controller restart starts the count again, so the wait only gets longer. Cost if wrong: a VM runs up to 35 minutes
  longer after a restart.
- Only an answer about the clone itself shuts a VM down (not removable, or it exists). Busy, timed out, failed and
  denied say nothing about the work, so the VM is left as it is and asked again.
- A keep whose answer was not heard still marks the VM kept, with no size: the host most likely did shut it down,
  and the next look that finds the VM answering takes the mark off. Cost if wrong: a running VM reads "kept" for up
  to five minutes.
- `MarkVMKept` and `ClearVMKept` answer `store.ErrUnknownMachine` for anything that is not a live VM of the account,
  as the other VM writes do.
- **Start it again** is for kept VMs only. A VM stopped on the machine by hand, or by the machine restarting, is not
  marked and is started on the machine. Cost: a second way to be stopped that the page does not explain.
- The web does not read `vmAgain`: the button is always there for a kept VM, and a host that cannot do it is named
  by the refusal's sentence. No `Capabilities.vmAgain` type was added for a field nothing reads.
- The size is shown in GiB by the page's existing `bytes`, as the card's other sizes are.

Checked. `go test` for `terminalproto`, `terminalagent`, `terminalhost`, `agenthealth`, `scan`, `terminalbroker`,
`store` and the whole of `internal/api`. `web/src/lib/vmHost.test.mjs`; `web/tests/machine-vm-host.e2e.mjs` (a kept
VM at 1440 px light and 390 px dark: the row, 44 px targets, the refusal's sentence, started again, the destroy
question), `machines-fleet` and `vm-start` on a built UI. `npm run check`. Each new test was seen to fail first.

Review. One fresh reviewer read the branch and found nothing critical. Fixed, each with a test seen failing first:

- A session that came and went between two looks did not restart the wait, so a VM could be shut down a minute
  after it was used. The wait now also restarts when the newest session on the VM has changed (`newestSessionOn`).
- A VM that was away (its host restarted, or it was stopped by hand) kept counting as idle, so it was shut down
  within five minutes of being started on the machine. A VM that cannot be reached is no longer idle.
- Nothing pinned who may start or destroy a VM. `TestStartingAndDestroyingAVMNeedABrowserSession` does, for an API
  token and for another site's address; with the check taken out it fails.
- A destroyed VM's idle entry is forgotten, the comment on `keptAt` says milliseconds, and the docs no longer claim
  a locked machine's sentence names the start command.

CI. The `phone-gaffer` check failed twice in `web/tests/account.e2e.mjs`, and `main` fails the same way on a local
build: the test asked for the one `status` element straight after the page drew, while the boot shell's own empty
status line (`#boot-slow`) is still there for the 400 ms of its fade, and two matches fail at once without a retry.
The test now names the notice by its words. Nothing in the product changed for it.

Not checked. Nothing ran on a real VM: this container has no KVM. The Go tests drive the machine side through its
seams (`vmHostFor`, `vmServe`) and the controller through a fake machine.

Left.

- Start flows, the projects bar, desks and the Sessions screen still read a project on a kept VM as "machine not
  ready". Continue on such a project's chat should start the VM again; it does not yet.
- Activity has no sentence for `vm-keep` and `vm-start`.
- From the review, not fixed: a host whose link drops after it was asked to keep a VM is not counted as unheard,
  so the VM may be down and unmarked; the project's sentence still says "kept" for up to five minutes after Start
  it again; un-keeping a VM found running writes no event; `vmAgain` passes the enrolment function, so a kept guest
  that asked to enrol again would be given a code; a keep for a VM the host does not have answers success; the Start
  button shares the class `vm-destroy`; the browser suite checks for no sideways scroll only after the kept row is
  gone; `newestSessionOn` reads the account's first hundred sessions.
- Kept VMs have no age limit and no count limit: disks stay until the person destroys them.
- The `offline (native)` check failed once more on the pull request before this one, on the sessions page's Gaffer
  title; `docs/handoffs/flaky-tests.md` has the second sighting.
