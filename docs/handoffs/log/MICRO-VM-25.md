## MICRO-VM-25: A start on a kept VM starts it again (16 December 2026)

Why. The design's "Carrying on after a VM is gone" says a kept VM is started again when work carries on there
(`docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`). Until now only **Start it again** on Machines
did that, and **Continue** on a session in a kept VM was greyed out. No plan file: one helper and two callers. The
other half of that paragraph, a new VM for a destroyed one, is its own slice.

What changed.

- `(*server).wakeKeptVM` (`internal/api/sync_control.go`): for a kept VM it asks the host to start it
  (`startKeptVM`, as the Machines button does), waits up to `vmConnectWait` for the VM's own agent, and then clears
  the kept mark and records `vm-start` with `because`. Anything that is not a kept VM answers at once.
- `terminalCreate` calls it last, after the project checks and just before the session is asked for, so a start
  refused for its project boots nothing. It answers 409 `vm_not_started` with the host's sentence when the VM
  cannot start. Continue, a new session and a backlog item's start all go through there.
  `gafferStartAgentSession` calls it after its own checks, which read the VM's last report.
- `GET /api/v2/terminal/machines` marks a kept VM `kept`. The session page no longer greys **Continue with history**
  out for one, and gives the request 60 seconds as it does a chat's.

Rulings.

- The wait is the request's: a browser that gives up stops the wait. The VM is called kept until its agent is
  back, so asking again asks the host again (it answers at once for a VM that runs) and waits again, and Machines
  still offers **Start it again**. Cost if wrong: Machines says kept for a VM that is booting.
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

Review. One fresh reviewer read the branch: nothing critical; access is no wider than before (the session route's
guard is stricter than the Machines button's). Two important findings, both fixed.

- The kept mark was cleared before the VM connected, so a VM that booted slowly was left "running, not kept, not
  connected": the retry did not wait, Continue greyed out, and Machines offered only Destroy. The mark is now
  cleared once the VM is back (`TestAKeptVMThatHasNotConnectedYetIsStillKept`, seen to fail first).
- The first test did not pin that the session goes on. It now checks the session was asked for.

Also done from the minor findings: a destroyed VM is never listed as kept, Gaffer's wake runs after its checks, and
its sentence ends "No session was started."

Minor findings left as they are.

- What the broker itself refuses (the account's session limit, a launch it will not send) is found after the VM
  is booted. Nothing is lost; the VM is kept again after about 30 minutes.
- `vm-start` is recorded with the source `ui` when Gaffer caused it.
- A resend of a create recorded long ago, on a VM kept since, boots the VM to answer with the ended session.
- The browser gives up at 60 seconds and then says the continuation may have started, while the server may still
  be waiting for the host.
- Two starts at once: the second is told the host is busy. No test covers it, the deadline sentence or Gaffer's wake.
- `TestAStartElsewhereStartsNoVM` is a guard that passed before the change too.
