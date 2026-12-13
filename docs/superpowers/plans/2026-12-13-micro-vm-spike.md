# Micro VM spike (part 0) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Show, on a real Linux machine with KVM, whether an agent session can run in a QEMU VM started by an ordinary
user, and how an agent's sign-in can reach it, before any of the feature is built.

**Architecture:** A throwaway. One shell script boots a stock Ubuntu image under QEMU with passt, and the guest prints
one line per check on its serial console. The findings go in one research note. No product code changes and no tests.

**Tech Stack:** QEMU (`q35` and `microvm` machine types) with KVM, passt, qcow2 overlays, cloud-init, a virtio-serial
port, reet's own install script.

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, "Part 0: a spike on a real machine".

## Global Constraints

- Everything after the package install runs as an ordinary user with no `sudo`. A step that needs root is a finding
  against the design, not something to work round.
- The guest must not reach the host's loopback services.
- No credential is printed, logged, pasted into a browser terminal or sent through the controller. Sign-in material
  goes from host to guest only over the VM's own channel (task 5), and every copy is deleted at the end.
- Nothing under `internal/`, `cmd/` or `web/` changes. The script is not committed; it lives in this plan.
- Stop a process by its PID. Never `pkill` (AGENTS.md).
- From "start" to "the guest is up" under 15 seconds is acceptable.
- The write-up uses British spelling and names no product reet was compared with.

## What already ran, without KVM

The script below ran on 13 December 2026 in a cloud container with no `/dev/kvm` (QEMU 8.2.2 and passt
0.0~git20240220 from Ubuntu 24.04's packages, software emulation, as an ordinary user). So the commands are known to
work; what is not known is anything KVM, timing, reet or a sign-in. Tasks 4 and 5 have not been run anywhere; of
them only `feed.py` passing a file was tried, over a local socket. The script's two `ip -6` lines were added after
these runs, on a review's finding, and have not been run.

| Run | Machine | passt | Result |
| --- | --- | --- | --- |
| a | `q35` | `--no-map-gw` | booted; host loopback unreachable; internet reachable; 20G overlay |
| b | `q35` | default | booted; host loopback **reachable**, so the flag is what closes it; channel line arrived |
| c | `microvm`, booting the disk | `--no-map-gw` | no console output in ten minutes |
| c | `microvm`, kernel and initrd loaded directly | `--no-map-gw` | booted; every check passed |
| c again | `microvm`, `KEEP=1` | `--no-map-gw` | the kept disk booted to a login prompt |

The base image's checksum was the same before and after. Runs b and c were started together, but c's first attempt
never booted, so two guests up at once from one base is still to show (task 3).

## What ran with KVM

Tasks 1 to 3 ran on 13 December 2026 on a real machine; the findings are in `docs/research/micro-vm-spike.md`.
Three things in `run.sh` below did not hold there, so what is left to run uses `vm.py` instead:

- passt would not accept QEMU's connection on `--socket` (Ubuntu 24.04, passt confined). `vm.py` gives passt and QEMU
  the two ends of a socket pair.
- That run added a network config to the seed and `netplan apply` before the checks. Whether it was needed, or was
  the passt fault seen from the guest, is not settled; `vm.py` keeps both.
- `microvm` (task 2) hung on disk I/O with KVM. `vm.py` uses `q35`.

`vm.py NAME ACCEL [RUNAS]` is run from an empty folder of mode 700 with `BASE` set to the stock image. With `RUNAS`
QEMU changes to that user before the guest runs, which is the check for a machine agent that is root:
`BASE=/path/to/image python3 vm.py r kvm nobody` passes when `WHO qemu` shows uid 65534 and no capabilities, `WHO
passt` shows a uid that is not 0, and the guest prints `VIRT=kvm`, `INTERNET=reachable`, `DISK=writable` and
`SPIKE-DONE`. Without KVM, as root in a container, it printed exactly that with `VIRT=qemu`.

```python
#!/usr/bin/env python3
# vm.py NAME ACCEL(kvm|tcg) [RUNAS]: boot one q35 guest on an overlay of $BASE, with passt on a socket pair and the
# gateway mapping off, and print who QEMU and passt run as once the guest is up. Run it from an empty folder.
# With REET_SERVER=https://controller set, it asks for an enrolment code, installs reet's dev build in the guest as its
# `ubuntu` user under the machine name vm-spike-NAME, and leaves the guest up until Enter is pressed.
import getpass, os, re, socket, subprocess, sys, time

os.umask(0o077)  # the first-boot file holds the enrolment code

name, accel = sys.argv[1], sys.argv[2]
runas = sys.argv[3] if len(sys.argv) > 3 else ""
server = os.environ.get("REET_SERVER", "")
base, wait, d = os.environ["BASE"], int(os.environ.get("WAIT", "600" if server else "180")), os.getcwd()
p = lambda ext: os.path.join(d, name + "." + ext)

if server:
    code = os.environ.get("REET_ENROL_CODE") or getpass.getpass("Enrolment code (not shown): ").strip()
    ok = re.fullmatch(r"https://[A-Za-z0-9.:-]+", server) and re.fullmatch(r"[a-z0-9]{1,20}", name)
    if not re.fullmatch(r"[A-Za-z0-9_-]{8,200}", code) or not ok:
        sys.exit("vm.py: the code, the server address or NAME has a character this script does not pass on")
    done = "SPIKE-REET"
    open(p("user"), "w").write(f"""#cloud-config
package_update: true
packages: [tmux, git, curl]
runcmd:
  - systemctl stop serial-getty@ttyS0
  - netplan apply || true
  - echo "SPIKE-BOOTED uptime=$(cut -d' ' -f1 /proc/uptime) VIRT=$(systemd-detect-virt)" > /dev/ttyS0
  # reet installs user services, and nobody has logged in: give ubuntu a service manager first.
  - loginctl enable-linger ubuntu
  - timeout 30 sh -c 'until [ -S /run/user/1000/bus ]; do sleep 1; done'
  - - sudo
    - -u
    - ubuntu
    - -H
    - env
    - XDG_RUNTIME_DIR=/run/user/1000
    - sh
    - -c
    - |
      export REET_ENROL_CODE='{code}'
      curl -fsSL https://raw.githubusercontent.com/eyupio/reet.sh/main/scripts/install.sh -o /tmp/install.sh && sh /tmp/install.sh --version dev --server '{server}' --name vm-spike-{name} --terminal
      echo "SPIKE-REET exit=$? uptime=$(cut -d' ' -f1 /proc/uptime)" | sudo tee /dev/ttyS0
""")
    del code
else:
    done = "SPIKE-BOOTED"
    open(p("user"), "w").write("""#cloud-config
runcmd:
  - systemctl stop serial-getty@ttyS0
  - netplan apply || true
  - |
    exec >/dev/ttyS0 2>&1
    echo "SPIKE-BOOTED uptime=$(cut -d' ' -f1 /proc/uptime)"
    echo "VIRT=$(systemd-detect-virt)"
    if timeout 8 bash -c '</dev/tcp/1.1.1.1/443'; then echo INTERNET=reachable; else echo INTERNET=unreachable; fi
    if touch /var/tmp/w && sync; then echo DISK=writable; else echo DISK=failed; fi
    sleep 20
    echo SPIKE-DONE
    sync; sleep 3
  - poweroff
""")
open(p("meta"), "w").write(f"instance-id: {name}\nlocal-hostname: {name}\ndsmode: local\n")
open(p("net"), "w").write('version: 2\nethernets:\n  nics:\n    match: {name: "en*"}\n    dhcp4: true\n')
subprocess.run(["cloud-localds", "--network-config=" + p("net"), p("seed"), p("user"), p("meta")], check=True)
subprocess.run(["qemu-img", "create", "-q", "-f", "qcow2", "-b", base, "-F", "qcow2", p("qcow2"), "20G"], check=True)
open(p("log"), "w").close()

a, b = socket.socketpair(socket.AF_UNIX, socket.SOCK_STREAM)
passt = subprocess.Popen(["passt", "-f", "-F", str(a.fileno()), "--no-map-gw"], pass_fds=[a.fileno()],
                         stdout=open(p("passt"), "w"), stderr=subprocess.STDOUT)
qemu = subprocess.Popen(
    ["qemu-system-x86_64", "-M", "q35", "-accel", accel, "-cpu", "host" if accel == "kvm" else "max", "-smp", "2",
     "-m", "2048", "-display", "none", "-no-reboot", "-serial", "file:" + p("log"),
     "-drive", f"file={p('qcow2')},if=none,id=d0,format=qcow2", "-device", "virtio-blk-pci,drive=d0",
     "-drive", f"file={p('seed')},if=none,id=d1,format=raw,readonly=on", "-device", "virtio-blk-pci,drive=d1",
     "-netdev", f"socket,id=n0,fd={b.fileno()}", "-device", "virtio-net-pci,netdev=n0"]
    + (["-runas", runas] if runas else []), pass_fds=[b.fileno()])
a.close(); b.close()

def who(label, pid):
    try:
        keep = [l.strip() for l in open(f"/proc/{pid}/status") if l.split(":")[0] in ("Uid", "Gid", "Groups", "CapEff")]
        print(f"WHO {label}: " + " | ".join(" ".join(l.split()) for l in keep), flush=True)
    except OSError as e:
        print(f"WHO {label}: gone ({e})", flush=True)

try:
    start = time.time()
    end = start + wait
    while time.time() < end and qemu.poll() is None and done.encode() not in open(p("log"), "rb").read():
        time.sleep(1)
    who("qemu", qemu.pid); who("passt", passt.pid)
    if server:
        for f in ("user", "seed"):  # they hold the code; QEMU keeps its own open copy of the seed
            os.unlink(p(f))
        print(f"{time.time() - start:.0f} s from start", flush=True)
        for l in open(p("log"), "rb").read().decode(errors="replace").splitlines():
            if l.startswith("SPIKE"):
                print(l, flush=True)
        input("The guest stays up. Press Enter to shut it down. ")
        raise SystemExit
    try:
        qemu.wait(max(1, end - time.time()))
    except subprocess.TimeoutExpired:
        print("TIMEOUT: guest did not power off", flush=True)
finally:
    for proc in (qemu, passt):  # only the two processes this script started
        if proc.poll() is None:
            proc.terminate()
    print("qemu exit:", qemu.wait(), flush=True)
    for l in open(p("log"), "rb").read().decode(errors="replace").splitlines():
        if l.startswith(("SPIKE", "VIRT", "INTERNET", "DISK")):
            print(l)
```

## Review Focus

Conditions the design implies and no step below would otherwise meet. Each has a step in the task named.

1. `/dev/kvm` exists but the user may not open it (not in the `kvm` group): the machine must be reported as unable,
   not fall back to slow emulation. Task 1, step 1 and step 6.
2. passt is confined (AppArmor on Ubuntu) and cannot make its socket where reet would keep it: Task 1, step 5.
3. Another way from guest to host than the gateway address, such as an IPv6 gateway: Task 1, step 7.
4. An arm64 host, where `microvm` does not exist: not covered. Task 6 says so in the findings.
5. A second VM started while the first runs must not write to the shared base: Task 3.

---

### Task 1: Boot as an ordinary user with KVM and repeat the boundary checks

**Files:**
- Create (on the test machine, not in the repository): `~/reet-vm-spike/run.sh`, `~/reet-vm-spike/feed.py`

**Interfaces:**
- Produces: `run.sh NAME MACHINE ACCEL [passt flags]`, which leaves `NAME.log` (the guest's console) and `NAME.qcow2`
  beside it. `feed.py SOCKET [FILE]` writes a line into a VM's channel every second: `hello-from-host`, or the file's name and
  the file in base64. Console lines later tasks read:
  `SPIKE-BOOTED uptime=`, `HOST-LOOPBACK=`, `HOST-ANY=`, `CHANNEL=`, `INTERNET=`, `SPIKE-DONE`.

- [ ] **Step 1: Check the machine**

Run: `id -un; uname -m; test -r /dev/kvm -a -w /dev/kvm && echo kvm-ok || ls -l /dev/kvm`
Expected: a user that is not `root`, `x86_64`, `kvm-ok`. Without `kvm-ok`, record what `ls` printed and stop: that is
the finding (no KVM, or the user is not in the group that owns it).

- [ ] **Step 2: Install the packages (the only step with `sudo`)**

Run: `sudo apt-get install -y --no-install-recommends qemu-system-x86 qemu-utils passt cloud-image-utils`
Then: `qemu-system-x86_64 --version | head -1; dpkg -s passt | grep Version`
Expected: both print a version. Record them and the distribution.

- [ ] **Step 3: Fetch and verify the stock image, kernel and initrd**

```sh
mkdir -p ~/reet-vm-spike && cd ~/reet-vm-spike
U=https://cloud-images.ubuntu.com/minimal/releases/noble/release
curl -fsSO $U/ubuntu-24.04-minimal-cloudimg-amd64.img -O $U/SHA256SUMS
grep 'ubuntu-24.04-minimal-cloudimg-amd64.img$' SHA256SUMS | sha256sum -c -
K=https://cloud-images.ubuntu.com/noble/current/unpacked
curl -fsS -o vmlinuz $K/noble-server-cloudimg-amd64-vmlinuz-generic -o initrd $K/noble-server-cloudimg-amd64-initrd-generic
chmod a-w ubuntu-24.04-minimal-cloudimg-amd64.img
sha256sum ubuntu-24.04-minimal-cloudimg-amd64.img > base.sha
```

Expected: `ubuntu-24.04-minimal-cloudimg-amd64.img: OK`.

- [ ] **Step 4: Save the two scripts**

`~/reet-vm-spike/run.sh`, then `chmod +x run.sh`:

```sh
#!/bin/sh
# usage: [KEEP=1] [USERDATA=FILE] run.sh NAME MACHINE(q35|microvm) ACCEL(kvm|tcg) [passt flags...]
set -eu
D=$(cd "$(dirname "$0")" && pwd); N=$1; M=$2; A=$3; shift 3
BASE=$D/ubuntu-24.04-minimal-cloudimg-amd64.img
# USERDATA=FILE replaces the checks below with your own cloud-init file (tasks 4 and 5).
[ -n "${USERDATA:-}" ] && cp "$USERDATA" "$D/user-data" || cat > "$D/user-data" <<'UD'
#cloud-config
runcmd:
  - - sh
    - -c
    - |
      exec >/dev/ttyS0 2>&1
      echo SPIKE-BOOTED uptime=$(cut -d' ' -f1 /proc/uptime)
      ip -4 -o addr show scope global
      ip -6 -o addr show scope global
      echo "V6-DEFAULT=$(ip -6 route show default)"
      GW=$(ip route | awk '/^default/{print $3}')
      echo GW=$GW
      if timeout 5 bash -c "</dev/tcp/$GW/8099"; then echo HOST-LOOPBACK=reachable; else echo HOST-LOOPBACK=unreachable; fi
      if timeout 5 bash -c "</dev/tcp/$GW/8098"; then echo HOST-ANY=reachable; else echo HOST-ANY=unreachable; fi
      echo "CHANNEL=$(timeout 30 head -n1 /dev/virtio-ports/reet.0)"
      if timeout 10 bash -c "</dev/tcp/1.1.1.1/443"; then echo INTERNET=reachable; else echo INTERNET=unreachable; fi
      echo "disk: $(df -h / | tail -1)"
      echo SPIKE-DONE
      poweroff
UD
printf 'instance-id: %s\nlocal-hostname: %s\n' "$N" "$N" > "$D/meta-data"
rm -f "$D/$N.sock" "$D/$N.log" "$D/$N.chan"
if [ -z "${KEEP:-}" ]; then # KEEP=1 boots the disk a run left behind, as a prepared template would be booted
  cloud-localds "$D/$N-seed.iso" "$D/user-data" "$D/meta-data"
  rm -f "$D/$N.qcow2"
  qemu-img create -q -f qcow2 -b "$BASE" -F qcow2 "$D/$N.qcow2" 20G
fi
passt --socket "$D/$N.sock" --one-off "$@"
if [ "$A" = kvm ]; then CPU=host; else CPU=max; fi
if [ "$M" = microvm ]; then
  DEV="-device virtio-blk-device,drive=d0 -device virtio-blk-device,drive=d1 -device virtio-net-device,netdev=n0 -device virtio-serial-device"
else
  DEV="-device virtio-blk-pci,drive=d0 -device virtio-blk-pci,drive=d1 -device virtio-net-pci,netdev=n0 -device virtio-serial-pci"
fi
KBOOT=
if [ "$M" = microvm ]; then KBOOT="-kernel $D/vmlinuz -initrd $D/initrd"; fi
exec qemu-system-x86_64 ${KBOOT:+$KBOOT -append "root=LABEL=cloudimg-rootfs ro console=ttyS0"} -M "$M" -accel "$A" -cpu "$CPU" -smp 2 -m 2048 -display none -no-reboot \
  -serial "file:$D/$N.log" \
  -drive "id=d0,if=none,file=$D/$N.qcow2" \
  -drive "id=d1,if=none,format=raw,readonly=on,file=$D/$N-seed.iso" \
  -chardev "socket,id=c0,path=$D/$N.chan,server=on,wait=off" \
  -netdev "stream,id=n0,server=off,addr.type=unix,addr.path=$D/$N.sock" $DEV -device virtserialport,chardev=c0,name=reet.0
```

`~/reet-vm-spike/feed.py`:

```python
# usage: feed.py SOCKET [FILE] - write one line a second into a VM's channel:
# "hello-from-host", or "<FILE's name> <FILE in base64>" so the guest can pick its line out.
import base64, os, socket, sys, time
line = b"hello-from-host\n"
if len(sys.argv) > 2:
    line = os.path.basename(sys.argv[2]).encode() + b" " + base64.b64encode(open(sys.argv[2], "rb").read()) + b"\n"
while True:
    try:
        c = socket.socket(socket.AF_UNIX)
        c.connect(sys.argv[1])
        while True:
            c.sendall(line)
            time.sleep(1)
    except OSError:
        time.sleep(1)
```

- [ ] **Step 5: Boot with the loopback closed**

```sh
cd ~/reet-vm-spike
E=$(mktemp -d)  # the listeners serve an empty folder: the second is open to the network while it runs
python3 -m http.server 8099 --bind 127.0.0.1 --directory "$E" >/dev/null 2>&1 & echo $! > http1.pid
python3 -m http.server 8098 --bind 0.0.0.0 --directory "$E" >/dev/null 2>&1 & echo $! > http2.pid
python3 feed.py "$PWD/a.chan" & echo $! > feed.pid
./run.sh a q35 kvm --no-map-gw; kill "$(cat feed.pid)"
grep -aE '^(SPIKE|HOST|CHANNEL|INTERNET)' a.log
```

Expected, in this order: `SPIKE-BOOTED uptime=…`, `HOST-LOOPBACK=unreachable`, `HOST-ANY=unreachable`,
`CHANNEL=hello-from-host`, `INTERNET=reachable`, `SPIKE-DONE`.
If passt cannot make `a.sock` under the home folder, run `dmesg | grep -i apparmor | tail` (or ask the owner to), try
again from `$XDG_RUNTIME_DIR/reet-vm-spike`, and record which folders passt may use.

- [ ] **Step 6: Show the checks can fail**

Run: `python3 feed.py "$PWD/b.chan" & echo $! > feed.pid; ./run.sh b q35 kvm; kill "$(cat feed.pid)"; grep -aE '^HOST' b.log`
Expected: `HOST-LOOPBACK=reachable` and `HOST-ANY=reachable`. Without `--no-map-gw` the guest reaches the host, so the
"unreachable" of step 5 means something.
Then: `./run.sh x q35 kvm --no-map-gw` on a machine or user without KVM must end with QEMU's own error, never a slow
boot. If step 1 printed `kvm-ok` this cannot be tried; say so.

- [ ] **Step 7: Look for another way to the host**

Run: `grep -a 'V6-DEFAULT=' a.log`
If it names a gateway, the guest has an IPv6 default route: with the listeners still up, boot once more with a custom
first-boot file (see `USERDATA` in the script) that tries the host's two ports on that gateway address, and record the
result. If it prints `V6-DEFAULT=` and nothing after it, record that there was no IPv6 route.
Then stop both listeners, which no later step needs: `kill "$(cat http1.pid)" "$(cat http2.pid)"`.

### Task 2: The `microvm` machine type

**Interfaces:**
- Consumes: `run.sh`, which loads `vmlinuz` and `initrd` directly for `microvm` (booting the disk gave no console
  output without KVM).

- [ ] **Step 1: Boot it**

Run: `python3 feed.py "$PWD/c.chan" & echo $! > feed.pid; ./run.sh c microvm kvm --no-map-gw; kill "$(cat feed.pid)"; grep -aE '^(SPIKE|HOST|CHANNEL|INTERNET)' c.log`
Expected: the same six lines as task 1, step 5.

- [ ] **Step 2: Record the verdict**

If it passed, `microvm` is usable with a stock image, provided the template keeps a kernel and initrd beside its disk.
If it did not, keep the last 40 lines of `c.log` for the findings; `q35` with KVM is the fallback the design allows,
and the rest of this plan uses whichever passed: set `M=microvm` or `M=q35` in the shell.
On `microvm` the kernel loaded directly is not the one whose modules are on the image. If something in task 4 or 5
fails for a missing kernel module, repeat it on `q35` and record both.

### Task 3: Two VMs from one base, and how long a start takes

- [ ] **Step 1: Two at once**

```sh
python3 feed.py "$PWD/d.chan" & echo $! > feedd.pid; python3 feed.py "$PWD/e.chan" & echo $! > feede.pid
./run.sh d "$M" kvm --no-map-gw & VD=$!; ./run.sh e "$M" kvm --no-map-gw & VE=$!
wait "$VD" "$VE"  # the two VMs only: a bare wait would also wait for the feeders, which never end
kill "$(cat feedd.pid)" "$(cat feede.pid)"
grep -ac SPIKE-DONE d.log e.log; sha256sum -c base.sha
```

Expected: `d.log:1`, `e.log:1`, and the base `OK` (unchanged).

- [ ] **Step 2: Time a first boot and a boot of a kept disk, three times each**

A first boot includes cloud-init's one-off work, which a prepared template has already done, so the kept-disk time is
the one the design's 15 seconds is about.

```sh
for i in 1 2 3; do
  rm -f t.log; S=$(date +%s.%N); ./run.sh t "$M" kvm --no-map-gw & P=$!
  until grep -aq SPIKE-BOOTED t.log 2>/dev/null; do sleep 0.2; done
  echo "first boot $i: $(echo "$(date +%s.%N) - $S" | bc) s"; wait $P
  rm -f t.log; S=$(date +%s.%N); KEEP=1 ./run.sh t "$M" kvm --no-map-gw & P=$!
  until grep -aq 'login:' t.log 2>/dev/null; do sleep 0.2; done
  echo "kept disk $i: $(echo "$(date +%s.%N) - $S" | bc) s"; kill $P; wait $P 2>/dev/null
done
```

Expected: six times. Record all six. If the kept-disk time is over 15 seconds, record which part of the console log
the time went to.

### Task 4: reet in the guest

Needs the person: an enrolment code is made only from a signed-in browser, and the controller must have an `https`
address the guest can reach (not `localhost`).

- [ ] **Step 1: Boot a guest that installs reet**

Make a fresh code at **Machines → Add a machine** (single use, 15 minutes), then, in a terminal on the machine that
stays open, from an empty folder of mode 700:

```sh
BASE=/path/to/image REET_SERVER=https://THE-CONTROLLER python3 vm.py v kvm nobody   # leave "nobody" off unless root
```

It asks for the code without showing it, puts it in the guest's first-boot file, and removes that file and the seed
once the guest has run the install. Paste the code once, press Enter once and then leave the keyboard alone: a second
Enter answers the prompt that shuts the guest down. The install step downloads `scripts/install.sh` to a file before
running it: piped into `sh`, a failed download reads as success.

Expected: `SPIKE-REET exit=0`, and **Machines** on the controller lists `vm-spike-v` as connected, with terminal
access on.

Two runs on a real machine changed this step, and both changes are in `vm.py`:

- The install took the latest release, which is older than `scripts/install.sh` on `main` and lacks a command that
  script calls, so it ended with `exit=2`. `vm.py` now asks for the `dev` build, which is what the controller ran.
- With that, the guest enrolled and synced, but its sessions never came up: nobody had logged in as `ubuntu`, so there
  was no user service manager, reet could not install its services, and the agent it started in the background does
  skill sync only. `vm.py` now turns lingering on for `ubuntu` and waits for its service manager before the install.

- [ ] **Step 2: Leave it up**

The guest stays up until Enter is pressed in that terminal. Record the seconds `vm.py` prints.

- [ ] **Step 3: Use it from the browser**

On the controller: open a terminal session on `vm-spike`, run `tmux -V` and `ls ~`, then start an agent session with
any agent installed in the guest (install one first in that terminal if none is). Record: whether the session opened,
whether the agent started, and the seconds from the boot command to the machine showing as connected.
Expected: a working shell in the browser that shows only the guest's files.

### Task 5: How a sign-in reaches the guest

Written for `run.sh`: the guest of task 4 is now started by `vm.py`, which has no channel (`r.chan`) yet. Add the
`-chardev` and `virtserialport` arguments from `run.sh` to it before this task, and name the guest `r` or change the
names below.

Needs the person's say-so: it uses their real sign-ins on the host. Try it only for agents they use; the findings list
every agent reet launches and say "not tried" for the rest. Nothing here goes through the browser terminal.

- [ ] **Step 1: The access token only (the design's first way)**

On the host, for Claude Code (the fields are those `internal/agentaccounts/claude.go` reads):

```sh
cd ~/reet-vm-spike && umask 077
jq 'del(.claudeAiOauth.refreshToken)' ~/.claude/.credentials.json > claude.vm.json
jq -r .claudeAiOauth.refreshToken ~/.claude/.credentials.json | sha256sum > claude.before
python3 feed.py "$PWD/r.chan" claude.vm.json & echo $! > feed.pid
```

In the guest (the browser terminal types commands only, never a token):

```sh
mkdir -p ~/.claude && umask 077
sudo cat /dev/virtio-ports/reet.0 | grep -m1 '^claude.vm.json ' | cut -d' ' -f2 | base64 -d > ~/.claude/.credentials.json
claude -p 'Reply with the word ok'
```

(`grep` picks the file's own line, so a line left in the channel from an earlier step is passed over. Install the
agent in the guest first, as its own documentation says.)

On the host afterwards: `kill "$(cat feed.pid)"`, then `claude -p 'Reply with the word ok'`, then
`jq -r .claudeAiOauth.refreshToken ~/.claude/.credentials.json | sha256sum | diff - claude.before`.

Expected and to record: whether the guest answered; what the agent did about the missing renewal token (worked,
refused, or tried to renew and failed, with its message); that the host still answers and `diff` prints nothing (the
host's renewal token was not spent). For Codex the same with `jq 'del(.tokens.refresh_token)' ~/.codex/auth.json` and
`~/.codex/auth.json` in the guest.

- [ ] **Step 2: A credential made for VMs (the design's second way)**

For each agent that offers one, make a long-lived token or an API key on the host (Claude Code: `claude setup-token`,
used in the guest through `CLAUDE_CODE_OAUTH_TOKEN`), send it with `feed.py` as in step 1, use it in the guest, and
record whether the agent answered. Revoke it afterwards.

- [ ] **Step 3: GitHub**

Host: `gh auth token > gh.vm`, then `python3 feed.py "$PWD/r.chan" gh.vm & echo $! > feed.pid`.
Guest: `sudo apt-get install -y gh`, then
`sudo cat /dev/virtio-ports/reet.0 | grep -m1 '^gh.vm ' | cut -d' ' -f2 | base64 -d | gh auth login --with-token`,
then clone a private repository of the person's choosing, push a branch named `spike/vm-check`, and delete that branch.
Expected: clone and push both work. Record it.

- [ ] **Step 4: Remove every copy**

Host: `kill "$(cat feed.pid)" "$(cat r.pid)"; rm -rf ~/reet-vm-spike`.
Controller: remove `vm-spike` under **Machines**.
Expected: `ls ~/reet-vm-spike` says no such folder; the machine is gone from the list.

### Task 6: Write up and bring it back

**Files:**
- Create: `docs/research/micro-vm-spike.md`
- Create: `docs/handoffs/log/MICRO-VM-SPIKE-1.md`
- Modify: `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md` (only where a finding contradicts it)

- [ ] **Step 1: Write `docs/research/micro-vm-spike.md`**

Sections, in this order: the machine (distribution, kernel, CPU, QEMU and passt versions); one section per question
of the design's part 0 with the command, the console lines and a one-word verdict (passed, failed, not tried); the six
timings; a table of agents with the two sign-in ways and GitHub; what is still unknown, which must include arm64 hosts
and anything in Review Focus that could not be tried.

- [ ] **Step 2: Correct the design where a finding contradicts it, and add the handoff entry**

The entry follows `docs/handoffs/log/MICRO-VM-DESIGN-1.md`: why, what was found, what was not checked, what is next.

- [ ] **Step 3: Commit**

```bash
git add docs/research/micro-vm-spike.md docs/handoffs/log/MICRO-VM-SPIKE-1.md docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md
git commit -m "Record what the micro VM spike found"
```

- [ ] **Step 4: Bring the findings to the person before part 1 is planned**

If QEMU failed task 1 or task 3, the hypervisor choice is reopened with them. If neither sign-in way worked for an
agent they use, that agent cannot run in a VM and the design's part 1 says so.
