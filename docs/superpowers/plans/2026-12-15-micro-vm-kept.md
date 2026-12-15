# A VM that holds work is shut down and kept: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A VM nothing uses, whose clone still holds work that is not on GitHub, is shut down with its disk kept,
shown under its host on Machines as kept with the reason and its size, and started again from there.

**Architecture:** The host already shuts a VM down and keeps its disk when asked (`VMEnd.Keep`, part of
`vm-end-v1`); the controller never asks. The clean-up that destroys a clean VM now asks for that instead where the
clone holds work, and records the VM as kept on its `sync_agents` row. One new protocol feature, `vm-again-v1`,
carries the two things nothing carries today: the kept disk's size in the answer, and a request to boot a VM the
host already has (`VMMake.Again`), after which the host hands it its sign-ins again.

**Tech Stack:** Go (`internal/terminalproto`, `terminalagent`, `terminalhost`, `agenthealth`, `scan`,
`terminalbroker`, `store`, `api`), SQLite, Svelte 5 (`web/src/lib`), Playwright suites in `web/tests`.

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, "Ending one", "The host's lock" and
"Where VMs appear".

## Global Constraints

- "A kept VM is destroyed only by the person." Nothing in this change destroys a VM that holds work, and a start
  again that fails never destroys one.
- "Destroying a VM that holds work which exists nowhere else, without the person saying so" is an anti-goal.
- A sign-in is handed over the VM's own channel and kept in memory only, so a VM started again is handed its
  sign-ins again by its host. No value reaches the controller, an event, a log or an error.
- A locked host makes and starts no VM. Turning VMs off on a host means the controller starts none there.
- A new protocol field is sent only where its feature was agreed: decoding refuses unknown fields. The feature is
  added to `agreedControlFeatures` (`internal/api/private_control.go`), the worktree test's list and the agent's
  advertised list.
- House style: British spelling, plain words, no em dashes in UI copy, the product's own marks, colours from tokens,
  44 px touch targets on coarse pointers, light and dark at 390 px and desktop. No real machine name anywhere.
- Every pull request adds `docs/handoffs/log/MICRO-VM-22.md` and a `changelog.d/` fragment.

## Review Focus

- A VM in use is shut down: a session started between the last look and the host's answer. Expected: the look is
  repeated immediately before the host is asked, as the destroy path does, and a VM with a live session is left.
- A transient answer about the clone (busy, timed out, failed, denied) shuts a VM down. Expected: only an answer
  that stands does; otherwise the VM is left running and asked again.
- A person stops a session to think and loses the VM minutes later. Expected: a VM is shut down only after nothing
  has used it for `temporaryGrace` (30 minutes), counted from when the clean-up first saw it idle.
- A start again that half works (booted, sign-ins not taken) leaves a running VM the controller calls kept.
  Expected: the host shuts it down again and says so; the record stays kept.
- An older host or controller meets the new fields. Expected: `Again` and `diskBytes` travel only with
  `vm-again-v1`; without it the VM is still kept (no size) and **Start it again** says to run
  `reet agent vm start NAME` on the host.

---

### Task 1: the protocol feature

**Files:** Modify `internal/terminalproto/vm_make.go`, `vm_end.go`, `protocol.go`; create
`internal/terminalproto/vm_again_test.go`.

**Interfaces (produces):**
- `const VMAgainFeature = "vm-again-v1"`, `func SupportsVMAgain(features string) bool`.
- `VMMake.Again bool` (`json:"again,omitempty"`): boot the VM of that name the host already has.
- `VMEndResult.DiskBytes int64` (`json:"diskBytes,omitempty"`): what a kept VM's disk takes on its host. Valid only
  with no reason and `0 <= DiskBytes <= MaxCounter`.
- `Capabilities.VMAgain bool` (`json:"vmAgain,omitempty"`): listed as a feature, and `Validate` refuses it without
  `vm-again-v1`.

- [ ] Tests first (`vm_again_test.go`): `TestVMAgainFeatureToken`, `TestAVMMadeAgainTravels` (round trip of
  `VMMake{Name:"vm-1",Again:true}` and `VMEndResult{DiskBytes:1<<30}`), `TestAKeptDiskSizeIsOnlyOnASuccess`
  (`VMEndResult{Reason: VMMakeBusy, DiskBytes: 1}` and a negative size are invalid),
  `TestTheVMAgainCapabilityNeedsItsFeature`. Run `go test ./internal/terminalproto -run VMAgain\|KeptDisk\|MadeAgain`:
  fails to build.
- [ ] Implement; run again: PASS. Commit "Add vm-again-v1 to the terminal protocol".

### Task 2: the machine boots a VM it kept, and says what a kept disk takes

**Files:** Modify `internal/terminalhost/manager.go` (`MakeVM func(ctx, name string, again bool)
terminalproto.VMMakeResult`), `internal/terminalagent/conn_vm.go` and `agent.go` (feature checks),
`internal/agenthealth/agent.go` (negotiate, advertise, capability), `internal/scan/agent_vm.go` (`vmMake`, `vmEnd`),
`internal/scan/agent_terminal_control.go`; tests beside each.

**Interfaces (consumes Task 1; produces):**
- `terminalagent`: a `VMMake` with `Again` and without `vm-again-v1` agreed is `ErrInvalid`; `DiskBytes` is cleared
  from an answer when the feature was not agreed.
- `agenthealth`: `cfg.vmAgain`; `Capabilities.VMAgain = cfg.vmAgain && control && enabled && vmHost(cfg) != nil`
  (as `VMMake`: VMs on).
- `scan.vmMake(config, version) func(ctx, name string, again bool) terminalproto.VMMakeResult`. With `again`:
  denied while VMs are off; the check runs without needing a template; refused while locked; "This machine has no
  VM called NAME." when there is none; a VM already running is a success; else `h.Start`, then `vmServe` with the
  current sign-ins. A VM that did not take them is stopped again (`h.Stop(name, vmStopGrace)`) and the answer is
  failed with "NAME started and did not take its sign-ins, so it was shut down again." Nothing is destroyed and no
  mark is written.
- `scan.vmEnd` with `keep`: the answer carries the VM's `DiskBytes` from `h.List()` after the stop.

- [ ] Tests first. `internal/scan/agent_vm_test.go`: `TestAControllerStartsAKeptVMAgain` (make, keep, again: the VM
  runs, its sign-ins were served a second time, no enrolment code was spent), `TestStartingAgainNeverMakesAVM`,
  `TestAKeptVMThatDoesNotTakeItsSignInsIsShutDownAgain` (it still exists, stopped), `TestALockedMachineStartsNoVMAgain`,
  `TestNoVMIsStartedAgainWhileVMsAreOff`; extend `TestAControllerShutsAVMDownAndKeepsItsDisk` to expect the size.
  `internal/terminalagent/vm_end_test.go` and the make tests: `TestAVMMadeAgainNeedsItsFeature`,
  `TestAKeptDiskSizeIsSentOnlyWithItsFeature`. `internal/agenthealth`: `TestVMAgainFollowsTheControllerAdvertisement`.
  Run each package's `-run 'VM'`: fail.
- [ ] Implement; `go test ./internal/scan ./internal/terminalagent ./internal/agenthealth ./internal/terminalhost`:
  PASS. Commit "Let a host start a VM it kept, and say what its disk takes".

### Task 3: the controller's side of the feature

**Files:** Modify `internal/terminalbroker/vm_make.go`, `internal/api/private_control.go`,
`internal/api/terminal_worktree_test.go`, `internal/api/private_link_test.go` and `private_test.go` where they list
VM messages; `internal/terminalbroker/vm_make_test.go`.

- `Broker.MakeVM` answers `ErrVMMakeUnsupported` for `req.Again` on a host without `caps.VMAgain`, having asked it
  nothing. `agreedControlFeatures` names `terminalproto.VMAgainFeature` after `VMEndFeature`.
- [ ] Test first: `TestMakeVMAgainNeedsItsCapability` (broker), the worktree test's string. Fail, implement, PASS
  (`go test ./internal/terminalbroker ./internal/api -run 'VM|PrivateControl|PrivatePeer'`). Commit "Agree vm-again-v1
  with machines".

### Task 4: the record of a kept VM

**Files:** Modify `internal/store/store_sync_control.go`; create `internal/store/store_vm_kept_test.go`.

**Interfaces (produces):**
- Columns on `sync_agents`, added at the end of `migrateSyncAgents`' list: `kept_at INTEGER NOT NULL DEFAULT 0`,
  `kept_because TEXT NOT NULL DEFAULT ''`, `kept_bytes INTEGER NOT NULL DEFAULT 0`; in `agentCols` and `scanAgent`.
- `SyncAgent.KeptAt int64` (`json:"keptAt,omitempty"`, Unix milliseconds), `KeptBecause string`
  (`json:"keptBecause,omitempty"`), `KeptBytes int64` (`json:"keptBytes,omitempty"`).
- `func (s *Store) MarkVMKept(uid int64, id, because string, bytes, at int64) error` (a VM that is not gone only;
  `ErrUnknownMachine` otherwise) and `func (s *Store) ClearVMKept(uid int64, id string) error`.

- [ ] Tests first: `TestAVMIsMarkedKeptAndStartedAgain` (fields round trip through `SyncAgentsWithVMsFor`; cleared),
  `TestOnlyAVMThatIsStillThereIsKept` (a machine, a gone VM, another account's VM). Fail, implement, PASS
  (`go test ./internal/store -run 'VM|SyncAgent'`). Commit "Keep the record of a VM that was shut down with its disk".

### Task 5: the clean-up keeps, and a person starts again

**Files:** Modify `internal/api/folder_projects_temporary.go`, `internal/api/sync_control.go`; tests in
`internal/api/vm_projects_test.go` and a new `internal/api/vm_kept_test.go`.

**Interfaces (consumes Tasks 1, 3, 4):**
- In `sweepTemporaryProject`, where the clone is not removable and the project is on a VM: if the answer stands
  (`state.Reason` is empty, `RepoCloneNotRemovable` or `RepoCloneExists`) and the VM has been idle since at least
  `temporaryGrace` ago (`s.vmIdle`, an in-memory `map[string]time.Time` by VM id under its own mutex, set when first
  seen idle, deleted whenever the VM is in use or started again), look again (`Fenced`, `temporaryInUse`, `vmInUse`),
  then `keepVM`.
- `func (s *server) keepVM(uid int64, vm, host store.SyncAgent, because string) string`: sends
  `VMEnd{Name, Keep: true}`; on success `MarkVMKept(uid, vm.ID, because, DiskBytes, now)` and the event `vm-keep`
  from `system` (`agent`, `vm`, `host`, `because`). Returns the sentence when the host did not do it; the VM is then
  left as it is and tried at the next look.
- The project's `KeptBecause` becomes the clone's sentence plus " reet shut NAME down and kept its disk. Start it
  again on Machines."
- `PATCH /api/v2/sync/agents` with `{"id","action":"start"}` (same access words as destroy, reworded for start):
  400 "Only a VM that was kept can be started again from here." unless `KeptAt != 0`; otherwise
  `MakeVM(VMMake{Name, Again: true})`. Refusals are 409 with a sentence: locked; unsupported or denied ("HOST cannot
  start a VM from here: its reet is from before this, VMs are off on it, or terminal access is off. Run
  reet agent vm start NAME on it."); no answer in time; not connected; busy; failed plus the host's detail. Success:
  `ClearVMKept`, the idle clock forgotten, event `vm-start`, the sync state.

- [ ] Tests first: `TestTheSweepShutsDownAndKeepsAVMWhoseCloneHoldsWork` (replaces the body of
  `TestTheSweepKeepsAVMWhoseCloneHoldsWork`: first look leaves it, a look `temporaryGrace` later sends
  `VMEnd{Name:"vm-1",Keep:true}`, the record is kept with reason and size, the project's sentence, the event),
  `TestTheSweepLeavesAVMRunningWhenItCannotAskAboutItsClone`, `TestTheSweepDoesNotKeepAVMThatWasJustUsed` (a session
  between the looks resets the wait), `TestAKeptVMStaysAsItIsWhenItsHostCannotShutItDown`,
  `TestAKeptVMIsStartedAgain` (asked `VMMake{Name:"vm-1",Again:true}`; record cleared; event), `TestOnlyAKeptVMIsStartedAgain`,
  `TestAKeptVMThatCannotBeStartedSaysWhy` (unsupported host, busy, failed with detail), `TestAKeptVMIsStillDestroyedByAPerson`.
  Run `go test ./internal/api -run 'VM|Sweep'`: fail.
- [ ] Implement; PASS; `go vet ./internal/api`. Commit "Shut down and keep a VM that holds work, and start it again".

### Task 6: Machines

**Files:** Modify `web/src/lib/api.ts` (`SyncAgent` gains `keptAt?`, `keptBecause?`, `keptBytes?`),
`web/src/lib/terminal/api.ts` (`Capabilities.vmAgain?`), `web/src/lib/vmHost.ts`, `web/src/lib/vmHost.test.mjs`,
`web/src/lib/MachineFleet.svelte`, `web/tests/machine-vm-host.e2e.mjs`.

- `vmsOf` returns `{ id, name, kept?: { because: string; size: string } }`; `vmKeptLine(vm)` gives
  "kept · 1.2 GB" (or "kept" with no size), sizes in GB to one decimal from 1 GB and whole MB below.
- A kept VM's row: its name, the kept line, the reason beneath as text, **Start it again** (`controlSyncAgent(id,
  'start')`, "Starting…" while busy, notice "Started NAME on HOST again.") and **Destroy…**, whose confirmation adds
  the reason. Buttons only with `canWrite`; a refusal's sentence is shown as the destroy's is.
- [ ] Tests first: unit `a kept VM says so, with its size and its reason`; e2e section "A kept VM" at 1440 light and
  390 dark (row text, 44 px targets at 390, start again sends `{id, action:'start'}`, a 409 sentence is shown,
  destroy's dialog names the reason). Build, preview, see them fail; implement; `npm run check`; rerun
  `machine-vm-host`, `machines-fleet`, `vm-start`.
- [ ] Commit "Show a kept VM on Machines, with Start it again".

### Task 7: words

- [ ] `docs/reet-microvms.md` (what happens to a VM when its sessions are done: destroyed, or kept and how to start
  it again), the two sentences under the choice at start if they no longer hold, `changelog.d/vm-kept.md`,
  `docs/handoffs/log/MICRO-VM-22.md`. Commit "Document kept VMs".

## Closing checks

- `gofmt -l internal`, `go vet ./internal/...`, `go test ./internal/terminalproto ./internal/terminalagent
  ./internal/terminalhost ./internal/agenthealth ./internal/scan ./internal/terminalbroker ./internal/store
  ./internal/api`, `cd web && npm run check`, the three browser suites.
