## MICRO-VM-21: a guided VM set-up, asked about at install, and "VMs off" on Machines (15 December 2026)

Why. Turning VMs on took three commands that each stopped without saying what came next: `on` said a template was
missing, `prepare` built one with no agent in it and said only that it was ready, and a mistyped `prep` answered
with the whole usage. Nothing at install mentioned VMs, and Machines said nothing of a machine with VMs off, so
nobody could see that the choice existed or how to make it. The plan is
`docs/superpowers/plans/2026-12-15-micro-vm-opt-in.md`.

What changed.

- `reet agent vm setup` (`internal/scan/agent_vm_setup.go`) asks about four steps in turn and runs the commands
  that exist: the machine's own check (it stops there, with what to fix), turning VMs on, the template built with
  Claude Code, and the sign-ins `ANTHROPIC_API_KEY` and `GH_TOKEN`. A step that is done says so and asks nothing.
  Without a terminal it changes nothing and fails with the same steps named as commands.
- `OfferVMHostSetup` asks once whether to run it: at the end of `reet agent enroll` and `reet agent terminal setup`,
  and from `scripts/install.sh` (`reet agent vm setup --offer`) once sessions were turned on. Enter is no. It says
  nothing off Linux, with terminal access off, or with VMs on already; without a terminal it prints one line. Its
  failure never fails the caller.
- `on`, `prepare` and `status` end with `vmNext`: the set-up while VMs are off or something is missing, else what a
  VM would lack (no agent in the template, no sign-in for Claude Code, no GitHub token) and a Ready line.
- `prepare` keeps which agent it put in the template (`vmSettings.TemplateAgent`: `claude`, `none`, or empty for a
  template made before this). Nothing is claimed about a template whose agent is not known.
- A mistyped command is matched by prefix: `reet agent vm prep` says "Did you mean prepare?".
- Machines (`web/src/lib/MachineFleet.svelte`, `vmHostOff` in `web/src/lib/vmHost.ts`): a connected machine that
  says `vmEnd` and sends no VM report has VMs off. Its card says **VMs off** and, under **How to turn on**, the
  set-up command and the same by hand. Off Linux it says **No VMs: they need Linux**. **Cannot run VMs yet** now
  names the set-up. Start flows still say nothing about a machine with VMs off.
- No protocol change. So that "no report" means off and nothing else, `vmHostReport` no longer says nothing while
  its first check runs (after the agent starts, VMs are turned on, or the template changes): it reports the one
  reason "It is still checking whether it can run VMs." with the limits.
- `docs/reet-microvms.md` is the page of instructions; the command reference names `setup`.

Checked. `internal/scan/agent_vm_setup_test.go` drives the set-up with typed answers: a fresh machine, a machine
that cannot, a decline, everything done already, a template with no agent, no terminal, input that ends, and the
offer's three cases. `agent_vm_test.go`: the next-step lines, the template's agent, the correction, the checking
report. `scripts/install_test.go`: the installer runs the offer only where sessions were turned on.
`web/src/lib/vmHost.test.mjs` and `web/tests/machine-vm-host.e2e.mjs` (off at 1440 px light and 390 px dark, with
the disclosure's 44 px target; a machine off Linux; a machine that says nothing). Each new case was seen to fail
first. `go test ./internal/scan ./scripts ./internal/agenthealth ./internal/cliui`, `npm run check`.

Rulings.

- No new protocol feature for "VMs off". A machine's `vmEnd` already says its reet has the VM code with terminal
  access on, so its silence about hosting is the answer. If wrong: a machine whose enrolment file cannot be read
  for a moment reads as off until the next read.
- The set-up without a terminal fails, as `reet agent terminal setup` does, where the plan first said it would
  print the steps and succeed. Automation that calls it learns at once that nothing was done.
- The set-up offers `ANTHROPIC_API_KEY` for Claude Code and not a subscription token: a handed API key is the
  sign-in that has run in a VM. A machine that already hands `CLAUDE_CODE_OAUTH_TOKEN` is not asked.

Left.

- Nothing here ran against a real VM: this container has no KVM. `prepare` and the check are replaced in the tests.
  On a real machine, run `reet agent vm setup` once through.
- The set-up does not install qemu or passt. It prints the Debian and Ubuntu command; other systems get the
  check's own sentences.
- The commands the set-up runs print unindented under its steps.
- Machines says nothing about VMs for a machine with terminal access off. Its card already says how to turn
  terminal access on, and the VM set-up says that it is needed.
- The set-up builds the template with Claude Code only. Anything else still goes through
  `reet agent vm prepare --setup FILE`.
