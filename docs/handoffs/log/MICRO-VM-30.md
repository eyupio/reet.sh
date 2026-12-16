## MICRO-VM-30: reet agent vm setup enrols a personal-token machine again (16 December 2026)

Why. On the owner's machine a VM would not start: "Only an enrolled machine can enrol a VM". The machine had been
enrolled with a personal token, and the only help was a refusal naming three steps (Machines, a code, a command). The
owner's ruling: "the reet binary should be doing this for them", and "this is too much hard work for any user".
No plan file: one slice.

What changed.

- `vmCheck` (`internal/scan/agent_vm.go`) puts `vmPersonalToken` first when the enrolment holds a personal token, so the
  Machines card, `reet agent vm status`, and every command that checks say why a machine cannot host VMs.
- `vmSetup` (`internal/scan/agent_vm_setup.go`) notices it before step 1, says what to do in two lines, asks once, and
  runs `enrolAgain` itself: the code is typed at the existing hidden prompt (or `REET_ENROL_CODE`), local settings
  are kept and the agent restarts. Declining changes nothing.
- Tests: `TestVMSetupEnrolsAPersonalTokenMachineAgain`, `TestVMSetupChangesNothingWhenAPersonalTokenIsKept`,
  `TestACheckSaysAPersonalTokenCannotHostVMs`. `vmMachine` now has no personal token, as a VM host has none, and its
  stubs are `vmStubs`.

Rulings.

- The binary cannot mint a code itself: enrolment codes are browser-only on purpose. So it asks for the code. A flow
  where the binary shows a link and the browser approves it would need a controller change; not done.
- The service name is the default `reet`; `vm setup` has no `--service-prefix`.
- A first report that waits for its check was tried and dropped: `TestTheVMReportDoesNotWaitForItsCheck` says the
  report must not wait, and it is right (the same loop reads the lock).

Checked. The three tests, red before the change; `go vet`, the `scan`, `agenthealth` and `vmhost` packages.

Not checked. Nothing ran on the owner's machine. The Machines card that stayed on "still checking" while
`reet agent vm status` said ready was not explained: the agent re-sends its report every 5 seconds once the check
answers, and the cause was not found.

Left. The subscription-login token spike still waits on the machine starting a VM. The start flow's own error for a
personal-token machine is the controller's text; the card now says it first.
