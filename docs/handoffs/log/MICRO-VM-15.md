## MICRO-VM-15: the choice to start an agent in a VM (15 December 2026)

Why. Part 2 of `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`: "Start an agent and Home's launch bar
gain one choice when the chosen machine can host VMs". The controller could already make a VM and clone a repository
into it (MICRO-VM-10), a VM's clone could use the sign-in it was handed (MICRO-VM-11), and a session on a VM says so
wherever it is listed (MICRO-VM-14). Nothing in the browser asked for any of it. The plan is
`docs/superpowers/plans/2026-12-15-micro-vm-start-choice.md`.

What changed. The web client only.

- `vmChoice` (`web/src/lib/vmHost.ts`) says what Start an agent shows for a machine: nothing when the machine says
  nothing about VMs; its first reason when it cannot run them yet; that it needs a newer reet when it cannot both
  make a VM and end one (the controller refuses a start there); that a VM needs a repository on GitHub when the start
  is in a project or a folder; and otherwise the choice, with a line that also says what it costs when the host hands
  its VMs no `GH_TOKEN`.
- Start an agent (`web/src/lib/StartAgentDialog.svelte`), From GitHub, shows "Runs: In a VM / On the machine" under
  the machine, with In a VM chosen. It is the Approvals group's markup and styles.
- `cloneForStart` (`web/src/lib/cloneForStart.ts`) takes `vm`: it sends `vm: true`, never reuses a project already
  on the machine, and words each step the controller reports (`vmStageLine`): "Starting a VM on HOST…" for making it
  and waiting for it, "Cloning REPO in the VM…", "Fetching skills…". A failure is the controller's sentence, which
  names the step; nothing falls back to the host.
- When the clone is done the dialog reads the VM from `terminalFleet` and uses it as its machine for that start
  only: the picker shows it as one extra, chosen option named as a session on it is ("HOST · in a VM"). No picker
  offers a VM otherwise.
- Two starts stop and say why, where the spec has them carry on: a VM whose skills had not arrived (the dialog
  closes on a start and has nowhere to say it afterwards), and a start chosen with YOLO (the confirmation names the
  machine and the dialog already drops it when the machine changes, so it would have quietly started a session that
  asks). The next Start uses the VM that was made and clones nothing again.

Checked. `vmChoice` in `web/src/lib/vmHost.test.mjs`; `cloneForStart` in the new
`web/src/lib/cloneForStart.test.mjs`, with stand-ins for its two requests and the real watcher; and a new browser
suite, `web/tests/vm-start.e2e.mjs` (in `web/tests/ci-terminal-ui.txt`): at 390 and 1440 px, light and dark, the
choice with In a VM chosen, its line, no sideways scroll, the steps shown, `vm: true` sent and the session created on
the VM's id in the cloned project; and once each, On the machine (no `vm` sent), a host with no GitHub sign-in to
hand, a machine that cannot run VMs yet, a machine that says nothing about VMs, a VM without its skills, and YOLO not
carried into the VM. Each was written first and seen to fail. `npm run check` passes, and so do `vm-session`,
`start-agent`, `start-agent-source`, `add-project-github` and `home`. `go test -run 'VM|Clone' ./internal/api/`
passes; nothing in Go changed.

Not checked. Nothing here ran against a real VM: every answer in the suite is synthetic. How a real start reads while
a VM boots (the controller waits up to two minutes for it) has not been seen.

Left.

- Home's launch bar has no choice yet.
- A project that already has a GitHub remote is not offered a VM: only From GitHub is. The line in a project or a
  folder says to choose From GitHub. Cloning at a project's base branch waits for that.
- "VM only" machines do not exist yet, so On the machine is always offered.
- A VM made for a start is kept until the person destroys it on Machines: nothing ends it with its session yet.
- If the fleet cannot be read just after the VM is made, the dialog says where the VM is and starts nothing; pressing
  Start again there would make another VM.
- The dialog reads a new VM's sign-ins and models as it does a machine's, once it is the machine: an agent that is
  not installed in the template is said then, after the VM exists.
- Closing the dialog while a VM is being made does not stop it: the VM and its project still appear.
