# Micro VMs: sign-ins handed to a VM when it starts

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** the owner of a machine names values its VMs may have (an API key, a GitHub token), and each VM is handed
them over its own channel when it starts, into memory only.

**Architecture:** the values are named environment variables the owner types on the machine; they are kept in the
machine's private enrolment file and never shown again. `internal/vmhost` gains the two ends of a small exchange over
a VM's virtio-serial channel: the guest asks, the host answers with the values, the guest says it has them.
`reet agent vm start` runs the host's end after the VM has booted. The guest's end is reet itself, started at boot by
a unit the template gets from `prepare`, and it writes the values to a file under `/run`, which is memory. The
controller is not touched.

**Tech Stack:** Go standard library, and `golang.org/x/term` (already a dependency) through
`internal/clientconfig` for a prompt that does not echo.

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, part 1, "Sign-ins". Findings:
`docs/research/micro-vm-spike.md`, question 5. Earlier slices:
`docs/superpowers/plans/2026-12-14-micro-vm-machine-side.md` and
`docs/superpowers/plans/2026-12-14-micro-vm-template-prepare.md`.

Later plans, in order: the capability report and the controller's "make a VM" operation; enrolling a VM as a child of
its host, where the guest's reet gives the values to the sessions it starts; ending, keeping and showing VMs. A
subscription login's access token is a separate spike.

## Global Constraints

- Everything in the earlier slices' Global Constraints still binds: no root-owned component on the host, nothing of
  the host's filesystem shared into a VM, no new `REET_*` setting, nothing under `internal/api`, `internal/store` or
  `web/` changes.
- Decided 14 December 2026: the proven sign-ins first. API keys and the GitHub token are handed to each VM when it
  starts. Nothing goes into the template or onto the first-boot disc.
- What goes into a VM is the named values that make up a sign-in, never a file of an agent's (spec, from the spike).
  reet reads no agent's own files to find one: the owner gives each value.
- A value is never written to a command line, the console, a log, an error or `status`. Only names are shown.
- In the guest the values live under `/run` only, so a kept disk and a template hold none, and they are handed again
  at each start.
- A sign-in is one named value: a name of 1 to 64 characters, capital letters, digits and `_`, starting with a
  letter; a value of 1 to 8192 bytes on one line, with no control character. At most 16 on a machine.
- British spelling, plain words. Stop a process by its PID; never `pkill`.

## Review Focus

1. A guest that never asks (an older template, a guest that is slow or broken): `start` still starts the VM, waits no
   longer than its limit, and says the sign-ins were not taken. With nothing named, `start` does not wait at all.
2. What the guest sends is not trusted: a long line, bytes that are no line, or an endless stream must not grow the
   host's memory, hang it past its limit, or make it send a value before the guest's own question.
3. A value that would break a line or an environment (a newline, a NUL, 9 KiB) is refused when it is set, and so is a
   17th name. The refusal does not repeat the value.
4. No path shows a value: `status`, `signin` output, errors from a failed hand-over, the guest's console line.
5. Ctrl-C while `start` waits leaves the VM running and says so; starting a kept disk again hands the values again.

---

### Task 1: The exchange over the channel

**Files:**
- Create: `internal/vmhost/signins.go`, `internal/vmhost/signins_test.go`

**Interfaces:**
- Produces:
  - `func ValidSignIn(name, value string) error` (the rule in Global Constraints; its error names the name, never the
    value).
  - `func GiveSignIns(ctx context.Context, channel io.ReadWriter, values map[string]string) error` (the host's end).
    It reads lines of at most 256 bytes; on the line `reet-signins?` it writes one line,
    `reet-signins ` followed by the base64 of the values as a JSON object; on `reet-signins ok` it returns nil. Any
    other line, and any longer one, is dropped unread. It returns `ctx.Err()` when the context ends, and
    `io.ErrUnexpectedEOF` when the channel closes first.
  - `func TakeSignIns(ctx context.Context, channel io.ReadWriter) (map[string]string, error)` (the guest's end). It
    writes `reet-signins?` once a second until a line starting `reet-signins ` arrives (at most 512 KiB), checks every
    pair with `ValidSignIn` and the count, writes `reet-signins ok`, and returns the values. A line that does not
    decode is an error; it is not retried.
  - The caller closes the channel to unblock a read: both functions return promptly once `ctx` ends only when the
    channel's `Read` returns, so each starts one goroutine that closes the channel, if it is an `io.Closer`, when
    `ctx` ends.

- [ ] **Step 1: Write the failing tests** in `signins_test.go`, each over `net.Pipe()` or a Unix socket pair:
  `TestSignInsCrossTheChannel` (two values, one with `$`, quotes, `=` and non-ASCII letters, arrive unchanged; the
  host returns nil only after the guest's ok); `TestTheHostSendsNothingBeforeItIsAsked` (a guest end that writes a
  megabyte with no newline, then `reet-signins? x`, then garbage lines: nothing is written to it, until the exact
  question); `TestTheHostStopsWaitingWhenToldTo` (context cancelled after 100 ms: `context.Canceled` within a second;
  channel closed: `io.ErrUnexpectedEOF`); `TestTheGuestRefusesWhatIsNotSignIns` (not base64, not JSON, a name in
  lower case, a value with a newline, 17 pairs: an error that holds no value, and no `ok` written);
  `TestTheGuestGivesUpWhenNothingComes` (context of 300 ms: `context.DeadlineExceeded`, and at least one question
  was written); `TestValidSignIn` (the limits at their edges).
- [ ] **Step 2: Run** `go test ./internal/vmhost/ -run 'SignIn'`. Expected: FAIL, undefined functions.
- [ ] **Step 3: Implement** in `signins.go` (no build tag: nothing in it is Linux's).
- [ ] **Step 4: Run** `go test -race -count=1 ./internal/vmhost/`. Expected: PASS.
- [ ] **Step 5: Commit** `Hand named values to a guest over its channel`.

### Task 2: The owner names them, and `start` hands them

**Files:**
- Modify: `internal/vmhost/host.go`, `internal/vmhost/host_linux.go`, `internal/vmhost/host_other.go`,
  `internal/vmhost/host_linux_test.go`, `internal/scan/agent_vm.go`, `internal/scan/agent_vm_test.go`,
  `internal/cliui/commands.go`, `docs/cli-reference.md` (regenerated)

**Interfaces:**
- Consumes `ValidSignIn`, `GiveSignIns`.
- Produces `func (h *Host) GiveSignIns(ctx context.Context, name string, values map[string]string) error`: finds the
  running VM, dials `<Dir>/<name>/chan.sock` (trying again for as long as QEMU has not made it), and runs
  `GiveSignIns` on the connection. A VM that is not running is an error that says so.
- `vmSettings` gains `SignIns map[string]string` (`json:"signIns,omitempty"`).
- `reet agent vm signin set NAME` reads the value from the terminal without echo (prompt `Value for NAME: `), or from
  standard input when that is not a terminal (one trailing newline dropped), checks it, and stores it:
  `Each VM started from now on is handed NAME.` `reet agent vm signin remove NAME`: `NAME is no longer handed to
  VMs. VMs that are running keep it until they stop.`; a name that is not set is an error.
- `status` gains, after the template line: `Sign-ins handed to each VM: NAME, NAME` (sorted) or `Sign-ins handed to
  each VM: none`.
- `start`: after `Started NAME.`, when any is named, it runs `vmGiveSignIns` with a limit of `vmSignInWait` (2
  minutes; a variable, so tests shorten it) and a context that Ctrl-C ends, then prints `Handed over: NAME, NAME.`
  On the limit: `NAME did not take its sign-ins in 2m0s. It is running without them; was its template made before
  this reet?` On Ctrl-C: `Stopped waiting. NAME is running without its sign-ins.` Neither is an error of `start`.
- Seams: `var vmGiveSignIns = func(ctx context.Context, h *vmhost.Host, name string, values map[string]string) error`
  and `var vmSecretIn io.Reader = os.Stdin`.

- [ ] **Step 1: Write the failing tests:** in `host_linux_test.go`, `TestSignInsAreGivenOverTheVMsOwnSocket` (the
  test listens on `chan.sock` in the VM's directory as QEMU would, plays the guest with `TakeSignIns`, and gets the
  values; a VM that is not running is refused); in `agent_vm_test.go`, `TestAgentVMSignInsAreSetAndRemoved` (piped
  value stored with its newline dropped; `status` names it and never holds the value; a bad name, a value with a
  newline in its middle, an empty value, a 17th name and removing a name that is not set are refused, and no
  refusal holds the value; the enrolment's other fields are unchanged), `TestAgentVMStartHandsOverWhatIsNamed` (the
  seam gets the VM's name and the values, and the last line is `Handed over: A, B.`; with nothing named the seam is
  never called), `TestAgentVMStartSaysWhenSignInsWereNotTaken` (the seam waits for its context: with `vmSignInWait`
  at 50 ms the VM is running, `start` returns nil and prints the limit's line).
- [ ] **Step 2: Run** them and see them fail. **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -race -count=1 ./internal/vmhost/ ./internal/scan/ ./internal/cliui/`, regenerate the
  command reference, `go vet ./...`, `gofmt -l internal cmd`,
  `GOOS=darwin go build ./internal/vmhost/ ./internal/scan/`.
- [ ] **Step 5: Commit** `Let a machine's owner name sign-ins and hand them to a VM at its start`.

### Task 3: The guest takes them

**Files:**
- Modify: `internal/scan/agent_vm.go`, `internal/scan/agent_vm_test.go`, `internal/vmhost/prepare.go`,
  `internal/vmhost/prepare_linux_test.go`, `internal/vmhost/device_linux_test.go`
- Create: `changelog.d/agent-vm-sign-ins.md`, `docs/handoffs/log/MICRO-VM-3.md`

**Interfaces:**
- Consumes `TakeSignIns`.
- `reet agent vm take-signins [--port PATH] [--to PATH] [--for USER] [--wait DURATION]`, run in a guest by root, not
  on an enrolled machine: it needs no enrolment file. Defaults: `/dev/virtio-ports/reet.0`,
  `/run/reet/signins.json`, `ubuntu`, `60s`. It writes the values as one JSON object to a new file with mode 0600,
  owned by that user, in a directory with mode 0755, moved into place whole, and prints `REET-VM: sign-ins NAME NAME`
  (sorted). When nothing comes it prints `REET-VM: no sign-ins came` and is not an error. It is not listed in the
  usage line: it is the guest's half, not a command for a person.
- The guest script in `prepareUserData` installs and enables `reet-signins.service` (after the `reet-grow` step,
  under the step name `making each VM take its sign-ins when it starts`): `Type=oneshot`,
  `ExecStart=/bin/sh -c '/usr/local/bin/reet agent vm take-signins > /dev/ttyS0 2>&1'`,
  `WantedBy=multi-user.target`.

- [ ] **Step 1: Write the failing tests:** `TestAgentVMTakeSignInsWritesThemForTheGuestsUser` (a Unix socket stands
  for the port and the test plays the host with `vmhost.GiveSignIns`; `--for` is the test's own user: the file holds
  the values, has mode 0600, and the output is `REET-VM: sign-ins A B`; with `--wait 200ms` and a silent host:
  `REET-VM: no sign-ins came`, no file, no error; no enrolment file is needed); the unit's lines added to
  `TestPrepareUserDataSaysWhatTheGuestDoes`.
- [ ] **Step 2: Run** them and see them fail. **Step 3: Implement.**
- [ ] **Step 4: Extend** `TestDeviceATemplateIsPreparedAndAVMBootsFromIt`: after the VM is started,
  `h.GiveSignIns` with two values and a five-minute limit returns nil, and the VM's console shows
  `REET-VM: sign-ins A_KEY B_TOKEN`. Run it here with `REET_VM_DEVICE_ACCEL=tcg` and record the result in the
  handoff entry.
- [ ] **Step 5: Run** the three packages with `-race`, `go vet ./...`, `gofmt -l internal cmd`.
- [ ] **Step 6: Write** the changelog fragment and the handoff entry (what a value is, where it lives on the host and
  in the guest, that no session uses it yet, the owner's steps on a machine with KVM); commit `Have each VM take the
  sign-ins its host hands it`.
