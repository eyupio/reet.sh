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
`npm run build`.

Not checked. No browser suite covers the form, so the checkbox, the progress line and the machine switch after the
clone were not seen in a browser at 390 px or desktop, light or dark. Nothing ran on a real VM; the whole Go suite
is unchanged and left to CI.

Left. Try again, Send back and restoring an archived pipeline in a destroyed VM do not make a new VM (Gaffer's
machine list shows only machines, so a stage on a VM is carried on by the person starting an outcome again);
launch readiness does not count VM places; the pipeline's facts do not say in a VM.
