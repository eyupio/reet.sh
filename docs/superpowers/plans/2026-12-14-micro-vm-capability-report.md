# A machine says whether it can host VMs: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A machine whose owner turned VMs on tells its controller whether it can host them, what is missing, when
its template was made, its limits and the names of the sign-ins its VMs are handed, and Machines shows that.

**Architecture:** The report is one optional field of the capabilities a machine already sends on its private
connection (`terminalproto.Capabilities`), behind a new negotiated feature name, so an older controller or agent never
sees it. The controller stores capabilities as one JSON value and serves them whole on `/api/v2/machines/health`, so
it needs no table and no handler. The machine builds the report from what `reet agent vm status` already reads.

**Tech stack:** Go (`internal/terminalproto`, `internal/agenthealth`, `internal/scan`, `internal/api`), Svelte and
TypeScript (`web/src/lib`).

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, part 1, "What a machine can do".

## Global constraints

- The feature name is `vm-host-v1`. The field is `vmHost`, sent only on a connection that negotiated the name: the
  controller's decoder refuses a field it does not know.
- Names of sign-ins only. No value leaves the machine, in the report or in an error.
- A machine with VMs off sends no report, and Machines says nothing about VMs for it.
- Building the report must never hold up the machine's other switches (the lock above all): the check resolves the
  controller's name, which can take seconds, so it runs apart and the report uses its last answer.
- A report the protocol would refuse is not sent; the connection carries on without it.
- British spelling, plain words, no em dashes in UI copy. Colours from the design tokens. `web/src/lib/terminal/api.ts`
  takes no new import.
- A VM is not a machine: nothing else that lists machines changes.

## Review focus

1. An older controller (does not advertise `vm-host-v1`) or an older agent: the connection is made as before and no
   `vmHost` is sent or expected.
2. A stored record with a report must still read: `Capabilities.Validate()` derives the feature from the field.
3. A report that changes while connected (VMs turned on or off, a template made, a sign-in named) reaches the
   controller without a reconnect, and one that does not change sends nothing.
4. A slow or failing check (no DNS) does not delay the lock or the handshake; until a first answer there is no report.
5. Reasons are the machine's own text shown in the web: bounded in number and length, plain text, rendered as text.

---

### Task 1: the protocol's report, and the controller advertising it

**Files:**
- Create: `internal/terminalproto/vm_host.go`, `internal/terminalproto/vm_host_test.go`
- Modify: `internal/terminalproto/protocol.go` (`Capabilities`, `Validate`, `ValidateFor`),
  `internal/api/private_control.go` (`agreedControlFeatures`), `internal/api/terminal_worktree_test.go` (the exact
  feature string in `TestPrivateControlAdvertisesWorktreeBesideLaunch`)
- Test: `internal/terminalproto/vm_host_test.go`, `internal/api/vm_host_test.go`

**Interfaces:**
- Produces:
  ```go
  const VMHostFeature = "vm-host-v1"
  const MaxVMHostMissing = 12 // reasons, each at most 300 characters of plain text
  func SupportsVMHost(features string) bool
  type VMHost struct {
      Missing    []string `json:"missing,omitempty"`    // what keeps it from hosting VMs; none means it can
      TemplateAt int64    `json:"templateAt,omitempty"` // when the template was made, Unix seconds
      MaxVMs     int      `json:"maxVMs"`
      CPUs       int      `json:"cpus"`
      MemoryMiB  int      `json:"memoryMiB"`
      DiskGiB    int      `json:"diskGiB"`
      SignIns    []string `json:"signIns,omitempty"`    // names, sorted, at most 16
  }
  func (v VMHost) Valid() bool
  // on Capabilities:
  VMHost *VMHost `json:"vmHost,omitempty"`
  ```

- [ ] **Step 1: failing tests.** `TestVMHostValid`: valid for an empty report with limits 2/2/4096/20 and for one with
  12 reasons and 16 names; not valid for a 13th reason, an empty reason, a reason of 301 characters or with a newline,
  `TemplateAt` of -1, a limit of 0, a name `gh_token`, names out of order or repeated, 17 names.
  `TestCapabilitiesCarryAVMHostOnlyWithItsFeature`: a `Capabilities` that is otherwise valid for a health-only machine
  with `VMHost` set fails `ValidateFor("")`, passes `ValidateFor(VMHostFeature)`, passes `Validate()`, fails both with
  an invalid report, and survives `json.Marshal` then strict decode. In `internal/api`:
  `TestAMachinesVMReportIsServedWithItsHealth`, modelled on `TestALockedMachineSaysSinceWhen`: write capabilities with
  a report through `UpdateRemoteCapabilitiesFor`, and `GET /api/v2/machines/health` holds `"vmHost"` with its reason.
- [ ] **Step 2:** run them. Expected: FAIL (undefined `VMHost`).
- [ ] **Step 3:** write `vm_host.go`; add the field, the `Validate()` derivation and the `ValidateFor` rule
  (`c.VMHost != nil && (!SupportsVMHost(features) || !c.VMHost.Valid())` is `ErrInvalid`); add the name to
  `agreedControlFeatures` just before `AgentsFeature`, and to the worktree test's string in the same place.
- [ ] **Step 4:** `go test ./internal/terminalproto/ ./internal/api/ -run 'VMHost|VMReport|AdvertisesWorktree'`.
  Expected: PASS.
- [ ] **Step 5:** commit: "Give a machine's capabilities a report of whether it can host VMs".

### Task 2: the machine builds the report and sends it

**Files:**
- Modify: `internal/agenthealth/agent.go` (`AgentConfig.VMHost`, negotiation, `terminalFeatures`, `capabilitiesFor`,
  `consentControl`), `internal/scan/agent.go` (wire the callback), `internal/scan/agent_vm.go` (build the report)
- Test: `internal/agenthealth/agent_test.go` (or a new `vm_host_test.go` beside it), `internal/scan/agent_vm_test.go`

**Interfaces:**
- Consumes: Task 1's `VMHost`, `VMHostFeature`, `SupportsVMHost`; `vmHostFor`, `vmCheck(h, c, true)`,
  `vmSettings.limits()`, `vmSettings.signIns()` in `internal/scan/agent_vm.go`.
- Produces: `AgentConfig.VMHost func() *terminalproto.VMHost` (nil, or a nil result, sends none);
  `func vmHostReport(config string) func() *terminalproto.VMHost` in `internal/scan`.

- [ ] **Step 1: failing tests.**
  - `internal/scan`: `TestTheVMReportSaysWhatStatusSays`: with VMs off the report is nil; on, with a check seam that
    says two things are missing, limits set and sign-ins `B` and `A` named, the report (after its first check has
    run) holds those two reasons, the limits, `SignIns` `[A B]`, a `TemplateAt` equal to the template's mtime when one
    exists, is `Valid()`, and its JSON holds no value. `TestTheVMReportDoesNotWaitForItsCheck`: with a check seam that
    blocks, the callback returns within 100 ms with nil, and the report after the seam is released holds its answer.
  - `internal/agenthealth`: `TestAVMReportIsSentOnlyWhenNegotiated`: `capabilitiesFor` carries the report when the
    controller advertised `vm-host-v1` and not otherwise, and drops one that is not `Valid()`.
    `TestAChangedVMReportIsSentAgain`: beside the existing test of a changed lock, a report that changes between two
    consent polls sends one `Hello` carrying it, and an unchanged one sends none.
- [ ] **Step 2:** run them. Expected: FAIL (undefined).
- [ ] **Step 3:** implement. In `agenthealth`: a negotiated `vmHost` bool, the last report read kept on the config
  as the lock is, compared with `reflect.DeepEqual` in `consentControl` and put back when `ValidateFor` refuses. In
  `scan`: `vmHostReport` re-reads the enrolment each call (settings are cheap), and keeps the check's answer for a
  minute, refreshing it in a goroutine of its own, one at a time; no answer yet means no report.
- [ ] **Step 4:** `go test -race ./internal/agenthealth/ ./internal/scan/ -run 'VMReport|VMHost'`. Expected: PASS.
- [ ] **Step 5:** commit: "Report whether a machine can host VMs to its controller".

### Task 3: Machines shows it

**Files:**
- Create: `web/src/lib/vmHost.ts`, `web/src/lib/vmHost.test.mjs`
- Modify: `web/src/lib/terminal/api.ts` (the `Capabilities` type gains `vmHost?`), `web/src/lib/MachineFleet.svelte`
- Create: `changelog.d/machines-vm-host.md`, `docs/handoffs/log/MICRO-VM-4.md`
- Test: `web/src/lib/vmHost.test.mjs`, `web/tests/machines-fleet.e2e.mjs` (one more case)

**Interfaces:**
- Consumes: `capabilities.vmHost` on `/api/v2/machines/health`.
- Produces: `vmHostLine(report, ago): string` and `vmHostMissing(report): string[]`.

- [ ] **Step 1: failing unit test.** `vmHostLine(undefined)` is `''`; with no reasons and a template time it is
  `Can run VMs · template made 3 days ago` (through the caller's `ago`); with no reasons and no time, `Can run VMs`;
  with reasons, `Cannot run VMs yet`. `vmHostMissing` gives the reasons, at most 12.
- [ ] **Step 2:** `cd web && node --test src/lib/vmHost.test.mjs`. Expected: FAIL (no module).
- [ ] **Step 3:** write `vmHost.ts`; in `MachineFleet.svelte`, where a machine's health is read, a line with
  `vmHostLine`, and under it, when there are reasons, each as a line of text and the sentence
  `Run reet agent vm status on the machine for the same list.`; when it can, the limits and the sign-in names
  (`Hands each VM: A, B` or nothing). Text only, the card's own classes and tokens.
- [ ] **Step 4:** the unit test passes; add an e2e case with a health mock that has a report with one reason and one
  that can host; build, preview and run `web/tests/machines-fleet.e2e.mjs`. Expected: PASS. Look at light and dark,
  390 px and desktop.
- [ ] **Step 5:** changelog fragment and handoff entry; commit: "Show on Machines whether a machine can host VMs".

## After the last task

- `go vet ./...`, `gofmt -l internal cmd`, `go test -race -count=1 ./internal/terminalproto/ ./internal/agenthealth/
  ./internal/scan/ ./internal/api/`, `GOOS=darwin go build ./...`, `cd web && npm run check && npm test`.
