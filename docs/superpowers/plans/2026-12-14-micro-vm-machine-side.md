# Micro VMs, machine side: the runner and its commands

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The reet machine agent can say whether its machine can host VMs, and can make, list, stop, start again and
destroy a VM from a template, from the command line, within limits its owner sets.

**Architecture:** A new package, `internal/vmhost`, owns everything about a VM on the machine: the check, the limits,
and a `Host` that runs QEMU and passt as the spike did (`q35` with KVM, a qcow2 overlay on a read-only template, passt
on a socket pair with the gateway mapping off, one virtio-serial channel, QEMU detached and never root once the guest
runs). `internal/scan` gains one file with the `reet agent vm` command, which is all that reaches it for now. The
controller is not touched: asking for a VM from the controller, enrolling it and showing it are later plans.

**Tech Stack:** Go standard library only. `qemu-system-x86_64`, `qemu-img` and `passt` are run as programs.

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, part 1. Findings it rests on:
`docs/research/micro-vm-spike.md`.

This is the first of several plans for part 1. Later plans, in order: preparing the template (`reet agent vm prepare`:
the pinned image, reet and the agents installed, where reet finds them); sign-ins handed to a VM over its channel (API
keys and the GitHub token only, decided 14 December 2026); the capability report and the controller's "make a VM"
operation; enrolling a VM as a child of its host with a narrower credential; ending, keeping and showing VMs.

## Global Constraints

- Linux on x86-64 with KVM only. Any other machine keeps working as today and says why it cannot host a VM.
- The machine agent stays an ordinary user's process; nothing here needs more than access to `/dev/kvm`. Where the
  agent is root, QEMU is started with `-runas` and passt gives up root by itself: neither is root once the guest runs.
- QEMU and passt are joined by a connected socket pair, one end each, with passt's `--no-map-gw`. No socket file for
  the network.
- Nothing of the host's filesystem is shared into a VM.
- QEMU is started detached, so a restart of the machine agent does not end a VM.
- A machine whose controller is at `localhost` or at any of the machine's own addresses cannot host VMs and says so;
  no opening is made for it (decided 14 December 2026).
- Defaults: 2 VMs at once, 2 CPUs, 4 GiB of memory and a 20 GiB thin disk for each.
- A start that cannot use KVM fails with QEMU's own error. It never falls back to software emulation.
- No new `REET_*` setting. Nothing under `internal/api`, `internal/store` or `web/` changes.
- Tests cannot assume KVM, QEMU or passt: the programs are paths on the `Host`, and tests point them at stand-ins.
- British spelling, plain words. Stop a process by its PID; never `pkill`.
- "VM only" (refusing an agent on the host) is not in this plan: it would stop every agent on the machine until
  sessions can run in a VM.

## Review Focus

1. A machine without KVM or without QEMU: `start` must fail with the program's own error, leave no half-made VM
   behind, and never start a slow emulated guest. (Task 2)
2. A VM name that is a path (`../x`, `a/b`), empty or 200 characters long: refused before anything touches the disk.
   (Task 1, used by tasks 2 and 3)
3. A recorded process id that is gone, or now belongs to some other program (after a host restart): the VM lists as
   stopped, `start` boots its kept disk, and `stop` and `destroy` never signal a process that is not that VM's. (Tasks
   2 and 3)
4. One VM more than the limit, or `qemu-img` failing (disk full): refused with the count or the program's error, and no
   VM directory left. (Task 2)
5. `destroy` without `--confirm`, of a name that does not exist, or of a directory that is a link to somewhere else:
   refused, and nothing outside the VMs directory is removed. (Tasks 3 and 4)
6. A locked machine: `start` is refused. (Task 4)

---

### Task 1: Limits, names and the check

**Files:**
- Create: `internal/vmhost/check.go`, `internal/vmhost/check_test.go`

**Interfaces:**
- Produces:
  - `type Limits struct{ MaxVMs, CPUs, MemoryMiB, DiskGiB int }`
  - `func (l Limits) WithDefaults() Limits`: a zero field becomes 2, 2, 4096, 20.
  - `func (l Limits) Valid() error`: after defaults, `MaxVMs` 1 to 16, `CPUs` 1 to 32, `MemoryMiB` 512 to 65536,
    `DiskGiB` 5 to 500; the error names the field and its range.
  - `func ValidName(name string) error`: `^[a-z0-9][a-z0-9-]{0,30}$`.
  - `type Env struct{ GOOS, GOARCH string; OpenKVM func() error; LookPath func(string) (string, error); Template
    string; Stat func(string) (os.FileInfo, error); Server string; Resolve func(host string) ([]net.IP, error);
    OwnAddrs func() ([]net.IP, error) }`
  - `func LocalEnv(template, server string) Env`: the real machine.
  - `func Check(e Env) []string`: what is missing, in a fixed order; empty means the machine can host VMs.

The lines `Check` returns, exactly:

| Condition | Line |
| --- | --- |
| `GOOS != "linux"` (the only line then) | `VMs need Linux; this machine runs <GOOS>.` |
| `GOARCH != "amd64"` (the only line then) | `VMs need an x86-64 machine for now; this one is <GOARCH>.` |
| `OpenKVM` fails | `This user cannot open /dev/kvm. Root must add the user to the group that owns it once (usually: usermod -aG kvm USER), then log in again.` |
| a program is not found | `<program> is not installed.` for `qemu-system-x86_64`, `qemu-img`, `passt`, in that order |
| the template is missing | `There is no template yet at <Template>.` |
| `Server` is empty | `This machine is not enrolled with a controller.` |
| the controller's host is loopback or resolves to one of `OwnAddrs` | `The controller at <Server> is on this machine, and a VM cannot reach its own host. Give the controller an address that is not this machine's.` |

A controller host that does not resolve is not reported: the machine cannot tell where it is.

- [ ] **Step 1: Write the failing tests** in `check_test.go`: `TestLimitsDefaultsAndRanges` (zero value becomes
  2/2/4096/20; `MaxVMs: 17`, `CPUs: 0` after an explicit `-1`, `MemoryMiB: 100`, `DiskGiB: 501` each give an error
  naming the field), `TestValidName` (accepts `a`, `vm-a41f`; refuses ``, `-a`, `A`, `a/b`, `../x`, `a.b` and a
  32-character name), `TestCheckSaysWhatIsMissing` (a table over `Env`: all present gives no lines; each row of the
  table above gives exactly its line; not Linux gives one line only), and
  `TestCheckRefusesAControllerOnThisMachine` (`https://localhost:8080`, `http://127.0.0.1`, `https://[::1]`, and a
  name that `Resolve` maps to an address in `OwnAddrs` are refused; a name that resolves elsewhere and a name that does
  not resolve are not).
- [ ] **Step 2: Run** `go test ./internal/vmhost/` and see it fail to build.
- [ ] **Step 3: Implement** `check.go`. `OpenKVM` in `LocalEnv` opens `/dev/kvm` read-write and closes it.
- [ ] **Step 4: Run** `go test ./internal/vmhost/` and see it pass.
- [ ] **Step 5: Commit** `Say whether a machine can host a VM and what is missing`.

### Task 2: Start and list

**Files:**
- Create: `internal/vmhost/host.go` (types and what every platform builds), `internal/vmhost/host_linux.go`,
  `internal/vmhost/host_other.go` (every method returns `errors.New("VMs need Linux")`),
  `internal/vmhost/host_linux_test.go`

**Interfaces:**
- Consumes: `Limits`, `ValidName` from task 1.
- Produces:
  - `type Host struct{ Dir string; Limits Limits; QEMU, QEMUImg, Passt string; RunAs string; Accel string }`
  - `func New(home string, limits Limits) (*Host, error)`: `Dir` is `<home>/.reet/vms`, the programs come from
    `exec.LookPath`, `Accel` is `kvm`, `RunAs` is `nobody` when the effective user is root and empty otherwise.
    `// shortcut: every root agent's VM shares the user nobody, give each VM a user of its own before VMs hold
    sign-ins.`
  - `func (h *Host) Template() string`: `<Dir>/template.qcow2`.
  - `type VM struct{ Name string; Running bool; PID int; StartedAt time.Time; DiskBytes int64 }`
  - `func (h *Host) Start(name string) (VM, error)`
  - `func (h *Host) List() ([]VM, error)`: sorted by name; a directory without a readable `vm.json` is skipped.

Layout under `Dir` (mode 0700, as is each VM's directory): `template.qcow2`, and for each VM `<name>/disk.qcow2`,
`console.log`, `chan.sock`, `qmp.sock`, `passt.log` and `vm.json`
(`{"name","base","qemuPid","qemuStart","passtPid","passtStart","startedAt"}`, mode 0600, written to a temporary file
and renamed). `qemuStart` and `passtStart` are each process's start time as the kernel gives it, field 22 of
`/proc/<pid>/stat`.

`Start`, in order: `ValidName`; refuse a running VM of that name (`<name> is already running`); refuse when
`Limits.MaxVMs` VMs are running (`This machine runs at most <n> VMs at once and <n> are running.`); when the VM has no
directory, make it and run `qemu-img create -q -f qcow2 -b <template> -F qcow2 <disk> <DiskGiB>G`; then make the
socket pair, start passt and QEMU, each in a session of its own (`Setsid`), and write `vm.json`. A VM that has a
directory and is not running boots its kept disk again and no overlay is made. When anything fails for a VM whose
directory this call made, the directory is removed and both programs it started are stopped by their PIDs.

The programs' arguments, which are the ones the spike ran:

```
passt -f -F 3 --no-map-gw                      (its end of the pair is file 3; output to passt.log)
qemu-system-x86_64 -M q35 -accel <Accel> -cpu host -smp <CPUs> -m <MemoryMiB> -display none -no-reboot
  -serial file:<console.log>
  -drive file=<disk.qcow2>,if=none,id=d0,format=qcow2 -device virtio-blk-pci,drive=d0
  -netdev socket,id=n0,fd=3 -device virtio-net-pci,netdev=n0
  -device virtio-serial-pci -chardev socket,id=c0,path=<chan.sock>,server=on,wait=off
  -device virtserialport,chardev=c0,name=reet.0
  -qmp unix:<qmp.sock>,server=on,wait=off
  [-runas <RunAs>]
```

`-cpu` is `max` when `Accel` is not `kvm` (only a device check sets that). After starting QEMU, `Start` waits up to
3 seconds: if QEMU has exited, the error is its standard error (`QEMU did not start: <text>`).

A recorded PID is the VM's only while `/proc/<pid>/stat` still gives the recorded start time
(`func sameProcess(pid int, start uint64) bool`). A VM is running when that holds for its QEMU. That one test is the
guard for Review Focus 3 and is the only way this package decides a process is a VM's, for QEMU and for passt.

- [ ] **Step 1: Write the failing tests** in `host_linux_test.go`. A helper `standIns(t)` writes three shell scripts
  into `t.TempDir()` and returns a `*Host` using them: `qemu-img` appends its arguments to a file and creates the disk;
  `passt` and `qemu` append their arguments to a file and wait for a signal (`trap 'exit 0' TERM; sleep 600 & wait`);
  an environment variable makes the `qemu` stand-in print `no KVM here` to standard error and exit 1.
  - `TestStartMakesAnOverlayAndRunsBothPrograms`: after `Start("a")`, `qemu-img` was given `-b <template>` and `20G`,
    QEMU was given `-accel kvm`, `-smp 2`, `-m 4096`, `fd=3` and no `-runas`, passt was given `--no-map-gw`, `vm.json`
    is mode 0600, and `List` reports `a` running with QEMU's PID.
  - `TestStartAsRootTellsQEMUToChangeUser`: with `RunAs: "nobody"`, QEMU's arguments end with `-runas nobody`.
  - `TestStartFailsWithQEMUsOwnErrorAndLeavesNothing`: with the failing stand-in the error contains `no KVM here`,
    the VM's directory is gone and the passt stand-in has exited.
  - `TestStartRefusesOneMoreThanTheLimit`: `MaxVMs: 1`, second `Start` fails with `at most 1` and makes no directory.
  - `TestStartRefusesABadNameBeforeTouchingTheDisk`: `Start("../x")` fails and `Dir` holds nothing new.
  - `TestAStoppedVMStartsAgainFromItsKeptDisk`: kill the QEMU stand-in by its PID, `List` reports `a` not running,
    `Start("a")` succeeds and `qemu-img` was run once only.
  - `TestAReusedPIDIsNotTakenForTheVM`: rewrite `vm.json` with the test's own PID and the old start time; `List`
    reports not running.
  - `TestAFailedOverlayLeavesNoDirectory`: a `qemu-img` stand-in that exits 1 with `No space left`.
- [ ] **Step 2: Run** `go test ./internal/vmhost/` and see it fail to build.
- [ ] **Step 3: Implement** `host.go`, `host_linux.go`, `host_other.go`.
- [ ] **Step 4: Run** `go test -race ./internal/vmhost/` and `GOOS=darwin go build ./internal/vmhost/` and
  `GOOS=windows go build ./internal/vmhost/`; all pass.
- [ ] **Step 5: Commit** `Start a VM from the template and list the machine's VMs`.

### Task 3: Stop and destroy

**Files:**
- Modify: `internal/vmhost/host.go`, `internal/vmhost/host_linux.go`, `internal/vmhost/host_other.go`
- Test: `internal/vmhost/host_linux_test.go`

**Interfaces:**
- Produces:
  - `func (h *Host) Stop(name string, grace time.Duration) error`: asks the guest to power down over QMP
    (`{"execute":"qmp_capabilities"}` then `{"execute":"system_powerdown"}` on `qmp.sock`), waits up to `grace` for
    QEMU to exit, then sends QEMU `SIGTERM`, then stops passt. The disk is kept. Stopping a VM that is not running is
    not an error. Each signal goes only to a PID that passes task 2's `sameProcess`.
  - `func (h *Host) StopAll(grace time.Duration) (int, error)`: stops every running VM, returns how many.
  - `func (h *Host) Destroy(name string) error`: `Stop` with no grace, then removes the VM's directory. Refuses a name
    with no VM (`There is no VM named <name>.`) and a directory that is a symbolic link.
  - `func powerDown(qmpSocket string) error` (unexported): the QMP exchange, tested alone.

- [ ] **Step 1: Write the failing tests**:
  - `TestPowerDownSpeaksQMP`: a listener in the test sends the greeting `{"QMP":{}}`, expects the two commands in
    order and answers `{"return":{}}` to each.
  - `TestStopFallsBackToASignalAndKeepsTheDisk`: the stand-in has no QMP socket; `Stop("a", 200*time.Millisecond)`
    returns nil, both stand-ins have exited, `disk.qcow2` is still there and `List` reports not running.
  - `TestStopNeverSignalsAProcessThatIsNotTheVMs`: put the PID of a `sleep` the test started into `vm.json`, keeping
    the recorded start times; after `Stop` that `sleep` is still alive.
  - `TestDestroyRemovesOnlyTheVMsDirectory`: a second VM and the template are untouched; `Destroy("nope")` gives the
    "no VM named" error; a symbolic link `Dir/evil` to another directory is refused and its target is intact.
  - `TestStopAllStopsEveryRunningVM`: two running, returns 2.
- [ ] **Step 2: Run** and see them fail.
- [ ] **Step 3: Implement.** After the QMP command, poll `sameProcess` for QEMU every 100 ms until `grace` is spent.
- [ ] **Step 4: Run** `go test -race ./internal/vmhost/`; pass.
- [ ] **Step 5: Commit** `Stop a VM keeping its disk, and destroy one`.

### Task 4: `reet agent vm`

**Files:**
- Create: `internal/scan/agent_vm.go`, `internal/scan/agent_vm_test.go`
- Modify: `internal/scan/agent.go` (the `VMs` field, the dispatch and the usage line),
  `internal/scan/agent_lock.go` (`--end-sessions` also shuts VMs down), `internal/cliui/commands.go`,
  `docs/cli-reference.md` (regenerated: `go run ./cmd/command-reference > docs/cli-reference.md`)
- Create: `changelog.d/agent-vm-commands.md`, `docs/handoffs/log/MICRO-VM-1.md`

**Interfaces:**
- Consumes: `vmhost.Limits`, `vmhost.Check`, `vmhost.LocalEnv`, `vmhost.New` and the `Host` methods.
- Produces:
  - `agentConfig.VMs *vmSettings` (`json:"vms,omitempty"`), `type vmSettings struct{ On bool; MaxVMs, CPUs,
    MemoryMiB, DiskGiB int }` with lower-camel JSON names, zero meaning the default.
  - `func runAgentVM(args []string, out io.Writer) error`, called from `runAgentInput` for `action == "vm"`.
  - `var vmHostFor = func(c agentConfig) (*vmhost.Host, error)`: tests replace it.

Usage: `reet agent vm status|on|off|limits|start NAME|stop NAME|destroy NAME --confirm [--config PATH]; limits
[--vms N] [--cpus N] [--memory-mib N] [--disk-gib N]`.

| Command | Does | Prints |
| --- | --- | --- |
| `status` | nothing | `VMs on this machine: on\|off`, then `Can host VMs: yes` or `Cannot host VMs yet:` and each line of `Check` indented, then `Limits: 2 VMs at once, 2 CPUs, 4096 MiB, 20 GiB disk each`, then one line per VM: `<name>  running since <time>\|stopped  <size>` |
| `on`, `off` | sets `VMs.On` | `VMs are on for <host>.` (and the "cannot host yet" lines if any) or `VMs are off for <host>. Running VMs keep running; stop them with reet agent vm stop.` |
| `limits` with flags | sets the given limits after `Valid` | the `Limits:` line |
| `start NAME` | refuses when off (`VMs are off on this machine. Turn them on with reet agent vm on.`), when locked (`This machine is locked. Run reet agent unlock first.`) and when `Check` reports anything (the lines); else `Host.Start` | `Started <name>.` |
| `stop NAME` | `Host.Stop(name, 60*time.Second)` | `Stopped <name>. Its disk is kept.` |
| `destroy NAME` | without `--confirm`: error `destroy deletes the VM's disk and whatever on it exists nowhere else; add --confirm`; else `Host.Destroy` | `Destroyed <name>.` |

`reet agent lock --end-sessions`, after ending sessions and where VMs are on: `Host.StopAll(60*time.Second)`, then
`Shut down <n> VMs on this machine. Their disks are kept.`

`cliui` entry: `{Name: "agent vm", Title: "Virtual machines", Summary: "Whether this machine can host VMs, its
limits and its VMs; on, off, limits, start, stop and destroy change them", Args: []string{"agent", "vm", "status"}}`.

- [ ] **Step 1: Write the failing tests** in `agent_vm_test.go`, with a private config in `t.TempDir()` and `vmHostFor`
  returning a `Host` over stand-in programs: `TestAgentVMStatusSaysWhatIsMissing`, `TestAgentVMOnAndOffArePersisted`,
  `TestAgentVMLimitsRefuseAValueOutOfRange` (`--vms 99` fails and the stored value is unchanged),
  `TestAgentVMStartIsRefusedWhenOffOrLocked`, `TestAgentVMDestroyNeedsConfirm`, and
  `TestLockEndSessionsShutsVMsDown`.
- [ ] **Step 2: Run** `go test ./internal/scan/ -run 'AgentVM|LockEndSessions'` and see them fail.
- [ ] **Step 3: Implement.** Follow `agent_disk_housekeeping.go` for the flag set and `editAgentConfig` for every
  write.
- [ ] **Step 4: Run** `go test ./internal/scan/ ./internal/cliui/ ./internal/vmhost/`, regenerate the command
  reference, `go vet ./...` and `gofmt -l internal cmd`; all clean.
- [ ] **Step 5: Write** the changelog fragment and the handoff entry, then commit `Add reet agent vm to make and
  manage VMs on a machine`.

### Task 5: The real thing, once

**Files:**
- Create: `internal/vmhost/device_linux_test.go`

**Interfaces:**
- Consumes: `Host` from tasks 2 and 3.

`TestDeviceARealGuestBootsStopsAndStartsAgain` runs only when `REET_VM_DEVICE_IMAGE` names a stock cloud image; it
is not run in CI, and the handoff entry says so. `REET_VM_DEVICE_ACCEL` (default `kvm`) may be `tcg` on a machine
without KVM. It copies the image to the template, `Start`s `d`, waits up to 5 minutes for `login:` in `console.log`,
`Stop`s it with a 90-second grace and checks QEMU exited before the grace ran out (the guest obeyed the power button),
`Start`s it again and sees `login:` a second time (a kept disk boots), then `Destroy`s it.

- [ ] **Step 1: Write the test.**
- [ ] **Step 2: Run it** with `tcg` on the build machine and record the result and the times in the handoff entry.
- [ ] **Step 3: Commit** `Check a real guest boots, stops and starts again`.
- [ ] **Step 4: Owner's device check with KVM**, listed in the handoff entry as not run in CI: put the stock image at
  `~/.reet/vms/template.qcow2`, then `reet agent vm on`, `status`, `start a`, `status`, `stop a`, `start a`,
  `destroy a --confirm`, and while it runs `ps -o user= -p <pid>` shows QEMU as `nobody` on a root agent.
