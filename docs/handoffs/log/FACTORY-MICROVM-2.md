## FACTORY-MICROVM-2: one reet microVM for each Factory pipeline (2026-12-16)

Why. #1214 gave a Factory outcome one VM shared by all its pipelines, made by the browser. The design wants one VM for
each pipeline, made when its first stage starts. This replaces the shared VM with that. The plan is
`docs/superpowers/plans/2026-12-16-factory-microvm-per-pipeline.md`.

What changed.

- Store: a pipeline carries `VM` (host, name, agent, project, folder, state `preparing|ready|failed`); an outcome carries
  `EachInVM`; `MachineFor(pipeline)` is the VM's machine, project and folder once it is `ready`, else the outcome's.
- `internal/gaffer`: every read of the outcome's machine for a stage (launch, work-state, backup and effort checks,
  send back) goes through `MachineFor`. `prepareVM` (`outcome_vm.go`) runs at the top of `runOutcomeSession` for a
  pipeline with no session yet: it waits, saying so, while the host has no free place; records `preparing`; calls
  `PipelineVMs.Make`; stores `ready` or fails the pipeline with the sentence. Approval (`vmRoom`) refuses a plan with
  more pipelines than free places, a project with no GitHub repository, a merge stage when the host hands no `GH_TOKEN`,
  and YOLO.
- `internal/api/gaffer_pipeline_vms.go` implements `PipelineVMs` with the existing clone into a VM (`cloneJob{vm}`,
  `like` the outcome's project). The clone job now records the VM's name as soon as the host made it, so a restart takes
  the VM up by name instead of making a second one. `temporaryInUse` counts a pipeline's VM project while it is at work.
- Web: the Runs choice stays, but sends `eachInVm` on approve and the browser no longer makes a VM. YOLO is not offered
  with it.

Rulings.

- Plan-figure balancing and usage (`outcome_balance.go`, `outcome_usage.go`) stay on the host: plan figures are per
  account and read there, not in a VM.
- Places are counted at approval and again when a pipeline starts; VMs are made one at a time per controller, so two
  pipelines do not take the last place together. Two controllers, or a VM made by hand meanwhile, can still take it, and
  Make then fails the pipeline with the host's sentence.
- A pipeline whose VM is gone (Try again, Send back) resumes by the recorded name, finds it missing and makes a new VM
  from GitHub. The spec's "clone the branch the work was pushed to" is not built, so unpushed work in a lost VM is lost.
- A crash between the host making a VM and `recorded` writing its name leaves a VM no pipeline knows. The temporary
  project clean-up removes it after its 30 minute grace if its project was saved, and Machines shows it if not.
- MCP starts and work orders stay on the machine.

Not checked: a real host (the place count and `GH_TOKEN` checks read `vmHost` from the machine's report, which no test
has seen from a real host); `Make` and `Free` have no test of their own in `internal/api`; the plan's launch-readiness
line for free places was not added, approval refuses instead.
