## MICRO-VM-SPIKE-4: reet in a guest, task 4 of the micro VM spike (13 December 2026)

Why. Part 0 of the micro VM design asks whether reet's machine agent runs in a guest, enrols and gives a session. The
owner ran it on their own machine with KVM, as root with QEMU as `nobody`.

What was found. A guest installs reet at first boot, enrols with a single-use code handed over in its seed, runs both
user services, comes online with terminal access on and gives a shell from Sessions (`whoami` printed `ubuntu`,
`systemd-detect-virt` printed `kvm`). It took five runs and three kinds of fix to get there:

- the guest's first boot: ask for the `dev` build (the latest release cannot install), and give cloud-init's user a
  service manager before the install (MICRO-VM-SPIKE-3);
- reet: a machine enrolled by code never opened its private connection (CODE-ENROLLED-CONTROL-1, #1158);
- getting that fix published: the binary release was cancelled by every merge, then ran past its limit on one fleet
  runner, then failed one test that timed node's first start (CI-RELEASE-NO-CANCEL-1, CI-RELEASE-VERIFY-SHARDS-1 and
  -2).

The guest that passed had booted on the old build and updated itself within nine minutes of the fixed one being
published.

What changed. `docs/research/micro-vm-spike.md` has question 4's runs and result, the first-boot time with reet, and
what is still unknown. The design (`docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`) has what was seen,
and three things it did not say: a controller at any of the host's own addresses is out of a VM's reach, the
template's user needs a service manager before reet is installed, and a VM's enrolment must have automatic updates
off. The first rules out one machine running both the controller and the agent, and is the person's to weigh.

Checked. The machine list read from the controller showed the guest on the fixed build, online, with terminal access
on and a fresh health report. The shell and its two commands are the owner's report.

Not checked. A session with an agent CLI in the guest (none is installed; it needs a sign-in, task 5). A kept disk
with reet started again. The time from start to connected on a disk that already holds reet.

Next. Task 5 (sign-ins) needs the owner's say-so and the channel added to `vm.py`. Then part 0 goes back to the person
before part 1 is planned. The spike's guests (`vm-spike`, `-x`, `-y`, `-z`) can be removed from the account, and the
run folder on the machine deleted.
