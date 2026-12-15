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

After review.

- A start in a VM keeps what the person chose by hand. Moving the dialog onto the VM is a change of machine, which
  puts the model, the thinking level, the Cline source and the session kind back to their defaults; the four are
  now taken before the move and put back after the VM's project has been read. YOLO still stops, as above.
- The YOLO stop is for a start in a VM only. It had also reached a start on the machine whose repository is already a
  project with another agent of its own, and spoke of a VM there; that start goes ahead as it did before this slice.
- A desk offers no VM (`vms={false}` on the dialog): a desk shows sessions on its machines, and a session on a VM
  would have filled its new pane with "This machine was removed from reet."
- If the fleet cannot be read just after the VM is made, the dialog keeps the VM's project, and the next Start on
  the same machine and repository reads the fleet again. It used to clone again, which made a second VM.

Checked. `vmChoice` in `web/src/lib/vmHost.test.mjs`; `cloneForStart` in the new
`web/src/lib/cloneForStart.test.mjs`, with stand-ins for its two requests and the real watcher; and a new browser
suite, `web/tests/vm-start.e2e.mjs` (in `web/tests/ci-terminal-ui.txt`): at 390 and 1440 px, light and dark, the
choice with In a VM chosen, its line, no sideways scroll, the steps shown, `vm: true` sent and the session created on
the VM's id in the cloned project; and once each, On the machine (no `vm` sent), a host with no GitHub sign-in to
hand, a machine that cannot run VMs yet, a machine that says nothing about VMs, a VM without its skills, YOLO not
carried into the VM, a model, thinking level and the agent's own terminal chosen by hand and sent with the start in
the VM, a fleet read that fails once (one clone request, the session on the VM), and a start on a machine with no VMs
that never speaks of one. `web/tests/desks.e2e.mjs` has the desk's case. Each was written first and seen to fail.
`npm run check` passes, and so do `desks`, `vm-session`, `start-agent`, `start-agent-source`, `add-project-github`
and `home`. `go test -run 'VM|Clone' ./internal/api/`
passes; nothing in Go changed.

Not checked. Nothing here ran against a real VM: every answer in the suite is synthetic. How a real start reads while
a VM boots (the controller waits up to two minutes for it) has not been seen.

Left.

- Home's launch bar has no choice yet.
- A project that already has a GitHub remote is not offered a VM: only From GitHub is. The line in a project or a
  folder says to choose From GitHub. Cloning at a project's base branch waits for that.
- "VM only" machines do not exist yet, so On the machine is always offered.
- A VM made for a start is kept until the person destroys it on Machines: nothing ends it with its session yet.
- If the fleet cannot be read just after the VM is made and the person then changes the machine or the repository,
  the VM that was made is not used: it stays under its host on Machines. A lost sign-in on that read is said as
  "details could not be read".
- The dialog reads a new VM's sign-ins and models as it does a machine's, once it is the machine: when no agent is
  installed in the template that is said then, after the VM exists, and when the chosen one is missing but another
  is there, the other is started without a word.
- In both stops the VM's project reads "machine not ready" in the Project picker, and it stays in later pickers as
  an option that cannot be chosen: a VM's temporary project is not swept, and no picker knows a VM.
- "A VM needs a repository on GitHub. Choose From GitHub to start in one." shows before anything is chosen, and for a
  project that is itself a repository on GitHub; the option is called "A repository from GitHub…".
- The Runs choices are 36 px tall on a coarse pointer, as the Approvals choices they copy are.
- In a VM is refused when the host itself cannot clone from GitHub, though the controller does not ask that of it.
- Two shared sentences are wrong for a VM (a start that was not heard, a clone that was lost): they say to add it
  again, which would make a second VM.
- The button reads "Cloning…" while the line says the VM is starting.
- Closing the dialog while a VM is being made does not stop it: the VM and its project still appear.
