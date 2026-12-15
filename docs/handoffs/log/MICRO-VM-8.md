## MICRO-VM-8: a controller can ask a machine for a VM (14 December 2026)

Why. The eighth slice of part 1 of `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md` ("Making one").
Until now only the owner could start a VM, with `reet agent vm start`. Starting a session in a VM needs the controller
to ask for one. The plan is `docs/superpowers/plans/2026-12-14-micro-vm-make-operation.md`.

What changed.

- A new request, `vm_make`, under its own feature name `vm-make-v1` (`internal/terminalproto/vm_make.go`). It names
  the VM, by the rule a host has for a name. The answer, `vm_make_result`, is empty when the VM runs, is enrolled
  under the machine and holds its sign-ins. Otherwise it gives a reason (`busy`, `denied`, `timed_out`, `failed`) and,
  with `failed`, one sentence in the machine's words, one line of at most 300 characters. Neither belongs to a
  session.
- A machine offers it (the capability `vmMake`) only to a controller that knows the name, with terminal access on,
  while it reports hosting VMs. Its gate reads VMs again at each request and answers `denied` once they are off
  (`internal/agenthealth/agent.go`). A locked machine refuses it as it refuses every kind not on its short list.
- The handler (`internal/terminalagent/conn_vm.go`) makes one VM at a time on a machine, whichever connection asked,
  and answers `busy` to a second. It tells the work to stop 15 seconds before it would answer `timed_out` at
  3 minutes, so the work removes what it made and says so itself.
- The work (`vmMake` in `internal/scan/agent_vm.go`) is what `reet agent vm start` does for a new VM: the same check,
  the same lock read when the start has its turn, the same request to the controller for an enrolment when the guest
  asks, the same sign-ins. It differs in two ways. It refuses a name the machine already has, so a VM the owner made
  or kept is never started or removed by it. And a VM that did not end up enrolled with its sign-ins is destroyed,
  whatever went wrong, the request's context ending included: its controller cannot use it, and nobody else would
  remove it. `start` shares the enrolment request and the lock refusal with it and is otherwise unchanged.
- A VM carries a mark while it is being made, a file `NAME.making` beside its directory (a name no VM can have),
  removed once the request is answered for. An agent that is restarted, updated or killed mid-make answers nobody
  and QEMU outlives it, so the agent destroys marked VMs when it starts (`vmSweepUnfinished`, from
  `terminalControl`). A VM that could not be removed keeps its mark for the next start.
- The name is checked, and the mark written, when the start has its turn and holds the machine's VMs to itself
  (the host's `Refuse` hook). Only a name with nothing under it is started: a directory the host does not list (a
  disk whose record is gone) is left alone too, and a mark is never on a VM the request did not make. This was a
  finding of the automated review of the pull request: the check used to read the list of VMs before the start had
  its turn, and the mark was written before it.
- The controller's call is `Broker.MakeVM` (`internal/terminalbroker/vm_make.go`), with 3 minutes 15 seconds to
  answer. It sends nothing to a machine that does not offer the capability. Nothing calls it yet.

Checked. Tests at each layer, each written first and seen to fail: the two bodies and the capability
(`internal/terminalproto/vm_make_test.go`); the negotiation, the capability following the machine's VMs, the gate
and the lock's list (`internal/agenthealth/vm_make_test.go`, `lock_test.go`); the handler's feature, consent, slot
and the stop before the time-out (`internal/terminalagent/vm_make_test.go`); the work, against the same shell-script
VMs the other VM tests use (`internal/scan/agent_vm_test.go`): a VM made, enrolled and handed its sign-ins; VMs off;
a machine that cannot host one; a failure sentence with control characters and 400 characters still accepted; a
name the host has, running and kept, left alone; a lock taken while the request waited; six ways a VM does not end
up enrolled, each destroyed with its disk; a controller that stops listening; the controller's call, a refusal, a
bad name, a locked machine and a late answer (`internal/terminalbroker/vm_make_test.go`); the link kept for the new
answer and the feature advertised (`internal/api`). Seven safeguards were switched off one at a time and their tests
failed: the stop before the time-out, the destroy, the name check, the lock read, the late answer's entry, the work
ending with its connection, the sweep when the agent starts. One fresh review of the whole branch: no critical
finding; two important ones fixed (a VM left by an agent that restarts mid-make; no test tied the work to its
connection), each with a test that fails with the fix switched off.

Not checked. No real VM: nothing here has KVM. Nothing sends the request outside tests, so the whole path from a
controller to a booted guest has not run once.

Known and left.

- Nothing calls `MakeVM`. The next slice (a session started in a VM) does, and should name each VM itself.
- A VM that enrolled and was then destroyed (it did not finish setting itself up, or did not take its sign-ins)
  leaves its record on the controller, as `reet agent vm destroy` does. The slice that ends VMs removes records.
- If the machine's connection ends in the moment after the VM enrolled and before the answer is sent, the VM runs
  and the controller was told the machine went offline. The same holds for a controller that gives up first, which
  the 15 seconds between the two limits are there to prevent. The start of a session should look for the VM's
  record before it treats an offline or timed-out answer as no VM.
- After `timed_out`, or a connection that ended, the slot is free while the work is still removing its VM, so a
  second request can start beside it; the host's own lock keeps the two apart. If the removal fails, the answer says
  so and the VM is still there, marked.
- A request whose connection has already ended still starts a VM and then removes it.
- A VM that stops while it is being made (the owner's `stop`, `lock --end-sessions`, QEMU dying) is said not to have
  answered, with the question about its template.
- For a few seconds after `vm on` or a new template the machine's report is not ready, and a request then is `denied`.
- The name rule is written three times (`internal/terminalproto`, `internal/vmhost`, `internal/store`).
- A machine that reports something missing still offers the capability; asked, it answers `failed` with what is
  missing. The caller should read the report first.
- What MICRO-VM-7 left still stands.

Next. Sessions in VMs: the controller names a VM, asks for it, waits for its agent to connect, has it clone the
repository and starts the session there (the project run precheck and start-by-name must read
`SyncAgentsWithVMsFor`); then sign-ins reaching a VM's sessions; then ending, keeping and showing VMs.
