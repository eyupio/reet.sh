## FACTORY-MICROVM-1: opt-in reet microVM for a Factory outcome (2026-12-16)

Why. Part 3 of `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md` was not built: a Factory outcome always
ran on the machine, and the review did not say so. This is the smallest slice that gives the choice.

What changed (web only; the controller is not touched).

- `GafferOutcome.svelte`: a **Runs** radiogroup (`On the machine` by default, `In a reet microVM`), shown only on the
  "describe it to Gaffer" way, with no work order pasted, when `vmChoice` says the chosen machine offers a VM for a GitHub
  repository. Choosing the VM has `ensureProject` call `cloneForStart` with `vm` (and `like`, the saved project, as Start
  an agent does). The page then reads the fleet for the VM, keeps it in `vmMachine`, and makes the VM's project the
  outcome's project, so everything after (crew options, readiness, the plan, the start) is the existing path on a machine
  that happens to be a VM.
- It stops and says so, as Start an agent does, when the VM lacks the chosen agent, its skills had not arrived, or YOLO
  had been confirmed for the machine (it is turned off). A VM made whose details could not be read is reused by the next
  try (`vmUnread`), never made twice.
- Nothing new is asked of the controller. The existing temporary-project clean-up already counts an unfinished outcome as
  using the project (`temporaryInUse`), so the VM is kept while it runs and destroyed, or kept with its disk, afterwards.

Rulings.

- One VM for the whole outcome, not one per pipeline as the spec says. Cost if wrong: pipelines that install different
  things share a disk and a place on the host. The per-pipeline form needs the controller to make a VM when a pipeline's
  first stage starts (`internal/gaffer/outcome_runs.go`) and was left for a later change.
- Default on the machine, not in a VM as the spec says, because the owner asked for opt-in.
- Not offered for a work order, a template, adding to an outcome or MCP starts (they never reach `ensureProject` with a
  clone). Over MCP an outcome still runs on the machine.
- The VM is made when Gaffer is asked for a plan, before approval, as a repository From GitHub is cloned then. One the
  person abandons is cleaned up after the 30 minute grace.
- The VM holds only its template's agents (Claude Code by default). A crew naming another is flagged by launch readiness
  on the VM, as for any machine without the agent.

Checked: `gaffer-outcome.e2e.mjs` (a repository from GitHub, and a saved project, each started in a VM; 390 px dark and
1440 px light for the first), `svelte-check`, web unit tests. Not checked: a real VM (no KVM here), a pipeline that runs
to its end in one, the VM being destroyed or kept afterwards, YOLO or a missing-agent stop on screen, an outcome approved
after planning in a VM.
