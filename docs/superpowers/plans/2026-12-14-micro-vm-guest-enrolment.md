# A VM enrols under its host at first boot: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `reet agent vm start NAME` makes a VM that enrols under its host by itself and runs its own agent with
terminal access, so the controller can reach it.

**Architecture:** The guest asks over the VM's own channel; the host asks its controller for a single-use child code
only then and answers with it and the host's settings; the guest enrols as its user with the commands a person would
run, and says how it went. The existing sign-in hand-over follows on the same channel and ends the conversation.

**Tech Stack:** Go (`internal/vmhost`, `internal/scan`), the template's first-boot script.

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, part 1, "Enrolling it".

## Global Constraints

- A code or a secret is never an argument, never printed, never in an error, a log or an event, on host or guest.
- The host hands the code only over the VM's channel (`chan.sock` in the VM's private directory).
- Nothing a guest sends is printed by the host: the host acts on fixed lines only.
- The VM's agent starts with terminal access on, follows its host's YOLO setting and its host's consent to file
  changes. It is not offered updates (the controller already refuses).
- A VM that does not enrol still runs; `start` says what happened and never fails for it.
- British spelling, plain words, no em dashes. Doc lines at most 120 characters.
- Out of scope, each a later slice: sign-ins reaching a VM's sessions (the services' environment is fixed when they
  are installed, and sign-ins are in memory only); the controller's "make a VM" operation; ending a VM (a destroyed
  VM's record stays, so its name cannot enrol again until its host is removed or the ending slice lands).

## Review Focus

1. The code and the VM's secret never appear in what `start` or the guest prints, in an argument list or an error.
2. A hostile guest cannot make the host print its text, ask the controller for more than one code a start, or keep
   `start` waiting past its limit; a long line is dropped.
3. A template made before this reet, or a host older than its template: neither side waits past its limit, and the
   VM runs.
4. A kept VM started again spends no code and does not enrol twice.
5. The controller's refusal (a host enrolled with a token, a name taken, the limit) is said in its own words and
   the VM still runs.

---

### Task 1: the channel carries an enrolment

**Files:**
- Modify: `internal/vmhost/signins.go` (the conversation), `internal/vmhost/host_linux.go` and `host_other.go`
  (`Host.Serve`)
- Test: `internal/vmhost/signins_test.go`

**Interfaces:**
- Produces:
  - `type Enrolment struct { Server, Code string; AllowApply, YoloOff bool }` (JSON `server`, `code`, `allowApply`,
    `yoloOff`)
  - `type Served struct { Asked, Enrolled bool; Refused error }`
  - `func Serve(ctx context.Context, channel io.ReadWriter, values map[string]string, enrol func() (Enrolment,
    error)) (Served, error)`: answers `reet-enrol?` with `reet-enrol <base64 JSON>`, or `reet-enrol no` when `enrol`
    is nil or fails (the failure is `Served.Refused`); calls `enrol` at most once; hears `reet-enrol ok` and
    `reet-enrol failed`; answers the sign-in question as `GiveSignIns` does, with `{}` when there are none; returns
    at `reet-signins ok`.
  - `GiveSignIns` stays, as `Serve` with no enrolment.
  - `func TakeEnrolment(ctx context.Context, channel io.ReadWriter) (*Enrolment, error)`: asks once a second; nil
    without an error on `no`; refuses an answer without a server or a code.
  - `func SayEnrolled(channel io.Writer, ok bool) error`
  - `func (h *Host) Serve(ctx context.Context, name string, values map[string]string, enrol func() (Enrolment,
    error)) (Served, error)` replaces `Host.GiveSignIns`.

- [ ] **Step 1: failing tests** in `signins_test.go`, over `net.Pipe`:
  - `TestAVMIsHandedItsEnrolmentOnce`: the guest asks three times before the host's `enrol` returns; `enrol` ran
    once; `TakeEnrolment` returns the server, code and both settings; after `SayEnrolled(true)` and a sign-in
    exchange `Serve` returns `Served{Asked: true, Enrolled: true}`.
  - `TestAHostWithNoEnrolmentSaysNo`: `enrol` nil, and `enrol` failing with `errors.New("refused")`: `TakeEnrolment`
    returns nil, nil; `Served.Refused` is the error in the second case.
  - `TestAGuestThatNeverAsksToEnrolIsServedItsSignIns`: only the sign-in exchange; `Served{}`; `enrol` never ran;
    with no values the guest gets an empty map.
  - `TestAGuestsOwnWordsAreNotActedOn`: lines `reet-enrol ok` before any ask, a 300-byte line and `reet-enrol
    <anything>` from the guest change nothing: `Enrolled` needs `Asked`, and `enrol` runs only on the exact ask.
  - `TestAnEnrolmentWithoutAServerOrCodeIsRefused` (guest side), its error holding neither.
- [ ] **Step 2:** `go test -count=1 -run 'Enrol|Guest|NoEnrolment' ./internal/vmhost/`. Expected: FAIL, undefined.
- [ ] **Step 3: implement** in `signins.go`; `Host.Serve` in `host_linux.go` is `GiveSignIns` renamed with the two
  more arguments; `host_other.go` gets the same stub its neighbours have.
- [ ] **Step 4:** `go test -count=1 ./internal/vmhost/`. Expected: PASS.
- [ ] **Step 5:** commit "Let a VM's channel carry an enrolment".

### Task 2: the host asks for the code when the guest asks

**Files:**
- Modify: `internal/scan/agent_vm.go` (`start`; the seam `vmGiveSignIns` becomes `vmServe`), `internal/scan/agent.go`
  (pass `version` to `runAgentVM`)
- Test: `internal/scan/agent_vm_test.go`

**Interfaces:**
- Consumes: `vmhost.Serve`, `vmhost.Served`, `vmhost.Enrolment`; `agentRequestContext(ctx, c,
  "/api/v2/sync/vm-enrolments", map[string]string{"name": name}, &struct{ Code, Host string }, version)`.
- Produces: `var vmServe = func(ctx, h *vmhost.Host, name string, values map[string]string, enrol func()
  (vmhost.Enrolment, error)) (vmhost.Served, error)`.

`start` always serves the channel, for `vmSignInWait`. What it prints after `Started NAME.`:
- enrolled: `NAME is enrolled as <host the controller answered>.`
- the controller refused: `NAME was not enrolled: <the controller's message>` (or `the controller could not be
  reached` for anything that is not the controller's answer)
- asked, handed and not enrolled: `NAME was handed an enrolment and did not enrol. Its console says why: <path of
  console.log>`
- then the sign-in lines as today, only when sign-ins are named.
- nothing came at all and no sign-ins are named: `NAME did not answer in <wait>. It is running, not enrolled; was its
  template made before this reet?`

- [ ] **Step 1: failing tests** (a fake controller with `httptest`, `vmServe` replaced):
  - `TestAgentVMStartEnrolsTheVMWhenItAsks`: the fake serve calls `enrol`; the controller saw one POST to the path
    with `{"name":"a"}` and the machine's id and secret headers; the enrolment holds the server, the code, the
    host's `AllowApply` and `YoloOff`; output is `Started a.\na is enrolled as a.<host>.\n` and never holds the code.
  - `TestAgentVMStartSaysWhyAVMWasNotEnrolled`: controller answers 403 with a message; 409; a closed server; the
    guest fails after being handed one. The VM is running after each; the code is in no output.
  - `TestAgentVMStartSpendsNoCodeForAGuestThatDoesNotAsk`: the fake serve returns `Served{}`: no request reached the
    controller, output `Started a.\n`.
  - Update `TestAgentVMStartHandsOverWhatIsNamed`, `…SaysWhenSignInsWereNotTaken` and the Ctrl-C test to the new seam.
- [ ] **Step 2:** `go test -count=1 -run 'AgentVMStart' ./internal/scan/`. Expected: FAIL.
- [ ] **Step 3: implement.**
- [ ] **Step 4:** `go test -count=1 -run 'AgentVM|VMReport|Lock' ./internal/scan/`. Expected: PASS.
- [ ] **Step 5:** commit "Ask for a VM's enrolment when its guest asks".

### Task 3: the guest enrols at its first boot

**Files:**
- Modify: `internal/scan/agent_vm.go` (`runVMTakeSignIns`), `internal/vmhost/prepare.go` (the unit)
- Test: `internal/scan/agent_vm_test.go`, `internal/vmhost/prepare_linux_test.go` or the script's existing test

**Interfaces:**
- Consumes: `vmhost.TakeEnrolment`, `vmhost.SayEnrolled`.
- Produces: `var vmGuestRun = func(ctx context.Context, owner string, env []string, args ...string) ([]byte,
  error)`: runs this reet as `owner` with `runuser -u owner --`, with exactly `env`. A new flag of `take-signins`,
  `--enrolment PATH` (default `<owner's home>/.config/reet/agent.json`).

Before it takes sign-ins, and only when the enrolment file is not there, the guest takes an enrolment and runs, as
its user, in order: `agent enroll --server S --skip-terminal-setup` (`--allow-apply` when the host allows; the code
in `REET_ENROL_CODE`), `agent terminal enable`, `terminal yolo off` (when the host's is off), `agent service
install`. It stops at the first that fails, says `ok` or `failed` to the host, and prints `REET-VM: enrolled` or
`REET-VM: not enrolled: <step> failed` with that step's output. Sign-ins are taken either way.

The environment: `HOME`, `USER`, `LOGNAME`, `PATH=/usr/local/bin:/usr/bin:/bin`, `XDG_RUNTIME_DIR=/run/user/<uid>`,
`DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/<uid>/bus`, and the code for the first command only.

The unit `reet-signins.service`: description "Enrol this VM and take what its host hands it"; `After=` and `Wants=`
`network-online.target`, `After=user@1000.service`; an `ExecStartPre` that waits up to 30 s for
`/run/user/1000/bus`; `TimeoutStartSec=300`.

- [ ] **Step 1: failing tests:**
  - `TestAGuestEnrolsAtItsFirstBoot`: the host end hands an enrolment (`AllowApply` and `YoloOff` set); `vmGuestRun`
    records. The four commands ran in order as the owner; the code is in the first command's environment and in no
    argument and no output; the host heard `ok`; output has `REET-VM: enrolled` then the sign-in line.
  - `TestAGuestThatIsEnrolledAsksForNoEnrolment`: the enrolment file exists: nothing ran, the host's `enrol` never
    ran, sign-ins still taken.
  - `TestAGuestSaysWhenItCouldNotEnrol`: the second command fails: the later ones did not run, the host heard
    `failed`, sign-ins still taken; a host that says `no`: nothing ran, `REET-VM: no enrolment came`.
  - The prepare script's test: the unit waits for the network and the user's bus.
- [ ] **Step 2:** run them. Expected: FAIL.
- [ ] **Step 3: implement.**
- [ ] **Step 4:** `go test -count=1 ./internal/scan/ ./internal/vmhost/`. Expected: PASS.
- [ ] **Step 5:** commit "Enrol a VM at its first boot".

### Task 4: say it

**Files:**
- Modify: the `vm` help text in `internal/scan/agent_vm.go`, `internal/cliui/commands.go` and
  `docs/cli-reference.md` if a test ties them
- Create: `changelog.d/agent-vm-enrols.md`, `docs/handoffs/log/MICRO-VM-7.md`

- [ ] **Step 1:** the help says a started VM enrols under this machine and appears under it in Machines.
- [ ] **Step 2:** the fragment, one bullet: what `start` now does, what the owner sees under Machines, that a VM
  made from an older template does not enrol until the template is prepared again, and that a controller's database
  is marked newer the first time a VM enrols, so an older reet no longer opens it.
- [ ] **Step 3:** the handoff entry, with the steps for the owner's machine (nothing here has KVM).
- [ ] **Step 4:** `go test -count=1 ./internal/cliui/... ./internal/scan/ ./internal/vmhost/`, `go vet ./...`,
  `gofmt -l internal cmd`, `GOOS=darwin go build ./...`. Expected: PASS, clean.
- [ ] **Step 5:** commit "Say that a started VM enrols".

## After the last task

`go test -count=1 ./internal/scan/... ./internal/vmhost/... ./internal/api/ -run 'VM|Enrol'` passes. One fresh review
of the whole branch with the Review Focus above.
