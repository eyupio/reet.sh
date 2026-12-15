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

Review. One fresh reviewer read the branch and ran it under a pseudo-terminal. Fixed from it, each with a test seen
to fail first:

- `on` and `status` called a machine with terminal access off "Ready". `vmNext` now says terminal access is off.
- A sign-in that was not kept (Enter at the hidden prompt) ended the set-up with a bare error. It is now said and
  the set-up carries on. A template build that fails says how to carry on.
- The installer waited at the new question in an unattended install that had a terminal. An install handed its
  code or token by the environment (`REET_ENROL_CODE`, `REET_TOKEN`) is now told in one line and not asked, and
  both install pages say so, with `REET_NON_INTERACTIVE=1`.
- A reet from before the question (the script is newer than a pinned or not yet published binary) printed its
  usage error mid-install. The installer no longer shows it.
- The sign-in questions read as the place to paste a key, where an answer is shown. They now ask to "Hand each VM".
- Tests added for the installer cases above and for a machine that is not connected and sent no report (it is not
  said to have VMs off).

Rulings.

- No new protocol feature for "VMs off". A machine's `vmEnd` already says its reet has the VM code with terminal
  access on, so its silence about hosting is the answer. If wrong: a machine whose enrolment file cannot be read
  for a moment reads as off until the next read.
- The set-up without a terminal fails, as `reet agent terminal setup` does, where the plan first said it would
  print the steps and succeed. Automation that calls it learns at once that nothing was done.
- The set-up offers `ANTHROPIC_API_KEY` for Claude Code and not a subscription token: a handed API key is the
  sign-in that has run in a VM. A machine that already hands `CLAUDE_CODE_OAUTH_TOKEN` is not asked.
- `reet agent vm setup` turns VMs on at Enter (step 2 defaults to yes): running the command is the ask, as
  `reet agent vm on` asks nothing. The question at install, enrolment and terminal set-up needs a typed yes.
- The offer's two call sites in `reet agent enroll` and `reet agent terminal setup` have no test: the offer is
  silent there unless the terminal set-up before it finished, which needs a real terminal and native services.
  If wrong: a refactor drops the question from those two commands and no test says so; the installer's is tested.

Left.

- From the review, not done: the offer asks before it checks the machine, so a machine without KVM is asked and
  then told it cannot; a template built with `--setup FILE` and no `--agent` is said to have no agent that reet
  installed, with a rebuild named; "with Claude Code in it" is read from the settings, not the template file; a
  machine handing another Claude sign-in is still told Claude Code is not signed in; the checking report reads
  "Cannot run VMs yet" for the few seconds it lasts, and an agent from before this branch with VMs on reads "VMs
  off" for as long; a reason over 300 characters drops the whole report; the set-up on a machine that is not
  enrolled prints the file error; input that ends says "no defaults saved" and "What was answered is kept"
  together; `reet agent vm enable` and transposed letters get no correction; "VM set-up paused" names the resume
  command twice.

- Nothing here ran against a real VM: this container has no KVM. `prepare` and the check are replaced in the tests.
  On a real machine, run `reet agent vm setup` once through.
- The set-up does not install qemu or passt. It prints the Debian and Ubuntu command; other systems get the
  check's own sentences.
- The commands the set-up runs print unindented under its steps.
- Machines says nothing about VMs for a machine with terminal access off. Its card already says how to turn
  terminal access on, and the VM set-up says that it is needed.
- The set-up builds the template with Claude Code only. Anything else still goes through
  `reet agent vm prepare --setup FILE`.
