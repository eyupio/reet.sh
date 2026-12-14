# Micro VM: destroy a VM from Machines Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A person can destroy a VM from Machines: its host deletes it and the controller forgets it, so its name
is free again.

**Architecture:** A second machine-level operation, `vm_end`, beside `vm_make` and wired the same way, under its own
feature name `vm-end-v1`. It destroys a VM or, with `keep`, shuts it down and keeps its disk. The controller's existing
route for a machine's record (`PATCH /api/v2/sync/agents`) gains the action `destroy` for a VM: it asks the VM's host,
and only when the host says the VM is gone removes the record by the path that removes any machine. Machines gains
**Destroy…** beside each VM.

**Tech Stack:** Go, Svelte 5. No new dependency.

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, part 1, "Ending one" and "The host's lock".

## Global Constraints

- British spelling, plain words, no em dashes in UI copy. Doc lines at most 120 characters. Commit subjects are an
  imperative sentence with no prefix.
- UI colours come from the design tokens in `web/src/app.css`; 44 px touch targets on coarse pointers; light and
  dark, 390 px and desktop.
- `vm-end-v1` goes in the feature list in `internal/api/private_control.go` and in
  `TestPrivateControlAdvertisesWorktreeBesideLaunch`.
- A locked machine refuses to destroy a VM on its controller's word; shutting one down and keeping its disk is
  served, as ending a session is.
- A VM's record is removed only after its host has said the VM is gone. A host that cannot be asked removes nothing.
- Tests that transpile `web/src/lib/api.ts` allow one import only (`./inflight`).
- No KVM in CI: VMs are reached only through the seams `vmHostFor` and the shell-script stand-ins.

## Review Focus

1. The host is offline, locked, too old to know the request, or answers that it failed: the record stays, and the
   person is told which.
2. The VM is already gone on its host (the owner ran `reet agent vm destroy`): the request succeeds and the record
   is removed.
3. The id is a machine, not a VM, or another account's VM: refused, nothing asked of any host.
4. A VM that is being made when the request comes: `busy`, and the VM being made is untouched.
5. `keep` on a locked machine shuts the VM down; destroy on a locked machine is refused and the disk stays.

---

### Task 1: The wire types

**Files:**
- Create: `internal/terminalproto/vm_end.go`, `internal/terminalproto/vm_end_test.go`
- Modify: `internal/terminalproto/protocol.go`, `internal/terminalproto/vm_make.go` (the shared answer rule)
- Modify: `internal/api/private_control.go`, `internal/api/terminal_worktree_test.go`,
  `internal/api/private_link_test.go`, `internal/api/private_test.go`, `internal/terminalbroker/broker.go`

**Interfaces:**
- Produces: `const VMEndFeature = "vm-end-v1"`, `SupportsVMEnd(features string) bool`;
  `type VMEnd struct { Name string; Keep bool }` (`json:"name"`, `json:"keep,omitempty"`), kind `"vm_end"`, valid
  by the VM name rule; `type VMEndResult struct { Reason VMMakeReason; Detail string }`, kind `"vm_end_result"`,
  valid by the rule `VMMakeResult` has; `Capabilities.VMEnd bool` (`json:"vmEnd,omitempty"`), refused without the
  feature. Neither kind needs a session.

- [ ] **Step 1: Write the failing tests:** `TestVMEndFeatureToken`, `TestVMEndIsValidByItsName`,
  `TestVMEndResultValid`, `TestVMEndTravels` (both bodies, `keep` kept), `TestTheVMEndCapabilityNeedsItsFeature`;
  the link test's and the peer-reply tests' entries.
- [ ] **Step 2: Run** `go test -count=1 -run 'VMEnd' ./internal/terminalproto/`. Expected: FAIL, undefined names.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -count=1 ./internal/terminalproto/` and
  `go test -count=1 -run 'PrivateControl|PeerRepl|KeepsTheLink' ./internal/api/`. Expected: PASS.
- [ ] **Step 5: Commit** "Add the request a controller ends a VM with".

### Task 2: The machine ends it

**Files:**
- Modify: `internal/agenthealth/agent.go`, `internal/agenthealth/lock_test.go`; create
  `internal/agenthealth/vm_end_test.go`
- Modify: `internal/terminalhost/manager.go`, `internal/terminalagent/agent.go`, `internal/terminalagent/conn_vm.go`;
  create `internal/terminalagent/vm_end_test.go`
- Modify: `internal/scan/agent_vm.go`, `internal/scan/agent_terminal_control.go`, `internal/scan/agent_vm_test.go`

**Interfaces:**
- Consumes: Task 1.
- Produces:
  - The capability `VMEnd`: `vm-end-v1` negotiated, terminal access on, and a machine that has VM code
    (`cfg.VMHost != nil`). It does not need VMs to be on: turning them off stops new VMs, not the ending of old ones.
  - `lockAllows`: a `VMEnd` is served while locked only with `Keep`.
  - `terminalhost.ManagerOptions.EndVM func(ctx context.Context, name string, keep bool) terminalproto.VMEndResult`
  - `handleVMEnd`: `denied` without consent or `EndVM`; `asideHolding` with `vmSlot` held until the work returns (a
    delete cannot be stopped), `vmEndAnswerAfter = 2 * time.Minute`.
  - `func vmEnd(config string) func(context.Context, string, bool) terminalproto.VMEndResult` in scan: unreadable
    settings → `denied`; destroy while locked → `failed`, "This machine is locked. Run reet agent unlock first.";
    a VM the machine does not have → done, for either; `keep` → `h.Stop(name, vmStopGrace)`; otherwise
    `h.Destroy(name)` and its mark removed; an error → `failed` with its words, made plain as `vmMake`'s are (the
    two share the helper).

- [ ] **Step 1: Write the failing tests.** agenthealth: `TestVMEndFollowsTheControllerAdvertisement`,
  `TestVMEndCapabilityNeedsTerminalAccessNotVMsOn`, `TestAVMEndWithTerminalAccessOffIsDenied`,
  `TestVMEndUnavailableIsBusy`, `TestALockedMachineShutsAVMDownAndDestroysNone`, the `lockDecisions` entries.
  terminalagent: `TestVMEndRequiresTheNegotiatedFeature`, `TestVMEndRequiresTerminalAccess`,
  `TestVMEndAnswersWhatTheMachineSays` (name and keep handed over), `TestAVMEndWhileOneIsMadeIsBusy`. scan:
  `TestAControllerDestroysAVM` (disk gone), `TestAControllerShutsAVMDownAndKeepsItsDisk`,
  `TestEndingAVMThatIsGoneIsDone`, `TestALockedMachineDestroysNoVM`, `TestAVMIsEndedWhileVMsAreOff`.
- [ ] **Step 2: Run** `go test -count=1 -run 'VMEnd|Lock|Destroys|ShutsAVM|EndingAVM|VMIsEnded' ./internal/agenthealth/
      ./internal/terminalagent/ ./internal/scan/`.
  Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same, then the three packages whole. Expected: PASS.
- [ ] **Step 5: Commit** "End a VM when the controller asks".

### Task 3: The controller destroys a VM and forgets it

**Files:**
- Create: `internal/terminalbroker/vm_end.go`, `internal/terminalbroker/vm_end_test.go`; modify
  `internal/terminalbroker/browse_test.go`
- Modify: `internal/api/sync_control.go`, `internal/api/terminal_browse_test.go` (the fake machine's kinds);
  create `internal/api/vm_destroy_test.go`

**Interfaces:**
- Consumes: Tasks 1 and 2; `store.SyncAgentsWithVMsFor`, `store.RevokeSyncAgent`, `terminals.Revoke`.
- Produces:
  - `var VMEndCallTimeout = 2*time.Minute + 15*time.Second`, `var ErrVMEndUnsupported`,
    `func (b *Broker) EndVM(ctx context.Context, uid int64, agent string, req terminalproto.VMEnd)
    (terminalproto.VMEndResult, error)`
  - `PATCH /api/v2/sync/agents` with `{"id": <a VM's id>, "action": "destroy"}`: 400 for an id that is not one of
    the account's VMs; 409 with a sentence when the host is not connected ("HOST is not connected, so NAME cannot
    be destroyed from here. Connect it, or run reet agent vm destroy NAME --confirm on it."), is locked ("HOST is
    locked. Unlock it on the machine first."), does not know the request ("HOST runs a reet from before this.
    Update reet on it first."), is busy ("HOST is busy with another VM. Try again in a moment."), or failed (the
    machine's sentence). On success the record is removed as a revoke removes it, the VM's connection is cut, the
    event `vm-destroy` is recorded with the VM's and the host's names, and the reply is the sync state.

- [ ] **Step 1: Write the failing tests.** broker: `TestEndVMIsForwardedExactlyAndNeedsTheCapability`,
  `TestEndVMReturnsTheMachinesRefusal`, `TestEndVMOnALockedMachineSaysLocked`,
  `TestALateVMEndAnswerIsDroppedAndTheConnectionKept`. api: `TestAVMIsDestroyedOnItsHostAndForgotten` (the host is
  asked for the VM's own name without `keep`; the record is gone; the name can enrol again),
  `TestAVMIsKeptWhenItsHostCannotDestroyIt` (table: offline, locked, no capability, busy, failed; the record stays
  and the sentence is the one above), `TestOnlyAVMIsDestroyed` (a machine's id, an unknown id: 400, nothing sent).
- [ ] **Step 2: Run** `go test -count=1 -run 'EndVM|VMEnd' ./internal/terminalbroker/` and
  `go test -count=1 -run 'VMIsDestroyed|VMIsKept|OnlyAVM' ./internal/api/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same, then `go test -count=1 ./internal/terminalbroker/` and
  `go test -count=1 -run 'VM|Sync|Private' ./internal/api/`. Expected: PASS.
- [ ] **Step 5: Commit** "Destroy a VM on its host and forget it".

### Task 4: Destroy… on Machines, and the notes

**Files:**
- Modify: `web/src/lib/MachineFleet.svelte`; `web/tests/machine-vm-host.e2e.mjs`
- Create: `changelog.d/vm-destroy-from-machines.md`, `docs/handoffs/log/MICRO-VM-9.md`

**Interfaces:**
- Consumes: `controlSyncAgent(id, 'destroy')` (already in `web/src/lib/api.ts`).
- Produces: beside each VM's name under its host, a button **Destroy…** (`aria-label` "Destroy NAME on HOST").
  It opens the page's own confirmation: title "Destroy NAME on HOST?", body "This deletes the VM's disk on HOST.
  Work on it that was not pushed is lost, and it cannot be undone.", confirm label "Destroy VM", danger. On success
  the notice "Destroyed NAME on HOST."; a refusal is shown as the page shows any failed action.

- [ ] **Step 1: Write the failing browser test** in `machine-vm-host.e2e.mjs`: a host with a VM shows the button;
  cancelling asks nothing; confirming sends `PATCH /api/v2/sync/agents` with `{"id": VM, "action": "destroy"}` and
  the VM is no longer listed; a 409 shows its sentence and the VM is still listed. At 390 px the button is at least
  44 px tall.
- [ ] **Step 2: Run** it against a built UI. Expected: FAIL (no button).
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `npm run check` in `web/`, the suite again, and `machines-fleet.e2e.mjs`. Expected: PASS.
- [ ] **Step 5: Write the changelog fragment and the handoff entry.**
- [ ] **Step 6: Commit** "Offer to destroy a VM on Machines".

## After the last task

- `go vet ./... && gofmt -l internal cmd` (expected: no output), `GOOS=darwin go build ./...`.
- `go test -count=1 ./internal/terminalproto/ ./internal/agenthealth/ ./internal/terminalagent/ ./internal/scan/
  ./internal/terminalbroker/ ./internal/vmhost/`
  and `go test -count=1 -run 'VM|Sync|Private|Terminal|Lock' ./internal/api/`. Expected: PASS.
- `python3 scripts/changelog_collect.py` accepts the fragment.
- `node web/src/lib/theme.test.mjs` passes.
