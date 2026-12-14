## MICRO-VM-4: a machine tells its controller whether it can host VMs, and Machines shows it (14 December 2026)

Why. The fourth slice of part 1 of `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md` ("What a machine
can do"), and the first that reaches the controller and the web. The plan is
`docs/superpowers/plans/2026-12-14-micro-vm-capability-report.md`. I first named this slice together with the
controller's "make a VM" operation; that moves to the next slice with enrolment, since a VM the controller cannot
talk to is of no use alone.

What changed.

- A new negotiated feature, `vm-host-v1`, and one optional field of a machine's capabilities, `vmHost`
  (`internal/terminalproto/vm_host.go`): what is missing (the machine's own sentences, 12 at most, 300 characters
  each), when the template was made, the four limits, and the names of the sign-ins its VMs are handed. The decoder is
  strict, so the field is sent only on a connection whose controller advertised the name; an older controller or agent
  never sees it.
- The controller stores capabilities as one JSON value and serves them whole, so it gained the feature name
  (`agreedControlFeatures`) and nothing else: no table, no route. The report is on `/api/v2/machines/health` and
  `/api/v2/terminal/machines` under `capabilities.vmHost`.
- The machine builds the report from what `reet agent vm status` reads (`vmHostReport` in
  `internal/scan/agent_vm.go`). Nothing while VMs are off. Settings are read at each poll, with the lock and the other
  switches; the check itself resolves the controller's name and can take seconds, so it runs apart, one at a time, and
  its answer is kept for a minute, and forgotten when VMs are turned off or the template's file changes. Until it has
  answered there is no report. A changed report is sent again without a reconnect, as a changed lock is; one that would
  not be sent (the controller did not ask, or the protocol would refuse it) is not news and sends nothing.
- Machines (`web/src/lib/MachineFleet.svelte`, `web/src/lib/vmHost.ts`): a machine's card says `Can run VMs`, with
  the template's age, the limits and the names, or `Cannot run VMs yet`, with each reason as text and the command that
  gives the same list. Only while the machine is connected: a machine that is away cannot say what is true now.
- The reason for a missing template now ends `reet agent vm prepare makes one.`, on the card and in
  `reet agent vm status` alike.

Decided on the way, and open to being changed.

- The report does not say which agents the template holds. Nothing records what `prepare` installed; the choice at
  start (part 2) is the first reader, and should add a record at `prepare` and a field here. The decoders are strict,
  so that field needs a feature name of its own, as any field added to `vmHost` after this ships does. Tightening
  `VMHost.Valid()` later would make stored records unreadable; loosen only.
- No **Refresh template** button yet. The card shows the template's age and, with none, the reason that names it.
- A report the protocol would refuse is left out and the connection carries on.
- The MCP machine list does not carry the report.

Checked. Unit tests: the report's bounds (a 13th reason, an empty or long or two-line reason, a limit of 0, a name in
small letters or holding a value, names out of order, 17 names); capabilities with a report refused without the
feature, taken with it, read back through `Validate()` as a stored record is, and through a strict decode; the
controller serving the report with a machine's health and advertising the feature (the exact list is pinned in
`TestPrivateControlAdvertisesWorktreeBesideLaunch`); the agent sending the report only to a controller that asked,
dropping one that is not valid, sending a changed one again and an unchanged one not; the machine's report matching
its settings, never holding a value, not waiting for a check that blocks, forgetting its answer while VMs are off and
asking again when the template changes. In a browser
(`web/tests/machine-vm-host.e2e.mjs`): both states and neither, at 390 px and 1440 px, light and dark; a reason that
is markup is shown as text and runs nothing; nothing is wider than the page; a machine that is away shows no report.
The suite is in `web/tests/ci-terminal-ui.txt`, so CI runs it. One fresh review of the whole branch: no critical
finding; five fixed, each with a test seen to fail first.

Not checked. No real machine with VMs on was connected to a real controller here: each half is tested against the
protocol, and the whole path waits for the owner's machine. Nothing here needs KVM.

For the owner, on the machine with KVM, once the controller and the machine both run this: `reet agent vm on`, then
open Machines. Within about ten seconds the card should say `Can run VMs` with the template's age, or list what
`reet agent vm status` lists. `reet agent vm off` should take the line away again.

Known and left. A report can lag its machine by up to a minute after a program is installed or a group joined, since
the check's answer is kept that long; settings (on, off, limits, sign-in names) and a new template show within
seconds, and the card is gone for those seconds while the new template is checked. The template's time is its file's,
so a template copied into place shows the copy's time. A reason longer than 300 characters (a home path of about 250
or more) costs the whole report, and the card then looks as if VMs were off; nothing logs it. The check's name lookup
has no deadline of its own. The report's bounds are written in both `terminalproto` and `vmhost` with no test tying
them, and no test covers the second check a minute on. What MICRO-VM-1 to MICRO-VM-3
left still stands.

Next. The controller's "make a VM" operation together with enrolling the VM as a child of its host; then ending,
keeping and showing VMs. A subscription login's access token is a separate spike.
