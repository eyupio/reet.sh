## MICRO-VM-28: A Factory outcome in a microVM (16 December 2026)

Why. Part 3 of the design: the Factory could not run in a VM at all. The Gaffer engine already works on any project's
machine, a VM included (a VM is a machine row, `temporaryInUse` already counts an unfinished outcome, and a kept VM
or a destroyed one is handled where a session starts), so the smallest complete slice is the choice at the start.
No plan file: one web form change.

What changed.

- New Factory outcome, From GitHub: when the chosen machine can host VMs, **Run it in a reet microVM** (a VM-only
  machine has it ticked and fixed). Planning clones through `cloneForStart(..., { vm: true })`, then reads the fleet so
  the form knows the VM as the outcome's machine, its agents and readiness. `inVMFor` (`web/src/lib/vmHost.ts`) is
  the rule, with a unit test. The clone machine list leaves VMs out.

Rulings.

- One VM for the whole outcome, not one for each pipeline as the design says. Pipelines already have their own
  worktrees, and changing which machine a pipeline runs on touches `o.AgentID` across the engine. What a VM adds
  over a worktree is isolation from the host, which this gives; isolation between the pipelines is the worktree's,
  as today. Cost if wrong: one pipeline can read another's files in the VM.
- Only From GitHub, as every VM start: a saved folder has no repository for the VM to clone.
- Launch readiness does not count VM places, and an outcome started over MCP follows no default: both are left.

Checked. `vmHost.test.mjs` (`inVMFor`; written with the helper, not seen to fail first); `npm run check`;
`npm run build`; `tests/gaffer-outcome.e2e.mjs` with a new case (the box is offered and unticked, ticking it sends
`vm: true`, and the plan is made in the VM's project), at 1440 px light and 390 px dark.

Not checked. The progress line while the VM is made and the machine switch after it were not looked at by eye.
Nothing ran on a real VM; the whole Go suite is unchanged and left to CI.

Left. Try again, Send back and restoring an archived pipeline in a destroyed VM do not make a new VM (Gaffer's
machine list shows only machines, so a stage on a VM is carried on by the person starting an outcome again);
launch readiness does not count VM places; the pipeline's facts do not say in a VM.

Review. One fresh reviewer (not the usual one: its model was at its limit) found one critical and three important
problems, all fixed.

- Critical: the plan step read the machines again with a list that has no VMs, so the outcome lost its machine and
  Approve stayed blocked as "not connected". Every machine read in the form now reads the fleet and adds the VMs the
  account's projects are on (this also lets an existing VM project be chosen). The browser case now goes through the
  plan step and checks Review stays enabled across the re-reads; the new assertions were not seen to fail on the old code.
- A Factory stage started in a kept VM now starts it again first (`TestAFactoryStageInAKeptVMStartsItAgain`, seen to
  fail first). A failed pipeline counts as finished, so its VM can be kept while Try again is still offered.
- The form stays busy until the fleet is read, so a second press cannot make a second VM.
- The hint under the repository says a microVM is made, not a clone on the machine.

Not fixed. The 30-minute grace for a temporary project starts at the clone: a plan open for longer, or a draft left
paused, can have its VM removed before Approve, and Approve then says to choose a project. A VM that gets no GitHub
sign-in cannot push, which an outcome's merge stage needs, and the form only says so in its line. The form does not
say when the VM's skills had not arrived. The checkbox's accessible name includes the whole line.
