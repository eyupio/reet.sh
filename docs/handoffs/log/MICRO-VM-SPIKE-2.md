## MICRO-VM-SPIKE-2: as root, QEMU starts with KVM and gives up root (13 December 2026)

Why. A machine agent runs as `root`, but the micro VM spike
(`docs/research/micro-vm-spike.md`) had only run as an ordinary user. The
question was whether, when reet's machine agent is root, QEMU can start with KVM
and give up root before the guest runs. The script is the plan's first Python
block, run once as root with QEMU told `-runas nobody`.

What was found. On the same host and image, run as root:

- `id -u` printed `0`; `aa-status | grep -i passt` printed `   passt`, a `passt`
  AppArmor profile loaded and in enforce mode.
- QEMU started with KVM and gave up root before the guest ran: it reported
  `Uid: 65534` with `CapEff: 0000000000000000`, and passt settled at uid 65534.
- The guest booted under KVM and printed `VIRT=kvm`, `INTERNET=reachable`,
  `DISK=writable` and `SPIKE-DONE`; QEMU exited 0 within three minutes.

Verdict: **passed**.

Not checked. Anything outside this one run: other users, other flags, the no-KVM
error path, and what reet in the guest does once it is running. Nothing on the
machine was changed beyond a temporary folder under `/root` and the two files of
this write-up; no user, group, package, AppArmor profile or `/dev/kvm`
permission was touched.

Next. This closes the ordinary-user-versus-root question for the design; part 1
can assume a root machine agent drops to `nobody` for both QEMU and passt. The
remaining part 0 questions (agent in the guest, sign-in ways, the agent-connected
time) still need the owner.
