# Micro VM spike: what was run

13 December 2026. The spike in
[the part 0 plan](../superpowers/plans/2026-12-13-micro-vm-spike.md) was started
on a real machine to answer, with KVM, the questions in
[the design](../superpowers/specs/2026-12-13-micro-vm-sessions-design.md), part 0.

It stopped at task 1, step 5. `/dev/kvm` was present and writable, but the two
test ports the plan requires were already held by listeners this session did not
start. The rules for the spike say to stop and report a port already in use
rather than pick another, so no VM was booted, no timing was taken, and tasks 2
and 3 were not run. This note records exactly what ran, the console lines that
show it, and what is still unknown.

## The machine

| Item | Value |
| --- | --- |
| Distribution | Ubuntu 24.04.5 LTS |
| Kernel | 7.0.0-42-generic |
| CPU | Intel Xeon E5-1650 v2, 12 cores visible |
| QEMU | 8.2.2 (Debian 1:8.2.2+ds-0ubuntu1.20) |
| passt | 0.0~git20240220.1e6f92b-1 |
| cloud-image-utils | 0.33-1 |
| Session user | `root` |

Two caveats on the machine as tested. The session runs as `root`, not the
ordinary user the design and plan assume, so the "ordinary user with no `sudo`"
boundary was not exercised (see below). And this is a shared production machine
with other sessions, so the port rule below was followed strictly.

## Question 1: does a stock image boot under QEMU with KVM and passt?

Command (plan task 1, step 1):

```sh
id -un; uname -m; test -r /dev/kvm -a -w /dev/kvm && echo kvm-ok || ls -l /dev/kvm
```

Console:

```text
root
x86_64
kvm-ok
```

The machine has a usable `/dev/kvm`; QEMU with `-accel kvm` is available. But
the boot itself was not run. At task 1, step 5 the plan starts two listeners and
the rules stop if either port is taken:

```sh
ss -ltnp | grep -E ':(8098|8099)\b'
```

Console:

```text
LISTEN 0 5 127.0.0.1:8099 0.0.0.0:* users:(("python3",pid=143936,fd=3))
LISTEN 0 5   0.0.0.0:8098 0.0.0.0:* users:(("python3",pid=143937,fd=3))
```

Both pids were started at 10:16 on this machine from `/root/reet-vm-spike` and
serve an empty temporary folder. They belong to an earlier attempt at this same
spike and were not started in this session, so they were left alone. With both
ports held, there was no listener to bind and the boot could not proceed as the
plan writes it.

Verdict: **stopped**.

## Question 2: a qcow2 overlay per VM, and two VMs from one base at once?

Command: plan task 3, step 1 (`./run.sh d "$M" kvm --no-map-gw` and
`./run.sh e "$M" kvm --no-map-gw` together, then
`grep -ac SPIKE-DONE d.log e.log; sha256sum -c base.sha`).

Not run: it depends on a boot that task 1 stopped before.

Verdict: **not tried**.

## Question 3: does the guest reach the internet and not the host loopback?

Commands: plan task 1, steps 5 and 6 (`HOST-LOOPBACK=` and `HOST-ANY=` on the
guest console, and the same boot without `--no-map-gw` to show they can be
reachable).

Not run: the listeners that make the positive control meaningful could not be
started on ports 8098 and 8099.

Verdict: **not tried**.

## Question 4: does reet's agent run in the guest, enrol and open a session?

Command: plan task 4 (needs an enrolment code from the owner's signed-in
browser and a controller the guest can reach).

Not run, and out of scope for this stage: it needs the owner's enrolment code
and sign-in.

Verdict: **not tried**.

## Question 5: how does an agent's sign-in reach a VM?

Command: plan task 5 (the host's access token only, or a credential made for
VMs, for each agent, and GitHub).

Not run, and out of scope for this stage: it handles the owner's real sign-ins.

Verdict: **not tried**.

## Question 6: how long from start to the guest's agent connected?

Command: plan task 3, step 2 (three first boots and three kept-disk boots,
timed with `date +%s.%N`).

Not run: no VM was booted.

### The six timings

None. No boot was made, so there is no first-boot or kept-disk time to record.
The design's 15-second target is therefore unmeasured on this machine.

## Agents and sign-ins

| Agent | Access token only (way 1) | Credential made for VMs (way 2) | GitHub token |
| --- | --- | --- | --- |
| Claude Code | not tried | not tried | not tried |
| Codex | not tried | not tried | not tried |
| Other agents reet launches | not tried | not tried | not tried |

## What is still unknown

- Whether a stock image boots under QEMU with KVM and passt on this machine.
  The earlier, non-KVM runs in the plan suggest it will, but that was software
  emulation in a container, not this host.
- Whether the `microvm` machine type boots with KVM on x86-64, and its timing;
  `q35` with KVM is the fallback the design allows.
- Whether the guest can reach the internet while being kept off the host's
  loopback, and whether passt's gateway mapping is the only path to it.
- Whether two VMs run from one read-only base at once without changing it.
- Whether reet's agent enrols and runs a session in the guest.
- Which of the two sign-in ways works for which agent, and for GitHub.
- arm64 hosts, where `microvm` does not exist. Not tried.
- The ordinary-user boundary. This session ran as `root`. As root, passt prints
  `Don't run as root. Changing to nobody...` and then serves, so a boot would
  have run with the guest network owned by `nobody` while QEMU ran as `root`.
  That is not the design's "ordinary user with no `sudo`", and it was not tested
  as such.
- Review Focus 1 (KVM present but not openable by the user): not tried, because
  this user could open `/dev/kvm`.
- Review Focus 2 (passt confined by AppArmor): not tried; no passt socket was
  made for a boot.
- Review Focus 3 (a path to the host other than the gateway address): not
  tried; no guest ran, so no IPv6 route was observed.
