# A microVM that ends by itself Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The controller destroys a microVM once the temporary project in it is done with and its clone holds nothing
that is not on GitHub.

**Architecture:** The sweep that already removes a temporary project's clone (`sweepTemporaryProject` in
`internal/api/folder_projects_temporary.go`) skips a VM's project today, with a `shortcut:` comment naming this
slice. It now runs the same checks for one (grace, in use, the machine's own report of the clone) and, where a clone
would be deleted, has the host destroy the VM with `removeVM` instead. `MarkVMGone` already deletes the VM's projects.
The web client only changes two sentences.

**Tech Stack:** Go (controller), Svelte 5 (two sentences), the existing fake machine in `internal/api` tests.

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, "Ending one". This plan does the first
sentence of it (destroy when finished and nothing would be lost). Shutting a VM down and keeping its disk, with
**Start it again**, is a later slice: until then a VM that holds work stays running and its project says why.

## Global Constraints

- A VM is destroyed only when its temporary project is past its grace, nothing uses the project, no session is open
  anywhere on the VM, no other project is on the VM, and the VM's own report says the clone can be removed.
- A project the person kept is not temporary, so its VM is never destroyed by the controller.
- A host that refuses or does not answer leaves the VM and its record alone; the project says why.
- A fenced controller touches no machine. Nothing is asked of a machine that is not connected.
- British spelling, plain words, no em dashes in UI copy. A handoff entry and a changelog fragment.

## Review Focus

- A session started on the VM between the look at its clone and the destroy: the sweep looks again at what uses the
  VM immediately before it asks the host.
- A host that is locked, offline, busy with another VM or silent: the VM's record stays, the project says why, and
  the next sweep tries again.
- A VM whose own agent is not connected (shut down by its host's lock): nothing is asked and nothing is destroyed.
- A VM that holds a second project, or a plain terminal in another folder: left alone.
- The person's Keep or Edit racing the sweep: the existing claim (`claimTemporary`) covers the VM path too.

---

### Task 1: The sweep destroys a VM that is done with

**Files:**
- Modify: `internal/api/folder_projects_temporary.go`
- Test: `internal/api/vm_projects_test.go`

**Interfaces:**
- Consumes: `s.vmHostOf(uid, id) (vm, host store.SyncAgent, ok bool)`, `s.removeVM(uid, id, name, host) string`
  (a sentence when the VM is not gone), `s.temporaryInUse`, `s.cloneReachable`, `s.terminals.CloneStatus`.
- Produces: `func (s *server) vmInUse(uid int64, vm string, p store.FolderProject) bool`: an open session anywhere
  on the VM, another project on it, or a list that cannot be read.

- [ ] **Step 1: Write the failing tests** in `internal/api/vm_projects_test.go`, replacing
  `TestTheSweepLeavesAVMsProject`:
  - `TestTheSweepDestroysAVMOnceItsProjectIsDoneWith`: VM connected with `cloneRemoveCaps()`, clean clone, the host
    answers `VMEndResult{}`. After `sweepTemporaryProjects(later())`: the requests are one `RepoCloneStatus` and one
    `VMEnd{Name: "vm-1"}`, no `RepoCloneRemove`; the project is gone; the VM is no longer enrolled; one `vm-destroy`
    event whose detail has `"vm":"vm-1"`, `"host":"studio"` and `"temporary":true`.
  - `TestTheSweepKeepsAVMWhoseCloneHoldsWork`: `Unpushed: 1` gives no `VMEnd`, the project stays with
    `KeptBecause == "The clone on vm-1.studio is kept: it holds work that isn't on GitHub."`, the VM stays enrolled.
  - `TestTheSweepLeavesAVMThatIsInUse`: subtests "new" (within the grace), "a session elsewhere on it" (an open
    session in another folder of the VM) and "another project on it": nothing is asked.
  - `TestTheSweepSaysWhyAVMCouldNotBeDestroyed`: the host answers `VMEndResult{Reason: terminalproto.VMMakeBusy}`;
    the project stays with `KeptBecause == "studio is busy with another VM. Try again in a moment."`; with
    `VMEndResult{}` the next sweep destroys it.
  - `TestTheSweepLeavesAKeptVMProject`: after `KeepFolderProjectFor`, nothing is asked.
- [ ] **Step 2: Run** `go test ./internal/api -run 'TestTheSweep' -count=1`. Expected: FAIL (no `VMEnd` sent).
- [ ] **Step 3: Implement** in `sweepTemporaryProject`: drop the shortcut; for a VM also return when `vmInUse`; after
  `state.Removable()`, for a VM look at `temporaryInUse` and `vmInUse` once more, call `removeVM`, `keep(sentence)`
  when it answers one, else record `vm-destroy` (source `system`) with the project's audit detail.
- [ ] **Step 4: Run** the same command. Expected: PASS. Then `go vet ./internal/api` and
  `go test ./internal/api -run 'Temporary|VM|Clone' -count=1`. Expected: PASS.
- [ ] **Step 5: Commit** "Destroy a microVM once its project is done with".

### Task 2: Say so where the microVM is chosen

**Files:**
- Modify: `web/src/lib/launch/LaunchRepoDialog.svelte`, `web/src/lib/StartAgentDialog.svelte`
- Test: `web/tests/add-project-github.e2e.mjs`, `web/tests/vm-start.e2e.mjs`

- [ ] **Step 1: Change the tests' sentences first.** The launch bar's line ends "Once its sessions are done reet
  destroys the microVM, unless that would lose work." in place of "The microVM stays on studio until you destroy it on
  Machines."; Start an agent's line gains the same sentence.
- [ ] **Step 2: Run** the two sections (`REET_E2E_ONLY='launch bar repository in a VM (1440 px)'`, and `vm-start`)
  against the built UI. Expected: FAIL on the sentence.
- [ ] **Step 3: Change the two sentences**, build.
- [ ] **Step 4: Run** `npm run check`, `add-project-github`, `vm-start`, `start-agent`. Expected: PASS.
- [ ] **Step 5: Commit** "Say that a microVM ends by itself".

### Task 3: Notes

- [ ] `docs/handoffs/log/MICRO-VM-18.md` and `changelog.d/vm-ends-itself.md`; commit "Note the microVM that ends by
  itself".
