# Micro VM: the controller's "make a VM" operation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A controller can ask a machine that hosts VMs to make one, and is told whether it was made and enrolled.

**Architecture:** A new machine-level operation, `vm_make`, under its own feature name `vm-make-v1`, wired the way
`repo_clone` is: a body pair in `internal/terminalproto`, the gate in `internal/agenthealth`, a handler in
`internal/terminalagent` that runs the work aside in a slot of its own, and a call on the broker. The work itself is a
closure from `internal/scan`, the only package that knows the machine's settings, its sign-ins and how a VM is
enrolled; it does what `reet agent vm start` does and, where the VM is not left enrolled with its sign-ins, destroys
what it made. Nothing calls the broker yet: the start of a session in a VM (the next slice) does.

**Tech Stack:** Go. No new dependency.

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, part 1, "Making one" and "The host's lock".

## Global Constraints

- British spelling, plain words. Doc lines at most 120 characters. Commit subjects are an imperative sentence with no
  prefix.
- A code or a secret is never in an answer, an event, a log or an error. `VMMakeResult.Detail` is the machine's own
  sentence about a failure and never holds a value of a sign-in or an enrolment code.
- A feature added to the terminal protocol is stripped for older peers by its negotiated name: `vm-make-v1` goes in
  the feature list in `internal/api/private_control.go` and in `TestPrivateControlAdvertisesWorktreeBesideLaunch`
  (`internal/api/terminal_worktree_test.go`).
- A locked host refuses to make a VM, also when the lock went on while the request waited its turn.
- The operation never starts, stops or destroys a VM it did not make in this call.
- No KVM in CI: the VM runner is reached only through the seams `vmHostFor`, `vmCheck` and `vmServe`.
- Windows is not a target of the machine's terminal code; `internal/terminalagent` builds on Linux and macOS only.

## Review Focus

1. The control connection ends while a VM is being made: the VM is destroyed, not left running with nobody told.
2. The name is one the host already has (a kept VM): the answer is `failed`, and that VM is neither started nor
   destroyed.
3. The machine is locked while the request waits behind another start: refused, nothing started.
4. A failure sentence with a control character or longer than 300 characters: the answer is still one the controller
   accepts (a refused answer would drop the link).
5. A VM that enrolled and did not take its sign-ins, or did not finish setting itself up: `failed`, and destroyed.

---

### Task 1: The wire types

**Files:**
- Create: `internal/terminalproto/vm_make.go`, `internal/terminalproto/vm_make_test.go`
- Modify: `internal/terminalproto/protocol.go` (`Capabilities`, `Validate`, `ValidateFor`, `Decode`)
- Modify: `internal/api/private_control.go` (feature list, `isPeerReply`), `internal/api/terminal_worktree_test.go`,
  `internal/api/private_link_test.go` / `private_test.go` where they list the machine's answers
- Modify: `internal/terminalbroker/broker.go` (late answers that are counted and dropped)

**Interfaces:**
- Produces:
  - `const VMMakeFeature = "vm-make-v1"`, `func SupportsVMMake(features string) bool`
  - `type VMMake struct { Name string "json:name" }`, kind `"vm_make"`, valid when `Name` matches
    `^[a-z0-9][a-z0-9-]{0,30}$`
  - `type VMMakeReason string` with `VMMakeBusy = "busy"`, `VMMakeDenied = "denied"`, `VMMakeTimedOut = "timed_out"`,
    `VMMakeFailed = "failed"`
  - `type VMMakeResult struct { Reason VMMakeReason "json:reason,omitempty"; Detail string "json:detail,omitempty" }`,
    kind `"vm_make_result"`; valid when `Reason` is empty or one of the four, and `Detail` is empty unless `Reason` is
    `failed`, and is plain text of at most `MaxVMMakeDetail = 300` characters
  - `Capabilities.VMMake bool` (`json:"vmMake,omitempty"`), refused by `ValidateFor` without `vm-make-v1`
  - Neither kind needs a session.

- [ ] **Step 1: Write the failing tests** in `vm_make_test.go`: `TestVMMakeFeatureToken`, `TestVMMakeNamesAreAHostsOwn`
  (valid: `vm-a41f`, `a`; invalid: empty, `Vm`, `-a`, `a/b`, `a.b`, 32 characters), `TestVMMakeResultValid` (each
  reason; a detail with `failed` only; a detail with a newline or 301 characters refused; an unknown reason refused),
  `TestVMMakeTravels` (Encode then Decode of both bodies with no session), `TestTheVMMakeCapabilityNeedsItsFeature`.
- [ ] **Step 2: Run** `go test -count=1 -run 'VMMake' ./internal/terminalproto/`. Expected: FAIL, undefined names.
- [ ] **Step 3: Implement** the file and the `protocol.go` changes; add the name to the controller's feature list and
  the worktree test's string in the same position; add `*terminalproto.VMMakeResult` to `isPeerReply` and to the
  broker's late answers.
- [ ] **Step 4: Run** `go test -count=1 ./internal/terminalproto/ && go test -count=1 -run
      'PrivateControl|PeerRepl|KeepsTheLink' ./internal/api/`.
  Expected: PASS.
- [ ] **Step 5: Commit** "Add the request a controller makes a VM with".

### Task 2: The machine answers it

**Files:**
- Modify: `internal/agenthealth/agent.go` (negotiation, `terminalFeatures`, `capabilitiesFor`, `gateMachineRequests`,
  `unavailable`), `internal/agenthealth/lock_test.go` (`lockDecisions`)
- Create: `internal/agenthealth/vm_make_test.go`
- Modify: `internal/terminalhost/manager.go` (`ManagerOptions.MakeVM`)
- Modify: `internal/terminalagent/agent.go` (`bodyFeatureError`, the dispatcher's switch, slot and counter)
- Create: `internal/terminalagent/conn_vm.go`, `internal/terminalagent/vm_make_test.go`

**Interfaces:**
- Consumes: Task 1's bodies and `Capabilities.VMMake`.
- Produces:
  - `terminalhost.ManagerOptions.MakeVM func(ctx context.Context, name string) terminalproto.VMMakeResult` (nil where
    the machine cannot)
  - The capability: `VMMake` is true when `vm-make-v1` was negotiated and the machine reports hosting VMs
    (`vmHost(cfg) != nil`), so it follows `reet agent vm on` and `off` as the report does.
  - `func (r *agentReq) handleVMMake(op *terminalproto.VMMake) error`: `denied` without terminal consent or without
    `MakeVM`; else `aside` with `vmSlot`, `&vmsRunning`, `vmMakeAnswerAfter = 3 * time.Minute`, busy and timed-out
    bodies. The work's context ends 15 seconds before `vmMakeAnswerAfter`, so work that is too slow is told to stop
    before the controller is told it timed out.

- [ ] **Step 1: Write the failing tests.** `agenthealth`: `TestVMMakeFollowsTheControllerAdvertisement`,
  `TestVMMakeCapabilityFollowsTheMachinesVMs` (off: no capability; on: capability), `TestAVMMakeWithVMsOffIsDenied`
  (the gate answers `denied` and forwards nothing), `TestVMMakeUnavailableIsBusy`, and a `lockDecisions` entry: refused
  while locked. `terminalagent`: `TestVMMakeRequiresTheNegotiatedFeature`, `TestVMMakeRequiresTerminalAccess`,
  `TestVMMakeAnswersWhatTheMachineSays`, `TestASecondVMMakeIsBusy`, `TestAMachineThatCannotMakeVMsDeniesOne`,
  `TestASlowVMMakeIsToldToStopBeforeItTimesOut` (with the wait shortened: the work's context is done before the
  timed-out answer is sent).
- [ ] **Step 2: Run** `go test -count=1 -run 'VMMake|Lock' ./internal/agenthealth/ ./internal/terminalagent/`.
  Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same command, then `go test -count=1 ./internal/agenthealth/ ./internal/terminalagent/`.
  Expected: PASS.
- [ ] **Step 5: Commit** "Answer a controller that asks for a VM".

### Task 3: The machine makes it

**Files:**
- Modify: `internal/scan/agent_vm.go` (`vmMake`, and the enrolment request shared with `start`),
  `internal/scan/agent_terminal_control.go` and `agent_terminal_control_other.go` and `agent.go` (pass the version,
  set `MakeVM`)
- Modify: `internal/scan/agent_vm_test.go`

**Interfaces:**
- Consumes: `ManagerOptions.MakeVM`; `vmHostFor`, `vmCheck`, `vmServe`, `lockedNow`, `agentRequestContext`.
- Produces:
  - `func vmEnrolment(ctx context.Context, c agentConfig, name, version string, as *atomic.Pointer[string]) func()
    (vmhost.Enrolment, error)`:
    the closure `start` has today, moved out unchanged.
  - `func vmMake(config, version string) func(context.Context, string) terminalproto.VMMakeResult`. In order: settings
    unreadable or VMs off → `denied`; `vmCheck` finds something → `failed` with it; the host already has the name →
    `failed`, "This machine already has a VM called NAME."; `h.Refuse` reads the lock; `h.Start` fails → `failed` with
    its words; then `vmServe` under the caller's context with the machine's sign-ins and `vmEnrolment`. Made and
    answered is: no error, `Enrolled`, not `Unfinished`. Anything else destroys the VM (`h.Destroy`) and is `failed`
    with one sentence: the controller's refusal, "NAME did not enrol.", "NAME enrolled and did not finish setting
    itself up.", "NAME did not take its sign-ins.", or "NAME did not answer; was the template made before this reet
    could enrol VMs?". A sentence is made plain (control characters dropped) and cut to 300 characters.

- [ ] **Step 1: Write the failing tests:** `TestAControllerMakesAVM` (started, enrolled with the host's request,
  sign-ins handed, empty reason), `TestAControllerIsDeniedAVMWhileVMsAreOff`, `TestAVMIsNotMadeWhereOneCannotBeHosted`,
  `TestAControllerCannotRemakeAVMTheHostHas` (not started, not destroyed), `TestALockedMachineMakesNoVM`,
  `TestAVMThatDoesNotEnrolIsDestroyed` (table: refused by the controller, handed and silent, unfinished, sign-ins not
  taken, never asked), `TestAVMIsDestroyedWhenItsControllerStopsListening` (context cancelled),
  `TestAFailureSentenceIsOneTheControllerAccepts` (a start error with a newline and 400 characters gives a valid
  `VMMakeResult`).
- [ ] **Step 2: Run** `go test -count=1 -run 'Controller|VMThat|VMIs|LockedMachineMakes|FailureSentence'
      ./internal/scan/`.
  Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -count=1 -race -run 'VM|Controller|Guest' ./internal/scan/`, then
  `go test -count=1 ./internal/scan/`. Expected: PASS.
- [ ] **Step 5: Commit** "Make a VM when the controller asks".

### Task 4: The controller's call, and the notes

**Files:**
- Create: `internal/terminalbroker/vm_make.go`, `internal/terminalbroker/vm_make_test.go`
- Modify: `internal/terminalbroker/browse_test.go` (the fake machine's list of forwarded kinds), and the API
  fixture's list in `internal/api/terminal_browse_test.go` if it refuses an unlisted kind
- Create: `docs/handoffs/log/MICRO-VM-8.md`

**Interfaces:**
- Consumes: Task 1's bodies.
- Produces:
  - `var VMMakeCallTimeout = 3*time.Minute + 15*time.Second`
  - `var ErrVMMakeUnsupported = errors.New("machine does not make VMs for its controller")`
  - `func (b *Broker) MakeVM(ctx context.Context, uid int64, agent string, req terminalproto.VMMake)
    (terminalproto.VMMakeResult, error)`:
    `ErrInvalid` for a bad name, `ErrOffline`, a locked machine as `store.LockedError`, `ErrVMMakeUnsupported` without
    the capability (nothing sent), else the machine's answer as it came.

- [ ] **Step 1: Write the failing tests:** `TestMakeVMIsForwardedExactlyAndNeedsTheCapability`,
  `TestMakeVMReturnsTheMachinesRefusal`, `TestMakeVMRefusesABadNameBeforeAnythingIsSent`,
  `TestMakeVMOnALockedMachineSaysLocked`.
- [ ] **Step 2: Run** `go test -count=1 -run 'MakeVM' ./internal/terminalbroker/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -count=1 ./internal/terminalbroker/`. Expected: PASS.
- [ ] **Step 5: Write the handoff entry** (what is new, what was checked, what was not, what is left). No changelog
  fragment: nothing a person running reet would notice yet.
- [ ] **Step 6: Commit** "Let the controller ask a machine for a VM".

## After the last task

- `go vet ./... && gofmt -l internal cmd` (expected: no output), `GOOS=darwin go build ./...`.
- `go test -count=1 ./internal/terminalproto/ ./internal/agenthealth/ ./internal/terminalagent/ ./internal/scan/
  ./internal/terminalbroker/ ./internal/vmhost/`
  and `go test -count=1 -run 'Private|Terminal|Lock' ./internal/api/`. Expected: PASS.
- `awk 'length>120{print FILENAME": "FNR}' docs/handoffs/log/MICRO-VM-8.md` (expected: no output).
