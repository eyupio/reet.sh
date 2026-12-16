## MICRO-VM-25: A start on a kept VM starts it again (16 December 2026)

Why. The design's "Carrying on after a VM is gone" says a kept VM is started again when work carries on there
(`docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`). Until now only **Start it again** on Machines
did that, and **Continue** on a session in a kept VM was greyed out. No plan file: one helper and two callers. The
other half of that paragraph, a new VM for a destroyed one, is its own slice.

What changed.

- `(*server).wakeKeptVM` (`internal/api/sync_control.go`): for a kept VM it asks the host to start it
  (`startKeptVM`, as the Machines button does), clears the kept mark, records `vm-start` with `because`, and waits
  up to `vmConnectWait` for the VM's own agent. Anything that is not a kept VM answers at once.
- `terminalCreate` calls it last, after the project checks and just before the session is asked for, so a start
  refused for its project boots nothing. It answers 409 `vm_not_started` with the host's sentence when the VM
  cannot start. Continue, a new session and a backlog item's start all go through there.
  `gafferStartAgentSession` calls it before it reads what the machine can start.
- `GET /api/v2/terminal/machines` marks a kept VM `kept`. The session page no longer greys **Continue with history**
  out for one, and gives the request 60 seconds as it does a chat's.

Rulings.

- The wait is the request's: a browser that gives up stops the wait, the VM stays running and no longer kept, and
  asking again finds it connected. Cost if wrong: a VM runs with no session until the sweep keeps it again.
- Starting a kept VM this way needs only what starting a session needs, not the Machines page's own check: a
  session there is at least what the button allows.
- Two starts at once on one kept VM: the second is told the host is busy or the VM is already there, and can ask
  again.

Checked. In `internal/api`: the three new tests in `vm_wake_test.go` (seen to fail first), the kept-VM tests and
the Gaffer start tests; `go vet ./internal/api`; `npm run check` in `web/`.

Not checked. No browser suite covers Continue on a kept VM; the page change is two conditions. Nothing ran on a real
VM, so the boot time against the 60 seconds is the spike's 8 to 9 seconds, not a measurement here.

Left. A project run's precheck does not start a kept VM: it waits and says the machine is unavailable. The page
does not say that Continue will start the VM first. The projects bar, desks and the start flows still read a kept
VM as "machine not ready". Activity has no sentence for `vm-keep` or `vm-start`.

Review, automated. The review bot found that the wake ran before the project checks, so a start naming the wrong
project booted the VM and could hide the project's own refusal. Fixed: the wake is the last step
(`TestAStartRefusedForItsProjectLeavesTheVMKept`, seen to fail first).
