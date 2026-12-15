## MICRO-VM-9: destroy a VM from Machines (14 December 2026)

Why. The ninth slice of part 1 of `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`. A controller can
ask a machine for a VM (MICRO-VM-8) and nothing could ask it to remove one, so a session start that fails after its
VM exists would have left the VM for the owner to find. This comes before sessions in VMs for that reason, and so the
owner can try it on a real machine now. The plan is `docs/superpowers/plans/2026-12-14-micro-vm-destroy.md`.

What changed.

- A new request, `vm_end`, under its own feature name `vm-end-v1` (`internal/terminalproto/vm_end.go`). It names a
  VM and says whether to keep its disk (`keep`: shut down) or not (destroy). The answer, `vm_end_result`, is empty
  when the VM is ended or was not there, and otherwise carries the reasons `vm_make_result` has. Nothing sends `keep`
  yet.
- A machine offers it (the capability `vmEnd`) to a controller that knows the name, with terminal access on, when
  its agent has the VM code. It does not need VMs to be on: off stops new VMs, not the ending of old ones. A locked
  machine ends no VM for its controller, either way: its gate refuses the request, and the work reads the lock again
  before a destroy (`internal/agenthealth/agent.go`, `vmEnd` in `internal/scan/agent_vm.go`).
- The handler shares the machine's one VM slot with making one, and holds it until the work returns: a delete
  cannot be stopped, and no VM is made beside one (`internal/terminalagent/conn_vm.go`). It answers `timed_out` at
  2 minutes.
- The controller: `Broker.EndVM` (`internal/terminalbroker/vm_end.go`, 2 minutes 15 seconds), and
  `PATCH /api/v2/sync/agents` with `{"id": a VM's id, "action": "destroy"}` (`destroyVM` in
  `internal/api/sync_control.go`). It asks the VM's host to destroy the VM by its own name. Only when the host says
  it is gone is the record removed (as a revoke removes it), the VM's connection cut and the event `vm-destroy`
  recorded. Otherwise the record stays and the answer is 409 with a sentence: the host not connected, locked, busy,
  unable (an older reet, or terminal access off), failed in its own words, or not heard from in time. An id that is
  not one of the account's VMs is 400.
- Machines: **Destroy…** beside each VM under its host, with the page's own confirmation
  (`web/src/lib/MachineFleet.svelte`).

Checked. Tests at each layer, each written first and seen to fail: the two bodies and the capability
(`internal/terminalproto/vm_end_test.go`); negotiation, the capability without VMs on, the gate, and a locked machine
ending no VM (`internal/agenthealth/vm_end_test.go`); the handler's feature, consent, answer and the slot shared with
making one (`internal/terminalagent/vm_end_test.go`); the work against the shell-script VMs
(`internal/scan/agent_vm_test.go`): destroyed with its disk and its mark, shut down with its disk kept, a VM that is
gone, a locked machine, VMs off, a failure sentence made plain; the controller's call
(`internal/terminalbroker/vm_end_test.go`); the route (`internal/api/vm_destroy_test.go`): the host asked for the VM's
own name, the record and connection gone, the name free again, ten ways the record is kept with its sentence, and a
machine's id refused. The browser suite `web/tests/machine-vm-host.e2e.mjs` at 390 px light and 1440 px dark: cancel
asks nothing, a refusal is shown and the VM stays, a destroy removes it, the button is 44 px tall on a phone.
`machines-fleet.e2e.mjs` and `npm run check` pass. Six safeguards were switched off one at a time and each failed its
test. A fresh review of the whole branch found three things, each fixed with a test seen to fail first: a shutdown
asked of a locked machine was let past the gate and then refused further in, so now both forms are refused at the
gate; a connected host that never answered was worded as not connected; and so was a connected host with terminal
access off. The pull request's own review found one more, fixed the same way: a destroy can wait up to fifteen seconds
for its turn behind a start, and a lock taken in that wait did not stop it. The lock is now read again once the
destroy has the machine's VMs to itself (`DestroyUnless` in `internal/vmhost`, as a start already does).

Not checked. No real VM: nothing here has KVM, so no disk was deleted by this path outside the shell-script VMs.

Known and left.

- The record is removed, not kept marked as gone. No VM has sessions yet; the slice that starts sessions in VMs must
  keep a destroyed VM's record while its sessions' history points at it.
- Destroy takes what a terminal takes: an account signed in through the browser, from this reet's own address. A
  personal API token can revoke a machine's record and cannot destroy a VM, as it can open no terminal and clone
  nothing: it makes no machine act. So nothing destroys a VM where accounts are off, where no machine has terminal
  access either.
- A host that is gone for good cannot be asked, so its VMs' records stay until the host itself is removed, which
  removes them.
- One sentence covers "an older reet" and "terminal access off": the controller sees one capability missing for
  both.
- Nothing sends `keep`. Shutting a VM down from the controller is wired on the machine and unused.
- The host is asked on the server's own context, so a request the browser gave up on runs to its limit.
- No test proves the slot is held until a delete returns, only that ending and making share it.
- `vmEnd` trusts the wire's rule for a VM's name and does not check it again.
- "Another account's VM" is tested with an id that does not exist, not with a second account's VM.
- A destroy whose outcome is unknown (the host did not answer in time) records no event.
- The browser suite does not prove "Destroying…", the disabled buttons, or that a read-only viewer sees no button.
- A host whose agent settings cannot be read is worded as an older reet or terminal access off.
- A record whose VM was removed by hand, and whose name a new hand-made VM then took, destroys that VM: it is the VM
  the name says.
- What MICRO-VM-8 left still stands.

Next. Sessions in VMs: the controller names a VM, asks for it, waits for its agent to connect, has it clone the
repository and starts the session there, and destroys the VM when the start fails.
