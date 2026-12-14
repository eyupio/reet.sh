# VMs Left Out Of Machine Lists Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A VM's record is left out of every place that lists, counts or acts on machines, and shows only under its
host on Machines.

**Architecture:** `store.SyncAgentsFor` stops returning VMs, so every listing built on it leaves them out with no
change; `SyncAgentsWithVMsFor` is for the few lookups by id that must still find one. The queries that count or join
`sync_agents` themselves gain `parent_id=''`. The operations that take one machine refuse a VM in the store. The sync
state answers a separate `vms` list, which Machines folds under each host's card.

**Tech Stack:** Go (`internal/store`, `internal/api`), SQLite, Svelte 5 (`web/src/lib`), Playwright suites.

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, part 1, "Where VMs appear" and "Enrolling
it" (a VM takes its host's skill mode). The must-shut list is in `docs/handoffs/log/MICRO-VM-5.md`, "Known and left".

## Global Constraints

- "VMs are not machines the person manages. Machines folds them under their host." "Everywhere else that lists or
  counts machines leaves VMs out unless it is about one session." "The default is to leave VMs out."
- "A VM gets the skills its host gets and a host on Scan only gives its VMs none."
- A VM is a `sync_agents` row with `parent_id<>''`. Its `host` is `<name>.<its host's name>`; `<name>` has no dot.
- No VM can exist yet (nothing asks for a child code), so nothing a person sees changes until the machine side lands.
- British spelling, plain words, no em dashes in UI copy. Doc lines at most 120 characters.
- UI colours come from the tokens in `web/src/app.css`; sizes in px as the surrounding CSS does.
- `web/src/lib/api.ts` and `web/src/lib/terminal/api.ts` may import only `./inflight`.
- A refusal tells the person what is so, in a sentence: "A VM takes its skill mode from its host."

## Review Focus

- A lookup by id that no longer finds a VM: a session's machine name, removing a VM by id, deleting a user (its VMs'
  connections must be cut). Expect each to behave for a VM as for a machine.
- A query on `sync_agents` this plan missed, which still lists or counts a VM. Expect none outside the lookups named
  in task 1.
- Forgetting a deleted skill: the count of machines and the count of confirmations must leave out the same records,
  or a deleted skill is never forgotten, or is forgotten early.
- Renaming a host that has VMs, and merging a name that is a VM's. Expect the VMs to follow the host's new name and
  a VM's own name never to be merged or renamed.
- A host's skill mode changed while it has VMs: each VM has the new mode in the same transaction; a VM's own mode
  cannot be changed.

---

### Task 1: Listings and counts leave VMs out

**Files:**
- Modify: `internal/store/store_sync_control.go` (`SyncAgentsFor`, new `SyncAgentsWithVMsFor`)
- Modify: `internal/store/store_sync_machines.go`, `store_context.go`, `store_skills_page.go`, `store_setup_saved.go`,
  `store_fence.go`, `store_filesystem_pressure.go`, `store_skill_reports.go`, `store_skill_content.go`
- Modify: `internal/api/terminal.go` (`machineHost`), `terminal_skills.go` (`resolvedMachineHost`),
  `skill_buddy_reach.go` (`agentMachine`), `sync_control.go` (`controlSyncAgent`), `admin_users.go`
  (`adminUserDelete`), `internal/terminalbroker/chat.go` (`machineName`)
- Test: `internal/store/store_vm_listings_test.go`, `internal/api/vm_listings_test.go`; update
  `internal/store/store_vm_enrol_test.go` and `internal/api/vm_enrol_test.go` where they list VMs

**Interfaces:**
- Produces: `func (s *Store) SyncAgentsFor(uid int64) ([]SyncAgent, error)` returns machines only (`parent_id=''`).
  `func (s *Store) SyncAgentsWithVMsFor(uid int64) ([]SyncAgent, error)` returns every record, VMs included, in the
  same order.

- [ ] **Step 1: Write the failing store test** `TestAVMIsLeftOutOfWhereMachinesAreListed` in
  `internal/store/store_vm_listings_test.go` (package `store_test`, helpers `vmHostMachine` and `enrolVM` from
  `store_vm_enrol_test.go`). With one host and one VM that has reported the same skills as its host, assert:
  `SyncAgentsFor` has 1 record (the host) and `SyncAgentsWithVMsFor` has 2; `SyncMachinesFor` has 1;
  `ContextFleetFor(uid).Machines == 1`; `SkillsPageFor(uid).Machines` equals its value before the VM enrolled;
  `FenceMachines()` has 1; `MachineReportsDiskPressure(uid, vm.ID)` is false and true for the host; a saved setup
  offered to new machines does not name the VM; `NewOnMachinesFor` and the skill health read name no VM's host.
- [ ] **Step 2: Write the failing store test** `TestADeletedSkillIsForgottenWithoutItsVMsConfirming`: a host on the
  current skills protocol confirms a deleted skill's removal and its VM does not; the name is forgotten as it is
  with no VM.
- [ ] **Step 3: Run them.** `go test -count=1 -run 'TestAVMIsLeftOut|TestADeletedSkillIsForgotten' ./internal/store/`
  Expected: FAIL (`SyncAgentsWithVMsFor` undefined).
- [ ] **Step 4: Implement.** `SyncAgentsFor` adds `AND parent_id=''`; `SyncAgentsWithVMsFor` is the query as it was.
  Add `parent_id=''` (with the table's alias where there is one) to: `SyncMachinesFor`; `ContextFleetFor`;
  `SkillsPageFor`'s count; `fillNewMachines`; `FenceMachines`; `MachineReportsDiskPressure`; the `followingAgent`
  constant; `forgetDeletedSkillsTx` (both the count and the confirmations' join); `skillHealth`'s two reads;
  `machinesOffProtocol`'s two queries; `captureCandidate`.
- [ ] **Step 5: Run the store tests.** Same command. Expected: PASS. Then `go test -count=1 ./internal/store/...`
  Expected: PASS after the VM enrolment tests that list a VM read `SyncAgentsWithVMsFor`.
- [ ] **Step 6: Write the failing controller test** `TestALookupByIdStillFindsAVM` in
  `internal/api/vm_listings_test.go` (helpers from `vm_enrol_test.go`): revoking a VM by its id through
  `POST /api/v2/sync/agents/control` records `sync-agent-control` with the VM's host; deleting the account cuts the
  VM's live control connection; `GET /api/v2/terminal/machines`, `GET /api/v2/machines/health` and the MCP machine
  list name the host and not the VM; no `machine_offline` notice is sent for a VM that stays away.
- [ ] **Step 7: Run it.** `go test -count=1 -run 'TestALookupByIdStillFindsAVM' ./internal/api/` Expected: FAIL on
  the event and the connection.
- [ ] **Step 8: Implement.** The six lookups named under Files read `SyncAgentsWithVMsFor`. Every other caller of
  `SyncAgentsFor` stays as it is.
- [ ] **Step 9: Run.** `go test -count=1 -run 'VM|Child|Machine|Offline|Fence|Setup' ./internal/store/ ./internal/api/
  ./internal/terminalbroker/` Expected: PASS.
- [ ] **Step 10: Commit.** `git commit -m "Leave VMs out of where machines are listed and counted"`

### Task 2: What is done to one machine is refused for a VM

**Files:**
- Modify: `internal/store/store_machine_skill_policy.go` (`SetMachineSkillPolicyFor`), `store_machines.go`
  (`MergeMachinesFor`), `store_software.go` (`enrolledHost`), `store_skill_core_add.go` (`compareForCoreAdd`)
- Modify: `internal/api/skill_reconcile.go` (the poll's `coreAdd`), `machine_skill_policy.go` (status for the refusal)
- Test: `internal/store/store_vm_listings_test.go`, `internal/api/vm_listings_test.go`

**Interfaces:**
- Consumes: `SyncAgentsFor` without VMs (task 1), which already keeps a VM out of setup copies, saved setups, the
  per-machine software plan and apply, session starts by name and the MCP tools.
- Produces: `var ErrVMSetting = errors.New("A VM takes its skill mode from its host.")` in
  `store_machine_skill_policy.go`; the policy route answers it with 409.

- [ ] **Step 1: Write the failing store tests.**
  `TestAVMsSkillModeIsItsHosts`: `SetMachineSkillPolicyFor(uid, vm.ID, …)` is `ErrVMSetting` and changes nothing;
  changing the host's mode from Scan to Backup leaves the VM on Backup.
  `TestAVMsNameIsNotMergedAndFollowsItsHost`: `MergeMachinesFor(uid, "vm-1.studio", "other")` and
  `MergeMachinesFor(uid, "other", "vm-1.studio")` are refused (`MergeRefused`) and change nothing; renaming the host
  with `MergeMachinesFor(uid, "studio", "workshop")` leaves the VM named `vm-1.workshop`, still its child.
  `TestAVMIsNotAMemberOfASoftwareBatch`: `CreateSoftwareBatchFor` with the VM's id leaves it out as it does an
  unknown id.
- [ ] **Step 2: Run them.** `go test -count=1 -run 'TestAVMsSkillMode|TestAVMsNameIsNotMerged|TestAVMIsNotAMember'
  ./internal/store/` Expected: FAIL (`ErrVMSetting` undefined).
- [ ] **Step 3: Implement.** `SetMachineSkillPolicyFor`: refuse a record with a parent before anything else; after
  the host's `UPDATE`, set the same mode on `parent_id=?`. `MergeMachinesFor`: refuse when the resolved source or
  destination is a VM's host name ("%s is a VM. It takes its name from its host."); where the host's `host` column is
  renamed, set each VM's to `substr(host,1,instr(host,'.')) || <new name>`. `enrolledHost`: `AND parent_id=''`.
  `compareForCoreAdd`: a VM is `ErrCoreAddChanged`.
- [ ] **Step 4: Run.** Same command. Expected: PASS.
- [ ] **Step 5: Write the failing controller test** `TestAVMIsNotOfferedWhatAMachineIs`: a VM whose host follows
  Core polls with `X-Reet-Core-Add: 1` and the reply has no `coreAdd`; `PATCH /api/v2/sync/skills/policy` for the VM
  answers 409 with the sentence; `POST /api/v2/machines/merge` naming the VM answers 4xx and renames nothing.
- [ ] **Step 6: Run it.** `go test -count=1 -run 'TestAVMIsNotOfferedWhatAMachineIs' ./internal/api/` Expected: FAIL.
- [ ] **Step 7: Implement.** The poll's `coreAdd` needs `a.ParentID == ""`; the policy handler maps `ErrVMSetting`.
- [ ] **Step 8: Run.** `go test -count=1 -run 'VM|Child|Merge|Policy|Software|Core' ./internal/store/ ./internal/api/`
  Expected: PASS.
- [ ] **Step 9: Commit.** `git commit -m "Refuse for a VM what is done to one machine"`

### Task 3: Machines folds a host's VMs under it

**Files:**
- Modify: `internal/api/sync.go` (`syncState` answers `vms`)
- Modify: `web/src/lib/api.ts` (`SyncAgent.parentId?`, `SyncState.vms?`), `web/src/lib/vmHost.ts`,
  `web/src/lib/vmHost.test.mjs`, `web/src/lib/MachineFleet.svelte`
- Test: `internal/api/vm_listings_test.go`, `web/tests/machine-vm-host.e2e.mjs`

**Interfaces:**
- Consumes: `SyncAgentsWithVMsFor` (task 1).
- Produces: `GET /api/v2/sync` answers `"vms": []store.SyncAgent` beside `"agents"` (which has none).
  `export function vmsOf(vms: { id: string; host: string; parentId?: string }[] | undefined, hostId: string):
  { id: string; name: string }[]` in `vmHost.ts`: the host's VMs by name, where `name` is the part of `host` before
  the first dot. `export function vmCount(n: number): string`: "1 VM", "2 VMs".

- [ ] **Step 1: Write the failing controller test** `TestTheSyncStateListsVMsApartFromMachines`: with a host and its
  VM, `GET /api/v2/sync` has one entry in `agents` (the host) and one in `vms` with `parentId` the host's id.
- [ ] **Step 2: Run it.** `go test -count=1 -run 'TestTheSyncStateListsVMsApart' ./internal/api/` Expected: FAIL.
- [ ] **Step 3: Implement** in `syncState`: read `SyncAgentsWithVMsFor` once and split on `ParentID`. `vms` is `[]`,
  never null.
- [ ] **Step 4: Run.** Same command. Expected: PASS.
- [ ] **Step 5: Write the failing unit test** in `vmHost.test.mjs`: `vmsOf` keeps only the host's, sorts by name and
  cuts the name at the first dot; `vmsOf(undefined, id)` is `[]`; `vmCount(1)` is "1 VM" and `vmCount(3)` "3 VMs".
- [ ] **Step 6: Run it.** `cd web && node --test src/lib/vmHost.test.mjs` Expected: FAIL (`vmsOf` is not exported).
- [ ] **Step 7: Implement** `vmsOf` and `vmCount`, and the two type fields in `api.ts`.
- [ ] **Step 8: Run.** Same command. Expected: PASS.
- [ ] **Step 9: Write the failing browser case** in `web/tests/machine-vm-host.e2e.mjs`: the sync fixture gains
  `vms` with two VMs of the first machine and one of another host; the first machine's card shows "2 VMs" and the
  two names, the second shows its one, a machine with none shows no VM line, and no VM has a card of its own.
- [ ] **Step 10: Run it** against a built UI (see AGENTS.md, "Browser suites"). Expected: FAIL (no "2 VMs").
- [ ] **Step 11: Implement** in `MachineFleet.svelte`: under the card's existing VM host block, when the host's agent
  has VMs, one line with `vmCount` and the names. It uses the classes and tokens the block above it uses.
- [ ] **Step 12: Run** the suite again, then `machines-fleet.e2e.mjs`. Expected: PASS. Look at it in light and dark
  at 390 px and desktop.
- [ ] **Step 13: Commit.** `git commit -m "Show a host's VMs under it on Machines"`

## After the last task

- [ ] `go vet ./...`, `gofmt -l internal cmd` (prints nothing), `GOOS=darwin go build ./...`.
- [ ] `go test -race -count=1 -timeout 40m ./internal/store/ ./internal/api/ ./internal/terminalbroker/`.
- [ ] `cd web && npm run check`.
- [ ] `docs/handoffs/log/MICRO-VM-6.md`: what changed, each place a VM is still listed on purpose (usage by
  session, the restore summary's count, skill activity), and what the machine side must still do.
- [ ] No changelog fragment: nothing a person sees changes until a VM can exist. The machine side's change says it.
