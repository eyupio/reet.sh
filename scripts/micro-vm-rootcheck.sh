#!/usr/bin/env bash
# Re-runs the root-machine-agent question of the micro VM spike: as root, QEMU
# starts with KVM and gives up root before the guest runs. The script under test
# is the plan's own vm.py, extracted from the plan so there is one copy.
#
# Usage: scripts/micro-vm-rootcheck.sh
# Needs: root, /dev/kvm, qemu-system-x86_64, qemu-img, cloud-localds, passt,
# curl, awk. Downloads the image unless IMAGE points at one. Passes when:
#   - WHO qemu: uid != 0 and CapEff 0000000000000000
#   - WHO passt: uid != 0
#   - VIRT=kvm, INTERNET=reachable, DISK=writable, SPIKE-DONE, qemu exit: 0
# Exits 0 on pass, 1 on fail. Set KEEP=1 to keep the work folder for inspection.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
plan="$root/docs/superpowers/plans/2026-12-13-micro-vm-spike.md"
img_url=https://cloud-images.ubuntu.com/minimal/releases/noble/release

[ "$(id -u)" -eq 0 ] || { echo "FAIL: not root (id -u is $(id -u))"; exit 1; }

W=$(mktemp -d /root/reet-vm-rootcheck.XXXXXX)
chmod 700 "$W"
trap '[ "${KEEP:-0}" = 1 ] && echo "kept $W" || rm -rf "$W"' EXIT

awk '/^```python/{n++; f=(n==1); next} /^```/{f=0} f' "$plan" > "$W/vm.py"
[ "$(wc -l < "$W/vm.py")" -ge 96 ] && head -1 "$W/vm.py" | grep -q '^#!/usr/bin/env python3' \
  || { echo "FAIL: could not extract vm.py from the plan"; exit 1; }

if [ -n "${IMAGE:-}" ]; then
  BASE=$IMAGE
else
  BASE="$W/ubuntu-24.04-minimal-cloudimg-amd64.img"
  curl -fsSL -o "$W/SHA256SUMS" "$img_url/SHA256SUMS"
  curl -fsSL -o "$BASE" "$img_url/ubuntu-24.04-minimal-cloudimg-amd64.img"
  ( cd "$W" && sha256sum -c --ignore-missing SHA256SUMS | grep -q 'minimal-cloudimg-amd64.img: OK' ) \
    || { echo "FAIL: image sha256 mismatch"; exit 1; }
fi

out=$W/run.out
( cd "$W" && BASE="$BASE" timeout 290 python3 vm.py r kvm nobody ) > "$out" 2>&1 || true
cat "$out"

fail=0
check() { if grep -Eq "$1" "$out"; then echo "ok: $2"; else echo "FAIL: $2"; fail=1; fi; }
# QEMU: uid is the first number after "Uid:", must be non-zero; CapEff all zero.
grep -E '^WHO qemu:' "$out" | grep -Eq 'Uid: +[1-9][0-9]* ' || { echo "FAIL: qemu uid is 0 or absent"; fail=1; }
check '^WHO qemu:.*CapEff: 0+$' "qemu CapEff is empty"
grep -E '^WHO passt:' "$out" | grep -Eq 'Uid: +[1-9][0-9]* ' || { echo "FAIL: passt uid is 0 or absent"; fail=1; }
check '^VIRT=kvm$' "guest ran under kvm"
check '^INTERNET=reachable$' "guest reached the internet"
check '^DISK=writable$' "guest disk writable"
check '^SPIKE-DONE$' "guest finished"
check '^qemu exit: 0$' "qemu exited 0"

[ "$fail" -eq 0 ] && { echo "PASS"; exit 0; } || { echo "FAIL"; exit 1; }
