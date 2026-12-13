## MICRO-VM-SPIKE-1: the micro VM spike stopped before its first boot (13 December 2026)

Why. Part 0 of the design
(`docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`) is a spike on
a real Linux machine with KVM. It is the only thing standing between the design
and part 1, because nothing in the design has run with KVM. The plan is
`docs/superpowers/plans/2026-12-13-micro-vm-spike.md`.

What was found. The machine has a usable `/dev/kvm`: step 1 printed `root`,
`x86_64`, `kvm-ok`. The packages the plan installs were already present: QEMU
8.2.2, passt 0.0~git20240220.1e6f92b-1, cloud-image-utils 0.33-1 on Ubuntu
24.04.5 LTS, kernel 7.0.0-42-generic. The spike then stopped at task 1, step 5:
the two test ports, 8098 and 8099, were already held by processes started in an
earlier attempt at this spike, which this session did not start. The rules for
the spike say to stop and report a port already in use rather than pick another,
so no VM was booted and tasks 2 and 3 were not run. The session also ran as
`root`, not an ordinary user; as root, passt prints `Don't run as root.
Changing to nobody...` and serves, so a boot would not have tested the design's
"ordinary user with no `sudo`" boundary.

What was not checked. Every question the design's part 0 asks, except that KVM
is openable: a stock image booting with KVM and passt; `microvm` on x86-64 and
`q35` as its fallback; a qcow2 overlay per VM and two VMs from one base; the
guest reaching the internet while being kept off the host's loopback; reet in
the guest, enrolling and opening a session; which sign-in way works for which
agent and for GitHub; the six start timings and the 15-second target; and arm64
hosts, where `microvm` does not exist. The earlier non-KVM runs in the plan (a
container, software emulation) are the only boot evidence, and they are not this
machine.

Next. Free ports 8098 and 8099, or have the owner stop the two recorded listener
pids (`http1.pid`, `http2.pid` under `~/reet-vm-spike`) and their orphaned
`passt` processes, then run task 1, step 5 onwards. Run as an ordinary user who
can open `/dev/kvm`, not as root, so the ordinary-user boundary is tested. Then
tasks 2 and 3, and bring the findings back before part 1 is planned.
