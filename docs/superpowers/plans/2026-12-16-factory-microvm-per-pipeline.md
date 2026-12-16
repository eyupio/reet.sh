# One reet microVM for each Factory pipeline Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A Factory outcome started "In a reet microVM" gives each pipeline its own VM, made when the pipeline's first
stage starts and kept across its stages, in place of the one VM the outcome shares today.

**Architecture:** The controller (`internal/gaffer`) makes the VM, not the browser. A pipeline records where it works
(`GafferOutcomeSession.VM`), and every place that read the outcome's machine, project or folder for a stage reads the
pipeline's instead (`MachineFor`). Making a VM, cloning and waiting for its skills reuses the clone job
(`internal/api/folder_projects_vm.go`, `runClone`) behind a small interface the gaffer service is given. A VM ends by
the rule the temporary-project clean-up already applies, once nothing on its project is unfinished.

**Tech Stack:** Go (`internal/gaffer`, `internal/store`, `internal/api`), Svelte 5 (`GafferOutcome.svelte`).

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, Part 3: the Factory. Builds on #1214
(one VM for the whole outcome, made by the browser), which this replaces.

## Global Constraints

- British spelling, plain words, no em dashes in UI copy. The start flow says **reet microVM**.
- A start in a VM never falls back to the machine. YOLO is never turned on or carried over by a VM.
- Each pipeline's VM is made "when its first stage starts and kept across its stages" (spec, Part 3).
- "a plan with more pipelines than the host has free VM places is not approved, and says how many it has" (spec).
- No new `REET_*` setting. Doc lines at most 120 characters.

## Review Focus

- The controller restarts while a pipeline's VM is being made: the pipeline is still `preparing` afterwards and makes no
  second VM. A VM made and not yet recorded is the clean-up's to find, not left running for good.
- More pipelines than free places (another session took one after approval): the extra pipelines wait with a note and
  start when a place frees, and none fails.
- The VM's template lacks a stage's agent, or has no GitHub sign-in: that stage fails with a sentence naming it, and
  Try again does not make a third VM while the pipeline's still stands.
- A pipeline sent back, tried again or archived after its VM was destroyed or kept: the VM is made again from the
  branch pushed, or the kept one started, never the base branch silently.
- The merge stage, delivery checks and the work-state read run on the VM, which has no `gh` sign-in unless its host
  handed it `GH_TOKEN`: an outcome that would merge there without one is refused at approval, not at the merge.

## File Structure

- `internal/store/store_gaffer_outcomes.go`: `GafferPipelineVM`, `GafferOutcomeSession.VM`, `GafferOutcome.EachInVM`,
  `GafferOutcome.MachineFor`.
- `internal/gaffer/outcome_vm.go` (new): `PipelineVMs` interface, `Service.WithPipelineVMs`, `prepareVM` (the step a
  pipeline takes before its first stage).
- `internal/gaffer/outcome_runs.go`, `outcome_balance.go`, `outcome_usage.go`, `outcome_delivery.go`,
  `outcome_manage.go`: read `MachineFor` where they read `o.AgentID`, `o.ProjectID`, `o.Dir`.
- `internal/api/gaffer_pipeline_vms.go` (new): the `PipelineVMs` the server gives the service, over `clones`/`runClone`.
- `internal/api/folder_projects_temporary.go`: `temporaryInUse` counts a pipeline's VM project.
- `web/src/lib/GafferOutcome.svelte`: the Runs choice sends `eachInVm` instead of cloning in the browser.

---

### Task 1: A pipeline records where it works

**Files:** Modify `internal/store/store_gaffer_outcomes.go`; test `internal/store/store_gaffer_outcomes_test.go`.

**Interfaces (produces):**
- `type GafferPipelineVM struct { Host, Name, AgentID, ProjectID, Dir, State, Note string }` with `State` one of
  `"preparing"`, `"ready"`, `"failed"`; `GafferOutcomeSession.VM *GafferPipelineVM`; `GafferOutcome.EachInVM bool`.
- `func (o GafferOutcome) MachineFor(item GafferOutcomeSession) (agentID, projectID, dir string)`: the pipeline's VM
  when `item.VM != nil && item.VM.State == "ready"`, else the outcome's `AgentID`, `ProjectID`, `Dir`.

- [ ] Write `TestMachineForIsTheOutcomesUntilThePipelineHasAVM`: no VM, a `preparing` VM and a `failed` one give the
  outcome's three values; a `ready` one gives its own.
- [ ] Run `go test ./internal/store -run TestMachineFor`. Expected: FAIL (undefined).
- [ ] Implement the types and `MachineFor`. Both new fields are `omitempty` so stored outcomes read back unchanged.
- [ ] Run again. Expected: PASS. Commit "Record where a Factory pipeline works".

### Task 2: Every stage reads the pipeline's machine

**Files:** Modify `outcome_runs.go` (lines reading `o.AgentID`, `o.ProjectID`, `o.Dir` in `runOutcomeSession`,
`launchSent`, the unsure-request reads), `outcome_balance.go`, `outcome_usage.go`, `outcome_delivery.go`
(`OutcomeWorkState`, `acceptedStillStands`), `outcome_manage.go`; test `internal/gaffer/outcome_vm_test.go`.

**Interfaces (consumes):** `MachineFor` from Task 1.

- [ ] Write `TestAStageOfAPipelineWithAVMStartsOnTheVM`: a fake `SessionStarter` records `OutcomeLaunch`; an outcome whose
  pipeline has a `ready` VM launches on the VM's `AgentID`, `ProjectID` and `Dir`, and a pipeline without one still
  launches on the outcome's. The same for the work-state read, the backup check and the effort report.
- [ ] Run it. Expected: FAIL (launches on the host).
- [ ] Replace each read with `MachineFor(item)` (grep `o\.AgentID|o\.ProjectID|o\.Dir` in `internal/gaffer`: 12 sites).
  `launch.LinkProjectID` stays the outcome's project.
- [ ] Run `go test ./internal/gaffer`. Expected: PASS, with every existing test unchanged. Commit.

### Task 3: The service makes a pipeline's VM before its first stage

**Files:** Create `internal/gaffer/outcome_vm.go`; modify `outcome_runs.go` (the start of `runOutcomeSession`); test
`outcome_vm_test.go`.

**Interfaces (produces):**
- `type PipelineVMs interface { Make(ctx context.Context, uid int64, host, projectID, resume string, recorded func(name string)) (store.GafferPipelineVM, error); Free(uid int64, host string) (free int, known bool); SignIns(uid int64, host string) ([]string, bool) }` (built: `resume` is the recorded name, `SignIns` is what the host hands its VMs)
- `func (s *Service) SetPipelineVMs(v PipelineVMs)` (built as a setter, like `SetSessionStarter`).

- [ ] Write `TestAPipelineMakesItsOwnVMOnceAndKeepsItForItsStages`: three stages, one `Make` call, all on the VM.
- [ ] Write `TestAPipelineWaitsForAPlaceWhenNoneIsFree`: `Free` returns 0; the pipeline's note says so, it is not failed,
  and it starts after `Free` returns 1.
- [ ] Write `TestARestartWhilePreparingMakesNoSecondVM`: a pipeline stored `preparing` with a `Name` resumes by asking
  the interface about that name (`Make`'s `recorded` is called as soon as the name is known), never by making another.
- [ ] Run them. Expected: FAIL. Implement `prepareVM`: set `VM{State:"preparing"}`, call `Make`, store the result as
  `ready`, or `failed` with the sentence. A failed pipeline's Try again clears `VM` only if its VM is gone.
- [ ] Run. Expected: PASS. Commit.

### Task 4: The server makes the VM and keeps it while the pipeline lives

**Files:** Create `internal/api/gaffer_pipeline_vms.go`; modify `folder_projects_temporary.go`, `gaffer_outcomes.go`
(`Free`), `cmd` wiring where `WithGafferProviders` is set; tests beside each.

- [ ] Write `TestTemporaryInUseCountsAPipelinesVMProject`: an unfinished outcome whose pipeline's `VM.ProjectID` is `p.ID`
  keeps the project; once the pipeline is done, stopped or archived it does not.
- [ ] Implement `Make` by starting a `cloneJob{vm:true, like: projectID}` as `folderProjectsFromGitHub` does, waiting
  for it with the clone's own stages, and returning the VM's agent, project and folder. `Free` is the host's
  `vmHost.maxVMs` less its live VMs (`s.st.VMsOf`), unknown when the host reported nothing.
- [ ] Run `go test ./internal/api -run 'Temporary|PipelineVM'`. Expected: PASS. Commit.

### Task 5: Approval refuses a plan the host cannot place or the VM cannot merge

**Files:** Modify `internal/gaffer/outcome_runs.go` (`StartOutcome` checks), `internal/api/gaffer_outcomes.go`
(input `eachInVm`); test `internal/gaffer/outcome_vm_test.go`.

- [ ] Write `TestAnOutcomeWithMorePipelinesThanPlacesIsRefusedWithTheCount` ("studio has 2 free VM places and this plan
  has 3 pipelines") and `TestAnOutcomeThatMergesInVMsNeedsGHToken`.
- [ ] Implement both checks from `Free` and the host's `vmHost.signIns`. Run. Expected: PASS. Commit.

### Task 6: The Runs choice sends the choice, and the review says it

**Files:** Modify `web/src/lib/GafferOutcome.svelte`, `web/src/lib/launchReadiness.ts` (VM places line),
`web/tests/gaffer-outcome.e2e.mjs`, `docs/factory.md`, `docs/reet-microvms.md`, `changelog.d/`.

- [ ] Change `ensureProject` back to cloning only for `github`; the VM choice is sent as `eachInVm: true` with the
  outcome. Remove `vmMachine`, `vmUnread` and the fleet read added in #1214.
- [ ] Rewrite the e2e scenarios added in #1214: the approve request carries `eachInVm: true`, no `from-github` call is
  made by the browser for a saved project, and the review says "Each pipeline runs in its own reet microVM".
- [ ] Run `svelte-check`, the web tests and `gaffer-outcome.e2e.mjs`. Expected: pass. Commit.

## Open decisions

1. When a pipeline's VM is made: at its first stage (the spec, and what this plan does) or all at once at approval.
2. Whether #1214's one-VM-per-outcome stays as a second choice or is replaced (this plan replaces it).
3. Carrying on after a VM is gone (Try again, Send back, restore) is Task 3's failure path only; the spec's
   "clone the branch the work was pushed to" is a later change.
