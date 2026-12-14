## MICRO-VM-1: the machine can make, stop and destroy a VM from the command line (14 December 2026)

Why. The design for agent sessions in micro VMs (`docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`) was
approved and its spike run. This is the first slice of its part 1, and the smallest that stands alone: the machine
side, with no controller change. The plan is `docs/superpowers/plans/2026-12-14-micro-vm-machine-side.md`.

What changed.

- `internal/vmhost`, new. `Check` lists, in words for the machine's owner, why a machine cannot host a VM yet (not
  Linux on x86-64, no `/dev/kvm`, a program missing, no template, not enrolled, or a controller on the machine itself,
  which a VM cannot reach). `Host` runs a VM as the spike did: `q35` with KVM, a qcow2 overlay on a read-only template,
  passt on a connected socket pair with the gateway mapping off, one virtio-serial channel, QEMU and passt each in a
  session of their own so they outlive the agent, and `-runas nobody` where the agent is root. `Stop` asks the guest to
  shut down over QEMU's control socket, waits, then ends QEMU; the disk is kept and `Start` boots it again. `Destroy`
  removes the VM's directory.
- A VM's process is known by its PID together with its start time from `/proc`. A signal goes only to a process that
  still matches both, so a PID reused after a host restart is never signalled.
- `reet agent vm status|on|off|limits|start|stop|destroy`, in `internal/scan/agent_vm.go`, with the setting kept in
  the enrolment file (`vms`). Off by default. `start` is refused while VMs are off, while the machine is locked, and
  while `Check` reports anything. `reet agent lock --end-sessions` also shuts running VMs down.
- VMs live under `~/.reet/vms`: `template.qcow2`, and one directory for each VM.

Decided on the way, and open to being changed.

- `reet agent lock --end-sessions` shuts VMs down on any machine that was ever set up for them, not only while VMs
  are on: `off` keeps running VMs running, and a lock that ends everything should end those too.
- A limit typed as `0` is refused. Stored, a zero means the default, so it would have changed nothing and said so
  nowhere.
- On a machine that is not Linux, listing VMs gives none and is not an error, so `status` there says why the machine
  cannot host one.

Found by a review of the whole branch, and fixed with a test each.

- A start cut short while it watched QEMU (Ctrl-C, a closed terminal) left both programs running with no record, so
  nothing in reet could stop, destroy or count that VM. The record is now written as soon as both have started, and
  `destroy` clears a directory that was left without one.
- `reet agent lock --end-sessions` could miss a VM that was being started, and `start` read the lock only once, before
  it waited its turn. Stopping every VM now lists them behind any start under way, and a start reads the lock again
  once it holds the machine's VMs to itself.
- A passt that exited at once went unnoticed and `start` reported a VM that had no network. Both programs are watched
  now, and the start fails with passt's own error.
- On a machine with no `/dev/kvm` at all, the check told the owner to join a group. It now says the machine does not
  offer KVM, and keeps the group advice for a device that exists and cannot be opened.

Checked. The unit tests of `internal/vmhost` and `internal/scan` with stand-in programs in place of QEMU and passt,
with the race detector: the arguments QEMU and passt get, the limit, a failing `qemu-img` and a failing QEMU leaving no
directory, a reused PID, names that are paths, a symbolic link among the VMs, and each command's refusals. `go vet
./...`; `gofmt`; the package builds for macOS.

A real guest, once, without KVM (`TestDeviceARealGuestBootsStopsAndStartsAgain`, software emulation, as root in a
container, the stock Ubuntu 24.04 minimal cloud image as the template): it reached `login:` in 53 seconds, QEMU ran as
`nobody`, the guest shut itself down 41 seconds after `Stop` asked it to (the console shows the kernel powering down,
well inside the 90-second grace), its kept disk booted to `login:` again in 46 seconds, and `Destroy` left nothing.
That test runs only where `REET_VM_DEVICE_IMAGE` names an image, so not in CI.

Not checked. Nothing here was run with KVM: the times above are emulation's and say nothing of a real machine. No
controller, page or session uses a VM yet. `internal/scan` does not build for Windows, before this change as after it.

For the owner, on a machine with KVM (not run in CI): put a stock cloud image at `~/.reet/vms/template.qcow2`, then
`reet agent vm on`, `reet agent vm status`, `reet agent vm start a`, `status` again, `reet agent vm stop a`,
`reet agent vm start a` and `reet agent vm destroy a --confirm`. While it runs, `ps -o user= -p <pid>` with the PID
from `~/.reet/vms/a/vm.json` should show `nobody` where the agent is root.

Known and left, each before the plan named. Before the agent service starts VMs (the controller's side): QEMU and
passt inherit the command's whole environment and working directory, and a service manager that ends a service's
whole group would end its VMs with it. Before a session runs in a VM: `console.log` has no size limit, so a guest
could fill the host's disk through its serial port. Before a template holds a sign-in: a `~/.reet/vms` made by hand
keeps the mode it was made with. Smaller: `reet agent vm limits` stores the defaults as numbers the first time it
changes one; `reet agent vm status` on a machine that is not enrolled gives the file error, not the check's line; the
count `lock --end-sessions` prints is of VMs it tried to shut down.

Next. The later plans, in order: making the template (`reet agent vm prepare`); sign-ins handed to a VM over its
channel; the capability report and the controller's "make a VM" operation; enrolling a VM as a child of its host;
ending, keeping and showing VMs.
