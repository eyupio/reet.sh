# Micro VM spike: what was run

13 December 2026. This is the record of part 0 of
[the design](../superpowers/specs/2026-12-13-micro-vm-sessions-design.md), run on
a real machine with KVM as an ordinary user. The plan is
[the part 0 plan](../superpowers/plans/2026-12-13-micro-vm-spike.md).

The short answer: a stock Ubuntu image boots under QEMU with KVM and passt as an
ordinary user, two VMs run at once from one read-only base, and a kept-disk boot
is under 15 seconds. The `microvm` machine type did not boot, so the plan's
allowed `q35` fallback was used. reet in the guest, the sign-in ways and GitHub
were not tried, because they need the owner's enrolment code and sign-ins.

## The machine

| Item | Value |
| --- | --- |
| Distribution | Ubuntu 24.04.5 LTS |
| Host kernel | 7.0.0-42-generic |
| Guest kernel (loaded for `microvm`) | 6.8.0-147-generic |
| CPU | Intel Xeon E5-1650 v2, 12 cores visible, 31 GiB RAM |
| QEMU | 8.2.2 (Debian 1:8.2.2+ds-0ubuntu1.20) |
| passt | 0.0~git20240220.1e6f92b-1 |
| cloud-image-utils | 0.33-1 |
| Session user | `root`; the spike ran as `ubuntu` (uid 1000) |

Addresses below are documentation addresses put in place of the machine's own. passt gives the guest the host's
own address, which is why it had a public one.

Each overlay was a 20 GiB qcow2 on the read-only base; `/` in the guest showed
445 MiB used of 19 GiB. The base image's SHA-256 was the same after every run.

## The ordinary-user pass, and what had to be fixed

The agent session runs as `root`, but the design's question is about an ordinary
user. The spike therefore ran as the existing `ubuntu` account with
`runuser -u ubuntu`, no `sudo` inside, and `/dev/kvm` reachable only through the
`kvm` group:

```sh
usermod -aG kvm ubuntu        # root; recorded below
runuser -u ubuntu -- id       # ... groups=...,993(kvm)
```

As `ubuntu`, step 1 printed `kvm-ok`. Three things had to be fixed for the
ordinary-user run to work; all are deviations from the plan as written.

1. **Ports 8098 and 8099 were already held.** The holders were the listeners
   from an earlier attempt at this same spike: root-owned `python3 -m http.server`
   processes, cwd `/root/reet-vm-spike`, serving an empty `mktemp -d`, started at
   10:16. They were this spike's own leftovers, so they were stopped by PID
   (143936, 143937) and the required ports were used, not alternates.
2. **The stock minimal image has no netplan and the seed carried no network
   config**, so the guest never sent DHCP and had no default route. The plan's
   `cloud-localds` call passes only user-data and meta-data. The fix, in the
   first-boot file: a netplan v2 `dhcp4` config matching `en*`, passed with
   `cloud-localds --network-config`; `dsmode: local` in the meta-data so
   cloud-init applies it in the init-local stage; and `netplan apply` in
   `runcmd` before the checks. With those, the guest got
   `2: enp0s4 inet 203.0.113.37/24 ... default via 203.0.113.254`.
3. **passt's `--socket` path does not work on this host.** With the plan's
   transport (`passt --socket` and QEMU `-netdev stream`), QEMU connected but
   passt never accepted: `strace` showed
   `accept4(6, NULL, NULL, 0) = -1 EACCES (Permission denied)`. The cause is
   passt's own user-namespace sandbox: with its AppArmor profile unloaded it
   exits with `unshare: Operation not permitted / Failed to sandbox process`,
   and with the profile loaded the sandbox runs but the accept of a
   host-namespace client is refused. This is not AppArmor enforcement itself:
   the profile in complain mode failed the same way. The fix was passt's
   documented pre-connected socket: a `socketpair(2)`, passt started with
   `-F <fd>` on one end, and QEMU given `-netdev socket,fd=<fd>` on the other.
   `--no-map-gw` was kept. This preserves what the design wants (unprivileged,
   no TAP, no host loopback) and avoids `accept` entirely. The plan's transport
   should be changed to this, or a newer passt should be used.

Two smaller changes aided capture only: `systemctl stop serial-getty@ttyS0`
and `sync; sleep 3` before `poweroff`, so the final serial lines were not lost
when `agetty` took over the console and the guest powered off.

The scripts (`boot.py` with the socketpair, `feed.py` with the plan's content)
lived in `~/reet-vm-spike` and were not committed. `boot.py` is `run.sh` with the
network-config, `dsmode`, netplan-apply and socketpair changes above.

## Question 1: does a stock image boot under QEMU with KVM and passt?

Command (as `ubuntu`, with the two test listeners serving an empty folder):

```sh
python3 feed.py "$PWD/a.chan" &
python3 boot.py a q35 kvm --no-map-gw
```

Console:

```text
SPIKE-BOOTED uptime=9.81
GW=203.0.113.254
HOST-LOOPBACK=unreachable
HOST-ANY=unreachable
CHANNEL=hello-from-host
INTERNET=reachable
disk: /dev/root        19G  445M   18G   3% /
SPIKE-DONE
```

Verdict: **passed** on `q35` with KVM and passt.

The same boot without `--no-map-gw`:

```text
SPIKE-BOOTED uptime=9.17
GW=203.0.113.254
HOST-LOOPBACK=reachable
HOST-ANY=reachable
CHANNEL=hello-from-host
INTERNET=reachable
SPIKE-DONE
```

So the `unreachable` of the first boot means something: `--no-map-gw` is what
closes the guest's path to the host.

## Question 2: a qcow2 overlay per VM, and two VMs from one base at once?

Commands: two boots together, each `q35 kvm --no-map-gw`, then
`grep -ac SPIKE-DONE d.log e.log` and `sha256sum -c base.sha`.

```text
d.log:1
e.log:1
ubuntu-24.04-minimal-cloudimg-amd64.img: OK
```

Both guests printed all six lines, and the shared base was unchanged.

Verdict: **passed**.

## Question 3: does the guest reach the internet and not the host loopback?

This is the `INTERNET=reachable`, `HOST-LOOPBACK=unreachable` and
`HOST-ANY=unreachable` of question 1, with the reachable result without
`--no-map-gw` as the positive control.

Verdict: **passed**.

## Question 4: does reet's agent run in the guest, enrol and open a session?

Needs an enrolment code from the owner's signed-in browser and a controller the
guest can reach. Not tried in this stage.

Verdict: **not tried**.

## Question 5: how does an agent's sign-in reach a VM?

Needs the owner's real sign-ins, and handles them. Not tried in this stage.

Verdict: **not tried**.

## Question 6: how long from start to boot, and to the agent connected?

Commands: three first boots timed to `SPIKE-BOOTED`, and three kept-disk boots
timed to the `login:` prompt, on `q35` with KVM. A first boot includes
cloud-init's one-off work; the kept-disk boot is the one the design's 15 seconds
is about.

| Run | First boot (s) | Kept disk (s) |
| --- | --- | --- |
| 1 | 10.94 | 8.72 |
| 2 | 11.34 | 8.32 |
| 3 | 12.16 | 8.72 |

Verdict: **passed** for boot; every kept-disk boot was under 15 seconds. The
time to an *agent connected* was not measured, because it needs task 4.

## The `microvm` machine type

Command: `python3 boot.py c microvm kvm --no-map-gw`, with the kernel and initrd
loaded directly. The guest reached multi-user and cloud-init's config stage at
11.5 s, then hung on disk I/O and never reached `runcmd`, so no SPIKE line was
printed. The last lines:

```text
[   11.519965] cloud-init[807]: Cloud-init v. 26.2-0ubuntu1~24.04.3 running 'modules:config' ... Up 11.47 seconds.
[  246.963840] INFO: task kworker/u4:1:29 blocked for more than 122 seconds.
[  246.965876] "echo 0 > /proc/sys/kernel/hung_task_timeout_secs" disables this message.
[  246.967276] INFO: task jbd2/vda1-8:211 blocked for more than 122 seconds.
[  246.968355]       Not tainted 6.8.0-147-generic #147-Ubuntu
```

This matches the plan's warning that on `microvm` the directly-loaded kernel is
not the one whose modules are on the image. Per the plan, `q35` with KVM is the
fallback, and every result above uses `q35`.

Verdict: **failed**; `q35` used instead.

## Another way to the host

The guest had only a link-local IPv6 address and `fe80::/64`; there was no IPv6
default route. No second path to the host was found. The guest's IPv4 default
route is the gateway `203.0.113.254`, which `--no-map-gw` keeps from mapping back
to the host.

## Agents and sign-ins

| Agent | Access token only (way 1) | Credential made for VMs (way 2) | GitHub token |
| --- | --- | --- | --- |
| Claude Code | not tried | not tried | not tried |
| Codex | not tried | not tried | not tried |
| Other agents reet launches | not tried | not tried | not tried |

## A machine agent that is root

The spike above ran as an ordinary user. A machine agent runs as `root`, so the
same script was run once as root, with QEMU told to give up root (`-runas
nobody`), on the same host and image. Command, from the work folder `$W`:

```sh
BASE="$W/ubuntu-24.04-minimal-cloudimg-amd64.img" python3 vm.py r kvm nobody
```

Lines it printed:

```text
WHO qemu: Uid: 65534 65534 65534 65534 | Gid: 65534 65534 65534 65534 | Groups: 65534 | CapEff: 0000000000000000
WHO passt: Uid: 65534 65534 65534 65534 | Gid: 65534 65534 65534 65534 | Groups: | CapEff: 0000000000000000
qemu exit: 0
SPIKE-BOOTED uptime=12.10
VIRT=kvm
INTERNET=reachable
DISK=writable
SPIKE-DONE
```

Verdict: **passed**.

Step 1 showed `id -u` printing `0`, so the run was root; and
`aa-status | grep -i passt` printing `   passt`, a `passt` AppArmor profile
loaded and in enforce mode. QEMU started with KVM and gave up root before the
guest ran: its `-runas nobody` left it at uid 65534 with `CapEff` empty, and
passt settled at uid 65534 too.

One caveat on the passt line: only QEMU was told to give up root (`-runas
nobody`). passt was started with no user argument, so its uid 65534 comes from
passt's own default privilege drop, not from anything this spike enforced. The
re-runnable check (`scripts/micro-vm-rootcheck.sh`) only *observes* that uid; it
asserts it is non-zero but does not force the drop. If a future passt stops
dropping root by default, the `WHO passt` assertion would start failing and this
result would need re-checking — and passt would then need its own `-u` (or
`--runas`) rather than relying on the default.

The check that repeats all of this is `scripts/micro-vm-rootcheck.sh`; it
extracts the plan's `vm.py`, boots the same image, and asserts the same lines.

## What is still unknown

- Whether reet's agent enrols and runs a session in the guest.
- Which of the two sign-in ways works for which agent, and for GitHub.
- arm64 hosts, where `microvm` does not exist; not tried.
- Why `microvm` hangs on disk I/O with the generic kernel loaded directly, and
  whether a matching kernel and modules would fix it.
- The time from start to an agent connected (task 4), as opposed to boot.
- The no-KVM error path (Review Focus 1): this user could open `/dev/kvm`, so it
  could not be tried.
