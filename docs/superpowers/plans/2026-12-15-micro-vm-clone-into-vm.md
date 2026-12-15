# A Project Cloned Into a Fresh VM Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The controller can be asked for a GitHub repository cloned into a new VM on one of the account's machines,
as one job with named steps, and it removes the VM when a later step fails.

**Architecture:** The clone job the browser already uses for "clone, then start" (`repoClones` in
`internal/api/folder_projects_github.go`) gains one option, `vm`. With it the job first asks the host for a VM
(`Broker.MakeVM`), waits for the VM's own agent to connect, and then clones on the VM instead of on the host. The saved
project is a temporary project whose machine is the VM, so a session is started on it by the path any machine uses.
Nothing in the web client changes in this slice.

**Tech Stack:** Go (`internal/api`, `internal/store`), SQLite.

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md` (part 2, "On start the controller makes the
VM…", and part 1, "Where VMs appear").

## Global Constraints

- British spelling, plain words, no em dashes in sentences a person reads. Doc lines at most 120 characters.
- Commit subjects are an imperative sentence with no prefix.
- A failure names the step and never falls back to the host.
- Only a VM this job was told was made is destroyed by it. A name is never destroyed on a guess.
- A code or a secret is never written to an event, a log or an error.
- Every pull request adds `docs/handoffs/log/<ID>.md`. No changelog fragment here: a person running reet sees no
  change until the web choice exists.
- Do not skip, retry or lengthen a timeout to get green.

## Review Focus

- A host that answers the VM request after the controller stopped waiting: the job must say the VM may still be
  there and destroy nothing by name.
- A host that says "already has a VM called NAME": the job fails and that VM is not destroyed.
- A VM that enrols and never connects: the VM is destroyed and its record removed.
- The server closing mid-job: the job ends, nothing hangs `Close`, and no destroy is attempted on a cancelled context.
- A VM's temporary project and the five-minute sweep: the sweep must not delete the clone inside a live VM, and a
  destroyed VM must not leave a project row behind for ever.

---

### Task 1: A VM's projects have a name, are left by the sweep, and go with the VM

**Files:**
- Modify: `internal/api/folder_projects.go` (`machineNames`)
- Modify: `internal/api/folder_projects_temporary.go` (`sweepTemporaryProject`)
- Modify: `internal/store/store_sync_control.go` (`revokeSyncAgentTx`)
- Test: `internal/store/store_vm_projects_test.go` (new), `internal/api/vm_projects_test.go` (new)

**Interfaces:**
- Produces: `machineNames(uid)` maps a VM's id to its record's name (`vm-1.studio`) as well as each machine's.
  `(*server).vmHostOf(uid int64, id string) (vm, host store.SyncAgent, ok bool)`: the VM with that id and its host,
  ok false for a machine or an unknown id. `destroyVM` uses it in place of its own two loops.
- Produces: revoking a VM (by itself, or with its host) deletes `folder_projects` rows whose `host` is the VM's id.
  A machine's own projects stay when it is revoked, as today.

- [ ] **Step 1: Write the failing store test** `TestAVMsProjectsGoWithIt` in
  `internal/store/store_vm_projects_test.go`: a host enrolled by session with one project, a VM under it with one
  project. `RevokeSyncAgent(uid, vm.ID)` leaves only the host's project in `ListFolderProjectsFor`. A second VM with a
  project, then `RevokeSyncAgent(uid, host.ID)`: the VM's project is gone and the host's project is still listed.
- [ ] **Step 2: Run** `go test -count=1 -run TestAVMsProjectsGoWithIt ./internal/store/`. Expected: FAIL, the VM's
  project is still listed.
- [ ] **Step 3: Implement** in `revokeSyncAgentTx`: before the `DELETE FROM sync_agents`, delete the account's
  `folder_projects` with `host=?` when the row being removed has `parent_id<>''` (one statement with a subquery).
- [ ] **Step 4: Run** the same command. Expected: PASS.
- [ ] **Step 5: Write the failing API tests** in `internal/api/vm_projects_test.go`, on `vmDestroyFixture`:
  `TestAVMsProjectIsListedUnderItsName` (a project saved with `Host` the VM's id is listed by
  `GET /api/v2/folder-projects` with `machine` equal to `vm-1.studio`);
  `TestTheSweepLeavesAVMsProject` (a temporary project on a connected VM, older than `temporaryGrace`, not in use:
  after `sweepTemporaryProjects` the machine was asked nothing and the project is still listed);
  `TestDestroyingAVMForgetsItsProject` (after `f.destroy(t, vm.ID)` answers 200 the project is not listed).
- [ ] **Step 6: Run** `go test -count=1 -run 'TestAVMsProjectIsListed|TestTheSweepLeavesAVMs|TestDestroyingAVMForgets'
  ./internal/api/`. Expected: FAIL on the first two (no name; the machine was asked for the clone's state); the third
  passes already and stays as a guard.
- [ ] **Step 7: Implement.** `machineNames` reads `SyncAgentsWithVMsFor`. Add `vmHostOf` and use it in `destroyVM`.
  `sweepTemporaryProject` returns before anything is asked when `vmHostOf(uid, p.Host)` is ok, with the comment
  `shortcut: a VM's project is left to the person, until the slice that ends VMs by themselves.`
- [ ] **Step 8: Run** `go test -count=1 -run 'VM|FolderProject|Temporary|Clone' ./internal/api/ ./internal/store/`.
  Expected: PASS.
- [ ] **Step 9: Commit** "Give a VM's projects a name and remove them with the VM".

### Task 2: Clone into a new VM

**Files:**
- Modify: `internal/api/folder_projects_github.go` (`cloneJob`, `repoClones.start`, `folderProjectFromGitHub`,
  `runClone`, `folderProjectClone`)
- Create: `internal/api/folder_projects_vm.go` (the steps before the clone, and the clean-up)
- Modify: `internal/api/sync_control.go` (`destroyVM` shares the clean-up)
- Modify: `internal/api/terminal_browse_test.go` (the fake machine answers `terminalproto.VMMake`)
- Test: `internal/api/vm_clone_test.go` (new)

**Interfaces:**
- Consumes: `Broker.MakeVM(ctx, uid, host, terminalproto.VMMake{Name})`, `terminalbroker.VMMakeCallTimeout`,
  `ErrVMMakeUnsupported`, `Broker.EndVM`, `Broker.Ready`, `Broker.CloneRepo`, `store.VMsOf(uid, hostID)`,
  `vmHostOf` and `machineNames` from Task 1.
- Produces: `POST /api/v2/folder-projects/from-github` accepts `"vm": true`. `cloneJob` gains `vm bool`, `stage
  string` and `host string` (the machine asked for the VM; `agent` becomes the VM's id once it exists).
  `GET /api/v2/folder-projects/clones/{id}` answers `"stage"` beside `"state":"cloning"` for a VM job: `vm`,
  `connect`, then `clone`. Its done answer is unchanged: the project, whose `host` is the VM's id.
  `(*repoClones).stage(id, stage string)` and `(*repoClones).moveTo(id, agent string)`.
  `(*server).removeVM(uid int64, vm, host store.SyncAgent) (sentence string)`: asks the host to destroy the VM and,
  when it says it is gone, removes the record and cuts its connection; the sentences `destroyVM` words today.

**Values.**
- Refused at once, before a job exists (409 `vm_unsupported`): the host is itself a VM, or its capabilities lack
  `VMMake` or `VMEnd`. Sentence: `HOST cannot run a VM from here. Turn VMs on there with reet agent vm on, and
  update its reet if it is older than this one.` The host's `RepoClone` capability is not asked for a VM job.
- A VM job is always temporary, whatever the body says, and is never joined to a running job for the same repository.
- The VM's name: `vm-` and four lower-case hex digits, not the name of a VM the host has a record of (try again, at
  most eight times).
- Waiting for the VM's agent: `vmConnectWait = 2 * time.Minute`, looked at every 500 ms (a package variable, so a
  test shortens it).
- Failure sentences (code, sentence), where NAME is the VM's name and HOST the machine's:
  - not sent (`ErrOffline`): `machine_offline`, `HOST is offline. Try again when it's back.`
  - `ErrLocked`: `vm_locked`, `HOST is locked. Unlock it on the machine first.`
  - `ErrVMMakeUnsupported` or reason `denied`: `vm_unsupported`, the sentence above.
  - reason `busy`: `vm_busy`, `HOST is busy with another VM. Try again in a moment.`
  - reason `failed`: `vm_failed`, `HOST could not start a VM. DETAIL`
  - no answer in time, or an answer reet did not expect: `vm_unknown`, `HOST did not answer in time, so NAME may
    still be there. Look under HOST on Machines.` Nothing is destroyed.
  - made, and its agent did not connect in time: `vm_connect`, `NAME started on HOST and did not connect.`
  - made, and its agent cannot clone: `repo_clone_unsupported`, `NAME cannot clone: its template has no git or no
    GitHub CLI. Run reet agent vm prepare on HOST again.`
  - the clone's own refusals, as `cloneRefusal` words them with the VM's record name as the machine.
- After any failure once the host said the VM was made, `removeVM` runs. When it returns a sentence, the job's
  sentence ends with ` NAME is still on HOST: destroy it on Machines.` When the server is closing (the job's context
  is cancelled), nothing is asked and the same ending is used.

- [ ] **Step 1: Write the failing tests** in `internal/api/vm_clone_test.go`. Fixture `vmCloneFixture(t)`:
  `vmDestroyFixture` with `VMMake` and `VMEnd` on, whose fake host answers `VMMake` by enrolling and connecting a VM
  (`f.addVM`, `f.connect` with `RepoClone` on) and whose VM answers `RepoClone` with
  `RepoCloneResult{Dir: "/home/reet/reet/repos/acme/site", DefaultBranch: "main", Marked: true}`. Helpers
  `startVMClone(t, repo) (status int, body map[string]any)` and `waitClone` from `folder_projects_github_test.go`.
  - `TestARepositoryIsClonedIntoANewVM`: 202; done; the project's `host` is the new VM's id, `machine` is
    `NAME.studio`, `temporary` true, `origin` `acme/site`; the machines were asked exactly `VMMake{Name: NAME}` then
    `RepoClone{Owner: "acme", Repo: "site"}`; NAME matches `^vm-[0-9a-f]{4}$`.
  - `TestAVMCloneSaysItsStep`: the clone held (`answer` nil for `RepoClone`): the job answers `state` `cloning`,
    `stage` `clone`.
  - `TestAHostThatCannotRunVMsIsRefusedAtOnce`: capabilities without `VMMake`: 409 `vm_unsupported`, nothing asked.
    The same for a host id that is a VM.
  - `TestAVMThatWasNotMadeLeavesNothing`: table over the host's answers `denied`, `busy`, `failed` with detail
    `This machine already has a VM called NAME.`: each ends failed with its code and sentence, and no `VMEnd` is sent.
  - `TestAVMThatDoesNotConnectIsDestroyed`: the fake host enrols the VM and does not connect it, `vmConnectWait`
    shortened to 50 ms: failed `vm_connect`; the host was sent `VMEnd{Name: NAME}`; the VM's record is gone.
  - `TestAVMWhoseCloneFailsIsDestroyed`: the VM answers `RepoCloneResult{Reason: RepoCloneNotSignedIn}`: failed
    `not_signed_in`, the sentence names `NAME.studio`; `VMEnd` sent; record gone; no project saved.
  - `TestAVMThatCannotBeRemovedIsNamed`: as the last, with the host answering `VMEnd` with `busy`: the sentence
    ends ` NAME is still on studio: destroy it on Machines.` and the record is still enrolled.
  - `TestTwoVMClonesOfOneRepositoryAreTwoVMs`: two requests for `acme/site` give two clone ids and two VMs.
- [ ] **Step 2: Run** `go test -count=1 -run 'VMClone|ClonedIntoANewVM|AVMThat|AVMWhose|CannotRunVMs|TwoVMClones'
  ./internal/api/`. Expected: FAIL (the body's `vm` is an unknown field: 422 or 400).
- [ ] **Step 3: Implement.** `removeVM` is cut out of `destroyVM` unchanged in behaviour. In
  `folder_projects_vm.go`: `func (s *server) vmForClone(id string, job *cloneJob) (vm, host store.SyncAgent, code,
  sentence string)` does the steps before the clone and sets the stages; `runClone` calls it first for a VM job, then
  goes on as it does with `job.agent` the VM's id, and on any later failure calls `removeVM`.
- [ ] **Step 4: Run** the command of step 2, then `go test -count=1 -run 'VM|FolderProject|Clone|Sync'
  ./internal/api/`. Expected: PASS.
- [ ] **Step 5: Commit** "Clone a repository into a new VM".

### Task 3: Wait for the VM's skills

> Not built. A VM gets library skills only in the old skill mode, which no machine that may host VMs can have, so
> this wait would never run. See `docs/handoffs/log/MICRO-VM-10.md`.

**Files:**
- Modify: `internal/store/store_skill_reports.go`
- Modify: `internal/api/folder_projects_vm.go`, `internal/api/folder_projects_github.go` (`cloneJob`, the done answer)
- Test: `internal/store/store_skill_reports_test.go`, `internal/api/vm_clone_test.go`

**Interfaces:**
- Produces: `(*Store).SkillReportedFor(uid int64, agentID string) (bool, error)`: whether the machine has sent a
  skill report. Stage `skills` after `clone`. The done answer of a VM job carries `"withoutSkills": true` when the
  VM gets skills and none were reported in time; the field is absent otherwise.

**Values.** A VM gets skills when its record is not paused, its skill policy is `store.SkillPolicyLegacy` and its
skills protocol is `store.CurrentSkillsProtocol` (what `pollSkillsAgent` gives desired skills to).
`vmSkillsWait = 45 * time.Second`, looked at every 500 ms (a package variable).

- [ ] **Step 1: Write the failing tests.** Store: `TestSkillReportedFor` (false before `RecordSkillReportFor`, true
  after, false for another machine). API: `TestAVMCloneWaitsForItsSkills` (the VM's record set to get skills; a report
  recorded while the job is at stage `skills`: done without `withoutSkills`), `TestAVMCloneGoesOnWithoutSkills`
  (`vmSkillsWait` 50 ms, no report: done with `withoutSkills` true and the project saved),
  `TestAVMThatGetsNoSkillsDoesNotWait` (a scan-only VM: done at once, no `withoutSkills`).
- [ ] **Step 2: Run** `go test -count=1 -run 'SkillReportedFor|AVMCloneWaits|AVMCloneGoesOn|GetsNoSkills'
  ./internal/store/ ./internal/api/`. Expected: FAIL (no such method; no such field).
- [ ] **Step 3: Implement** `SkillReportedFor` (one `SELECT EXISTS` on `machine_skill_reports`) and the wait after
  the project is saved.
- [ ] **Step 4: Run** the same command. Expected: PASS.
- [ ] **Step 5: Commit** "Wait a short while for a new VM's skills".

### Task 4: Notes

**Files:**
- Create: `docs/handoffs/log/MICRO-VM-10.md`

- [ ] **Step 1: Write the handoff entry**: why, what changed, checked, not checked (no real VM), known and left (the
  web choice; a job lost to a controller restart leaves its VM listed on Machines; the sweep leaves a VM's project;
  the record of a destroyed VM is removed, not kept marked gone; `machineNames` now accepts a VM where a project
  route takes a machine), next.
- [ ] **Step 2: Commit** "Record the clone into a new VM".

## Closing checks

- [ ] `go vet ./...` prints nothing.
- [ ] `gofmt -l internal cmd` prints nothing.
- [ ] `GOOS=darwin go build ./...` succeeds.
- [ ] `go test -count=1 ./internal/store/ ./internal/terminalbroker/` passes.
- [ ] `go test -count=1 -run 'VM|Sync|Private|Terminal|Lock|FolderProject|Clone|Temporary' ./internal/api/` passes.
- [ ] No line of the handoff entry or this plan is over 120 characters.
