## MICRO-VM-SPIKE-1: the micro VM spike booted a real VM and measured it (13 December 2026)

Why. Part 0 of the design
(`docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`) is a spike on
a real Linux machine with KVM, to show that an agent session can run in a QEMU
VM started by an ordinary user. Nothing in the design had run with KVM, and the
hypervisor choice stood only if the spike passed. The plan is
`docs/superpowers/plans/2026-12-13-micro-vm-spike.md`; the findings are in
`docs/research/micro-vm-spike.md`.

What was found. The spike ran as the existing ordinary `ubuntu` account (uid
1000, added to the `kvm` group for the pass) with no `sudo` inside, on Ubuntu
24.04.5, host kernel 7.0.0-42, QEMU 8.2.2 and passt 0.0~git20240220.

- A stock Ubuntu minimal image boots on `q35` with KVM and passt, as an ordinary
  user. The guest got the host's own address, reached the internet, and with passt's
  `--no-map-gw` could not reach the host's loopback; without the flag it could.
  The virtio-serial channel carried `hello-from-host`.
- Two VMs ran at once from one read-only base, each with its own qcow2 overlay,
  and the base's SHA-256 was unchanged afterwards.
- Six timings: first boots were 10.94 s, 11.34 s and 12.16 s; kept-disk boots
  were 8.72 s, 8.32 s and 8.72 s. Every kept-disk boot was under the design's
  15 seconds.
- `microvm` did not boot: with the generic kernel and initrd loaded directly it
  reached multi-user, then hung on disk I/O (`jbd2/vda1` blocked) and never ran
  the checks. The plan's allowed `q35` fallback was used.

Three things had to be fixed, and the plan should change for them. The two test
ports were held by this spike's own leftover listeners from an earlier attempt,
so they were stopped by PID. The minimal image has no netplan and the seed had
no network config, so a DHCP netplan v2 config, `dsmode: local` and a
`netplan apply` were needed before the checks. And passt's `--socket` transport
does not work on this host: `accept4` returns `EACCES` from passt's own
user-namespace sandbox (not from AppArmor enforcement; complain mode failed the
same way). The spike used passt's documented pre-connected socket instead, a
socketpair with `-F` and QEMU `-netdev socket,fd=`, keeping `--no-map-gw`. That
preserves the design's "unprivileged, no TAP, no host loopback" property.

Not checked. reet's agent in the guest, enrolling and opening a session; the two
sign-in ways for each agent and for GitHub; the time from start to an agent
connected (as opposed to boot); arm64 hosts; the no-KVM error path, because this
user could open `/dev/kvm`; and why `microvm` hangs on disk I/O with the
directly-loaded kernel. The session ran as `root`; the ordinary-user result came
from the separate `ubuntu` pass, which is the one the findings describe.

Next. Bring these findings to the person before part 1 is planned. If the
sign-in ways are confirmed, plan part 1 with `q35` as the working machine type
and either a newer passt or the pre-connected-socket transport in the template.
Change the plan's transport and its seed network config accordingly. Part 1
still needs the owner for an enrolment code and their sign-ins before the
remaining part 0 questions can be answered.
