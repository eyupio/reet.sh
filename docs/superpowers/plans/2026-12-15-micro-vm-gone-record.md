# Keep a destroyed VM's record, marked gone: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Destroying a VM keeps its sessions and their transcripts readable, and the VM stops being a VM anywhere
else.

**Architecture:** A VM's record (`sync_agents`) gains `gone_at`. Destroying a VM that has a session the person can
still open marks the record gone in one transaction instead of deleting it; a VM with none is deleted as before. A
gone record has no secret, is not listed or counted as a VM, and is deleted when its last session is archived or its
host is removed.

**Tech stack:** Go, SQLite (`internal/store`), the controller's API (`internal/api`).

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, "Ending one" (the paragraph that starts
"Destroying a VM deletes its disk and its secret and keeps its record").

## Global constraints

- British spelling, plain words, no em dashes in sentences a person reads.
- A secret is never written to an event, a log or an error.
- Removing a host removes its VMs' records, gone ones too, as removing any machine does.
- No web change in this slice: the web already takes its VMs from the `vms` list this slice filters.

## Review focus

1. A copy of a destroyed VM's disk comes back and its agent calls in with its old secret: every route refuses it.
2. A VM destroyed while a session on it is running: the session reads as ended, not as running or working for ever.
3. A person destroys `dev` and starts a new `dev` on the same host: the new one enrols, the old sessions stay.
4. The host of a gone VM is renamed or removed: no name clash, and removal takes the gone record and transcripts.
5. A session is started or a chat continued on a gone VM's id: the answer says the VM was destroyed.

---

### Task 1: mark a VM gone in the store

**Files:**
- Modify: `internal/store/store_sync_control.go`, `internal/store/store_enrol.go`, `internal/store/store_terminal.go`
- Test: `internal/store/store_vm_gone_test.go` (new)

**Interfaces:**
- Produces: `SyncAgent.GoneAt int64` (`json:"goneAt,omitempty"`), read by `scanAgent` (`agentCols` gains `gone_at`).
- Produces: `func (s *Store) MarkVMGone(uid int64, id string) error`. `ErrUnknownMachine` for an id that is not one
  of the account's VMs. A VM with no unarchived session is deleted through `revokeSyncAgentTx`. Otherwise, in one
  transaction: `gone_at=now()`, `secret_hash=''`; its queued and running jobs end as cancelled ("VM destroyed.");
  its desk panes are cleared (`clearDeskSessionsForAgentTx`); its `folder_projects` and
  `remote_agent_capabilities` rows go; its sessions in `creating`, `running` or `end_requested` become `ended` with
  `updated_at=now()`. Marking a gone VM again changes nothing.
- Produces: `VMsOf` and the VM count in `CreateVMEnrolCode` leave gone records out. `SyncAgentsWithVMsFor` keeps
  them (it is how a session's machine is named). `AgentSecretHash` answers not found for a gone record.
- Produces: `vmNameFreeTx` lets a new VM take a gone VM's name: the gone record is renamed
  `NAME~<first 6 of its id>.HOST` (`~` is not valid in a VM's name, so it clashes with none).
- Produces: `archiveTerminalTx` ends by deleting (through `revokeSyncAgentTx`) the session's machine when it is gone
  and has no unarchived session left.

- [ ] **Step 1: write the failing tests** in `store_vm_gone_test.go`, using `vmUnder` and `ReserveTerminalCreateFor`
  (see `store_agents_home_test.go`):
  - `TestADestroyedVMKeepsItsSessionsAndTranscripts`: a VM with a running session and one stored chat event;
    `MarkVMGone`; the session is still in `TerminalSessionsFor` with state `ended`, `TerminalChatEventsFor` still has
    the event, `SyncAgentsWithVMsFor` has the record with `GoneAt>0`, `VMsOf(host)` is empty.
  - `TestADestroyedVMCannotSignInAgain`: after `MarkVMGone`, `AuthenticateSyncAgent` with the VM's id and secret is
    `ErrUnknownMachine`, and `AgentSecretHash` answers `false`.
  - `TestADestroyedVMWithNothingToReadIsRemoved`: no session; `MarkVMGone`; `SyncAgentsWithVMsFor` has only the host.
  - `TestOnlyAVMIsMarkedGone`: `MarkVMGone(uid, host.ID)` is `ErrUnknownMachine` and the host still signs in.
  - `TestAGoneVMFreesItsPlaceAndItsName`: `MaxVMsPerHost=1`; a VM with a session marked gone; a new child code for
    the same name is given and enrols; the old record's host has `~` in it and its session is still listed.
  - `TestAGoneVMGoesWhenItsLastSessionIsArchived`: two sessions, VM marked gone, archive one (record stays),
    archive the other (record and its chat events are gone).
  - `TestRemovingAHostRemovesItsGoneVMs`: VM with a session marked gone; `RevokeSyncAgent(host)`; no record left
    and `TerminalChatEventsFor` for the session is empty.
- [ ] **Step 2: run them.** `go test -count=1 -run 'Gone|Destroyed|OnlyAVMIsMarked' ./internal/store/`
  Expected: FAIL to compile (`MarkVMGone` undefined, `GoneAt` undefined).
- [ ] **Step 3: implement** what the Interfaces block lists. The column is one more line in the column list at
  `store_sync_control.go:86` (`gone_at INTEGER NOT NULL DEFAULT 0`).
- [ ] **Step 4: run them.** Same command. Expected: PASS. Then `go test -count=1 ./internal/store/`. Expected: PASS.
- [ ] **Step 5: commit.** "Keep a destroyed VM's record, marked gone, while it has sessions to read"

### Task 2: destroy marks the record, and nothing starts on a gone VM

**Files:**
- Modify: `internal/api/sync_control.go` (`removeVM`, `vmHostOf`), `internal/api/sync.go` (`vms` list),
  `internal/api/terminal.go` (`terminalCreate`), `internal/api/terminal_chat.go` (`terminalChatReattach`)
- Test: `internal/api/vm_gone_test.go` (new)

**Interfaces:**
- Consumes: `Store.MarkVMGone`, `SyncAgent.GoneAt`.
- Produces: `removeVM` calls `MarkVMGone` in place of `RevokeSyncAgent`, then cuts the VM's connection.
- Produces: `vmHostOf` answers `ok=false` for a gone record; the `vms` list of `GET /api/v2/sync` leaves gone
  records out.
- Produces: `func (s *server) goneVM(uid int64, agentID string) string`: the sentence
  `NAME was destroyed, so nothing can start on it. What its sessions said is still here to read.` for a gone VM, and
  `""` otherwise. `terminalCreate` and `terminalChatReattach` answer 409 with it (code `vm_destroyed`) before they
  ask the broker.

- [ ] **Step 1: write the failing tests** in `vm_gone_test.go`, using `vmDestroyFixture`, `addVM`, `destroy`:
  - `TestDestroyingAVMKeepsWhatItsSessionsSaid`: a VM with a reserved session and a stored chat event; destroy
    answers 200; the session is in `TerminalSessionsFor` as `ended`; the chat event is still stored; the response's
    `vms` is empty; the event `vm-destroy` is recorded.
  - `TestNothingStartsOnADestroyedVM`: after that destroy, `POST` the session create route with the VM's id answers
    409 with code `vm_destroyed`, and the chat reattach route for the old session answers the same.
  - `TestADestroyedVMIsNotDestroyedTwice`: a second destroy of the same id answers 400 "Only a VM can be destroyed
    from here." and the host is asked once.
- [ ] **Step 2: run them.** `go test -count=1 -run 'Destroy' ./internal/api/`
  Expected: FAIL (the session is gone after destroy; no `vm_destroyed` code).
- [ ] **Step 3: implement** what the Interfaces block lists.
- [ ] **Step 4: run them.** Same command, then `go test -count=1 -run 'VM|Clone|Sync|Terminal' ./internal/api/`.
  Expected: PASS.
- [ ] **Step 5: commit.** "Destroy a VM without losing what its sessions said"

### Task 3: notes

**Files:**
- Create: `docs/handoffs/log/MICRO-VM-13.md`, `changelog.d/vm-destroy-keeps-history.md`

- [ ] **Step 1:** write both, in the form of `docs/handoffs/log/MICRO-VM-12.md` and `changelog.d/README.md`. The
  handoff names what is left: the web does not yet say a session's VM was destroyed, **Continue** on such a chat is
  refused where the design starts a new VM, a destroyed chat's transcript has no closing line, and a gone record an
  archived outcome still names goes with its last archived session.
- [ ] **Step 2:** `go vet ./... && gofmt -l internal cmd && GOOS=darwin go build ./...` Expected: no output.
- [ ] **Step 3: commit.** "Record that a destroyed VM keeps its history"
