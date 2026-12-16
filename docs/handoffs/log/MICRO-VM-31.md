## MICRO-VM-31: a VM check that hangs says so (16 December 2026)

Why. On the owner's machine the Machines card stayed on "Cannot run VMs yet: it is still checking" for over ten
minutes while `reet agent vm status` on the same machine answered "Ready" at once. The running agent's check never
answered, so its report never changed, and nothing on the page said why. No plan file: one change.

What changed. `vmhost.CheckWithin(e, wait)` (`internal/vmhost/check.go`) is `Check`, but a check that has not finished
in `wait` answers with a plain reason: it did not finish in N seconds, and `reet agent vm status` runs it again. The
agent's check (`vmCheck`) uses it with 20 seconds. The controller-name lookup in `LocalEnv` now has its own 10 second
limit (it had none). Test: `TestCheckWithinGivesAReasonWhenTheCheckHangs`.

Rulings.

- The cause on the owner's machine is not known. The name lookup is the one step in the check that can wait on the
  network, so it is the likely one, but a hung lookup in the CLI would have hung `vm status` too, and it did not. The
  change makes the report say that the check did not finish, which turns a silent stall into a reason the owner can
  send back.
- The report still does not wait for its check (`TestTheVMReportDoesNotWaitForItsCheck`).

Checked. The new test; the `vmhost` and `scan` packages.

Not checked. Nothing ran on the owner's machine, and the stall was not reproduced here.

Left. If the card says the check did not finish, find which step: the agent's service may see a different network or
file system than the owner's shell.
