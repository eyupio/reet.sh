# A VM enrols as a child of its host: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A machine can ask its controller, with its own id and secret, for a single-use code that enrols one VM as
its child, and the VM's credential opens only what a session needs.

**Architecture:** The controller side only; no machine asks yet. A child code is an enrolment code that also holds its
host's id and the VM's name, so the VM spends it on the route every machine enrols on. The machine record gains its
host's id. The gate that lets a machine's id and secret open the machine routes holds a second, shorter list for a
record with a host.

**Tech stack:** Go, SQLite (`internal/store`), `net/http` (`internal/api`). No new dependency, no protocol change.

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, part 1, "Enrolling it".

## Global constraints

- British spelling and plain words. An error a person reads is a sentence.
- A code or a secret is never written to an event, a log or an error.
- "The host asks the controller, with its own machine credential, for a single-use enrolment for a child of itself."
- "A VM's credential is narrower than a machine's. It opens only what a session needs. It cannot import skills into
  the library, be the source of a setup copy, or change anything another machine receives." "A route not listed is
  refused."
- A VM "is not offered `reet` updates": its record has automatic updates off.
- A VM takes "its host's skill mode": copied at enrolment.
- "Removing a host removes its VMs' records, as removing any machine does."
- No new `REET_*` setting. Do not name other products.

## Review focus

1. A VM's credential on every route a machine's opens, on the public address and on the private listener: each is
   allowed or refused on purpose, and a machine route added later is refused for a VM until someone lists it.
2. One child code raced by two guests enrols one. Used, unknown and expired codes get one answer. A code that outlives
   its host enrols nothing.
3. Who may ask for a child code: only the id and secret, alone, of a machine enrolled with a code or from a signed-in
   browser, that is not itself a VM. Not a browser session, a personal token, an MCP credential, a VM, nor any machine
   on a controller without accounts.
4. A VM's name is the controller's: the guest cannot choose it, take an enrolled machine's name or replace a machine.
5. Removing a host takes its VMs' records, their live connections and its unspent child codes with it.

---

### Task 1: the store keeps a VM's host and makes and spends child codes

**Files:**
- Modify: `internal/store/store_sync_control.go` (`SyncAgent`, `agentCols`, `scanAgent`, `migrateSyncAgents`,
  `AuthenticateRemoteAgent`, `ControlSyncAgent`, `revokeSyncAgentTx`)
- Modify: `internal/store/store_enrol.go`
- Test: `internal/store/store_vm_enrol_test.go` (new)

**Interfaces:**
- Produces:
  - `SyncAgent.ParentID string` (`json:"parentId,omitempty"`): the id of the machine that hosts this VM, or "".
    Filled by every read of a machine, `AuthenticateRemoteAgent` included.
  - `var ErrNotAVMHost = errors.New("this machine cannot enrol VMs")`
  - `func (s *Store) CreateVMEnrolCode(uid int64, parentID, name, hash string, expiresAt int64, max int)
    (host string, err error)`
  - `func (s *Store) VMsOf(uid int64, parentID string) ([]SyncAgent, error)`
  - `EnrolWithCode` unchanged in signature; a code with a host enrols a child.

- [ ] **Step 1: Write the failing tests** in `internal/store/store_vm_enrol_test.go` (package `store_test`, opened
  with `storetest.Open`, a host made with `CreateEnrolCode` and `EnrolWithCode(…, "studio", …)`):

  - `TestAChildCodeEnrolsOneVMUnderItsHost`: `CreateVMEnrolCode(uid, host.ID, "vm-a41f", "child", future, 8)` returns
    `"vm-a41f.studio"`. Two goroutines call `EnrolWithCode("child", "anything-1"|"anything-2", "test", "", "")`:
    exactly one succeeds, the other gets `ErrEnrolCodeInvalid`. The winner has `Host == "vm-a41f.studio"`,
    `ParentID == host.ID`, `AutoUpdate == false`, `SkillPolicy == host.SkillPolicy`, `EnrolledVia == EnrolledByCode`.
    `VMsOf(uid, host.ID)` holds it and `VMsOf(uid, vm.ID)` is empty. `AuthenticateRemoteAgent(vm.ID, secret, "")`
    returns `ParentID == host.ID`.
  - `TestAVMTakesItsHostsSkillMode`: the host's `skill_policy` is changed first (use the store's own setter for a
    machine's skill policy); the VM enrolled after has the same value.
  - `TestOnlyAMachineThatCanHostMayHaveAChildCode`: `ErrNotAVMHost` for a parent id that is unknown, one of another
    account, one enrolled with `EnrollSyncAgentVia(…, EnrolledByToken)`, one with `EnrolledByOpen`, and a VM's own id.
    `ErrMachineName` for the names `""`, `"Upper"`, `"a b"`, `"-a"` and one of 32 characters.
    `ErrEnrolCodeLimit` for a ninth live code with `max` 8, counted for that host alone (a second host still gets one,
    and the account's own 20 are not touched by child codes, nor child codes by them).
  - `TestAChildCodeCannotTakeAMachinesName`: with a machine `vm-a41f.studio` already enrolled, `CreateVMEnrolCode`
    returns an `EnrolNameTaken`. With the name taken after the code was made, `EnrolWithCode` returns
    `EnrolNameTaken` even when `replaces` is that machine's id, and the machine's secret still works.
  - `TestRemovingAHostRemovesItsVMsAndItsCodes`: a host with one enrolled VM and one unspent child code;
    `ControlSyncAgent(uid, host.ID, "revoke")`. The VM's credential fails with `ErrUnknownMachine`, `SyncAgentsFor`
    is empty, and the unspent code gets `ErrEnrolCodeInvalid`.
  - `TestAVMIsNotOfferedUpdates`: `ControlSyncAgent(uid, vm.ID, "auto-update-on")` returns an error and the record
    still has `AutoUpdate == false`; `"pause"` and `"revoke"` on a VM work.

- [ ] **Step 2: Run them and see them fail**

  Run: `go test -count=1 -run 'VM|Child' ./internal/store/`
  Expected: FAIL to build, `st.CreateVMEnrolCode undefined`.

- [ ] **Step 3: Add the columns.** `sync_agents.parent_id TEXT NOT NULL DEFAULT ''` in `migrateSyncAgents`;
  `enrol_codes.parent_agent_id TEXT NOT NULL DEFAULT ''` and `enrol_codes.vm_name TEXT NOT NULL DEFAULT ''` by the
  same `hasColumn` pattern, after that table exists. Add `parent_id` to `agentCols`, `scanAgent` and the select in
  `AuthenticateRemoteAgent`.

- [ ] **Step 4: Implement `CreateVMEnrolCode` and `VMsOf`.** In one transaction: the parent is a machine of `uid`
  with `enrolled_via` `code` or `session` and `parent_id=''`, else `ErrNotAVMHost`; `name` matches
  `^[a-z0-9][a-z0-9-]{0,30}$` and `name + "." + parent.Host` passes `validMachineName`, else `ErrMachineName`; no
  machine of the account has that name (`COLLATE NOCASE`), else `EnrolNameTaken`; fewer than `max` live codes with
  this `parent_agent_id`, else `ErrEnrolCodeLimit`. `CreateEnrolCode` counts only codes with `parent_agent_id=''`.

- [ ] **Step 5: Teach `EnrolWithCode` the child path.** After the claim, read `parent_agent_id` and `vm_name` with
  `user_id`. With a parent: it must still be a machine of the account, else `ErrEnrolCodeInvalid`; the name is
  `vm_name + "." + parent.Host` whatever the request says; a taken name is `EnrolNameTaken` whatever `replaces` says;
  the insert sets `parent_id`, `auto_update=0` and the parent's `skill_policy`.

- [ ] **Step 6: Removal and updates.** `revokeSyncAgentTx` first revokes each machine whose `parent_id` is this id and
  deletes this id's unspent child codes. `ControlSyncAgent` refuses `auto-update-on` for a record with a parent:
  `A VM is renewed by refreshing its host's template, not updated.`

- [ ] **Step 7: Run the tests and see them pass**

  Run: `go test -race -count=1 -run 'VM|Child|Enrol' ./internal/store/`
  Expected: `ok`.

- [ ] **Step 8: Commit**

  ```bash
  git add internal/store
  git commit -m "Keep a VM's host on its machine record and make codes that enrol one"
  ```

### Task 2: a host asks for a child code, and a VM's credential is narrower

**Files:**
- Modify: `internal/api/enrol.go` (the route, `vmRoutes`, `vmRoute`), `internal/api/api.go` (the gate),
  `internal/api/sync_control.go` (registering the route, the enrolment event, revoke),
  `internal/api/sync.go` (`forgetMachine`), `internal/api/software_mirror.go`
- Test: `internal/api/vm_enrol_test.go` (new)

**Interfaces:**
- Consumes: `store.CreateVMEnrolCode`, `store.VMsOf`, `SyncAgent.ParentID`, `store.ErrNotAVMHost` (Task 1).
- Produces:
  - `POST /api/v2/sync/vm-enrolments`, body `{"name":"vm-a41f"}`, answer 201
    `{"code":"reet_enrol_…","expiresAt":<unix seconds>,"host":"vm-a41f.studio"}` with `Cache-Control: no-store`.
  - `var vmRoutes []string` and `func vmRoute(r *http.Request) bool`, beside `machineRoutes`.

- [ ] **Step 1: Write the failing tests** in `internal/api/vm_enrol_test.go`, on `newEnrolAccounts`, with a helper
  that enrols a host by code and returns its id and secret, and one that sends a request with a machine's
  `X-Reet-Agent` and `X-Reet-Agent-Key`:

  - `TestAHostEnrolsAVMAsItsChild`: the host's credential on the route with `{"name":"vm-a41f"}` gets 201, a code
    that starts `reet_enrol_`, `host` `vm-a41f.studio` and an expiry 14 to 15 minutes away. Enrolling with that code
    and `{"host":"not-this"}` gets 201 with `agent.host == "vm-a41f.studio"`, `agent.parentId` the host's id and
    `agent.autoUpdate == false`. The code a second time gets 401 and `badEnrolCode`. The account's events hold
    `vm-enrol-code-create` and a `machine-enrol` whose detail names the parent, and no event holds `reet_enrol_`.
  - `TestOnlyAMachinesOwnCredentialAsksForAChildCode`: 403 for the browser session, for the personal token alone,
    for the personal token with the host's machine headers, for the MCP token, and for a VM's credential (its message
    says a VM cannot enrol VMs). 400 for the names `""`, `"Upper"` and `"a b"`. 409 for a name already taken. 429 for
    a ninth live code.
  - `TestAVMsCredentialOpensOnlyWhatASessionNeeds`: a list in the test, `refusedForAVM`, of every `machineRoutes`
    entry not in `vmRoutes`. The test fails unless `vmRoutes` and `refusedForAVM` together are exactly
    `machineRoutes`, with nothing in both. Each refused route, asked with a VM's credential, gets 403 and
    `A VM's enrolment does not open this.`; the same route with the host's credential does not get that answer. Each
    allowed route with a VM's credential does not get that answer either. The exact lists:
    - allowed (`vmRoutes`): `POST /api/v2/sync/identity`, `POST /api/v2/sync/poll`, `POST /api/v2/sync/result`,
      `POST /api/v2/sync/private`, `POST /api/v2/sync/skills/report`,
      `GET /api/v2/skill-bundles/{bundle}/revisions/{revision}`.
    - refused: `POST /api/v2/sync/agents/update/stage`, the three `core-add` routes, the two `content-observations`
      routes, the six `skill-import` routes, `POST /api/import`, `POST /api/v2/sync/vm-enrolments`.
  - `TestAVMIsNotServedTheSoftwareArchive`: on the private listener, `GET /private/v1/software/artifact/<digest>`
    with a VM's credential gets 403; with the host's it gets what it got before. Build it on the existing software
    mirror test's fixture.
  - `TestRemovingAHostCutsItsVMs`: after `PATCH /api/v2/sync/agents` `{"id":<host>,"action":"revoke"}`, the VM's
    credential on `POST /api/v2/sync/identity` gets 401, and `GET /api/v2/sync` lists neither. The same through
    `DELETE /api/v2/machines?host=studio`.

- [ ] **Step 2: Run them and see them fail**

  Run: `go test -count=1 -run 'VM|Child' ./internal/api/`
  Expected: FAIL to build, `vmRoutes` undefined.

- [ ] **Step 3: The route.** `createVMEnrolCode` in `enrol.go`, registered in `sync_control.go` and added to
  `machineRoutes`. It answers only a request whose machine id and secret alone authenticated it
  (`authenticatedMachine`); anything else gets 403 and
  `Only an enrolled machine can enrol a VM, with its own id and secret. A machine enrolled with a personal token
  cannot: run reet agent enroll --again on it with a code from Machines, Add a machine.` (one line).
  A VM gets 403 and `A VM cannot enrol VMs.` Constants: `vmEnrolCodeLife = 15 * time.Minute`,
  `maxVMEnrolCodes = 8`. The limiter key is `"vm-enrol-code:" + agent.ID`. Map `ErrMachineName` to 400,
  `EnrolNameTaken` to 409 with its text, `ErrEnrolCodeLimit` to 429, `ErrNotAVMHost` to 403. Event
  `vm-enrol-code-create` with the host's id and the VM's name.

- [ ] **Step 4: The gate.** `vmRoutes`, a mux of them and `vmRoute`, as `machineRoutes` has. In the gate in `api.go`,
  after `machineUser` accepts: a record with `ParentID` on a route that is not a `vmRoute` gets 403 and
  `A VM's enrolment does not open this.`

- [ ] **Step 5: The private listener.** `privateSoftwareArtifact` refuses a record with `ParentID` with 403. Hello,
  control and terminal data stay open to a VM.

- [ ] **Step 6: Events and removal.** The `machine-enrol` event gains `"parent"` when the record has one.
  `controlSyncAgent` (revoke) and `forgetMachine` read the host's VMs with `VMsOf` before the change, end their
  sessions where the host's are ended, and call `terminals.Revoke` for each after.

- [ ] **Step 7: Run the tests and see them pass**

  Run: `go test -race -count=1 -run 'VM|Child|Enrol|Machine' ./internal/api/`
  Expected: `ok`.

- [ ] **Step 8: Commit**

  ```bash
  git add internal/api
  git commit -m "Let a host ask for a code that enrols a VM, and narrow what a VM's credential opens"
  ```

## After the last task

- [ ] `go test -race -count=1 ./internal/store/ ./internal/api/` (the store needs `-timeout=40m`). Expected: `ok`.
- [ ] `go vet ./...` and `gofmt -l internal cmd`. Expected: no output.
- [ ] `docs/handoffs/log/MICRO-VM-5.md`: what changed, what was decided, what was not checked, what is left (VMs are
  still listed as machines everywhere a machine is; the machine side that asks for the code; whether a database that
  holds VMs may be opened by an older controller).
- [ ] No changelog fragment: nothing a person running reet would notice until a machine asks for a code.
