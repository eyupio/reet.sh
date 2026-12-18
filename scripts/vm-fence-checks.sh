#!/usr/bin/env bash
# Runs the "On the built feature" checks in docs/research/micro-vm-fence-spike.md on a KVM machine, as the user the
# reet agent runs as (root is fine: QEMU then drops to nobody), and writes the results to docs/research/micro-vm-fence-results.md. It never prints or writes a
# real key: the leak search reports only the names of files that match.
#
#   scripts/vm-fence-checks.sh NAME [OLD]
#
# NAME is a new VM to make (it is stopped at the end). OLD, if given, is a kept VM made before fencing (check 5); give
# it only on a machine that is not fenced yet. Optional: REPO=OWNER/NAME, a scratch repository the guest may push a
# throwaway branch to (check 2). The checks inside the VM are a block you paste into a terminal in it.
set -u
name=${1:?usage: scripts/vm-fence-checks.sh NAME [OLD]}
old=${2:-}
here=$(cd "$(dirname "$0")/.." && pwd)
out="$here/docs/research/micro-vm-fence-results.md"
vmdir="$HOME/.reet/vms"
results=()
note() { results+=("- $1"); printf '%s\n' "$1"; }
ask() { local a; read -r -p "$1 [y/n] " a; [ "$a" = y ]; }
# The agent is a user unit for an ordinary user and may be a system unit for root.
if systemctl --user cat reet-agent.service >/dev/null 2>&1; then scope=(--user); else scope=(); fi
running() { reet agent vm status 2>&1 | grep -F -- "$name" | grep -qi running; }

[ -w /dev/kvm ] || { echo "/dev/kvm is not writable by this user: run as the agent's user, in the kvm group unless root."; exit 1; }
command -v reet >/dev/null || { echo "reet is not on PATH."; exit 1; }
echo "reet $(reet --version 2>&1 | head -1)"

# The leak search needs the real values; they are read without echo and only ever passed to grep.
read -r -s -p "Real GH_TOKEN handed to VMs (Enter to skip): " real_gh; echo
read -r -s -p "Real ANTHROPIC_API_KEY handed to VMs (Enter to skip): " real_ak; echo
read -r -s -p "Real CLAUDE_CODE_OAUTH_TOKEN handed to VMs (Enter to skip): " real_ot; echo

if [ -n "$old" ]; then
  reet agent vm fence on
  if reet agent vm start "$old" 2>&1 | grep -q -- "--unfenced-once"; then r=PASS; else r=FAIL; fi
  if reet agent vm start "$old" --unfenced-once; then reet agent vm stop "$old"; else r=FAIL; fi
  note "5 old VM refused, then started once unfenced: $r"
else
  note "5 old VM: not run (no OLD given)"
  reet agent vm fence on
fi

# Every later check means nothing unless the machine is fenced: stop here if fence on did not take.
if ! reet agent vm status 2>&1 | grep -q '^VMs fenced'; then
  echo "The machine is not fenced (see fence on's message above). Nothing was started; fix that and run this again."
  exit 1
fi
t0=$(date +%s)
if reet agent vm start "$name" 2>&1 | tee /dev/stderr | grep -qx "Started $name."; then r=PASS; else r=FAIL; fi
secs=$(( $(date +%s) - t0 ))
note "1a fenced start of $name: $r"
note "9 start took ${secs}s (near 120s means the network-online wait)"
reet agent vm status
ask "1b Did $name enrol and does Sessions open a terminal in it?" && note "1b enrol and terminal: PASS" || note "1b enrol and terminal: FAIL"

repo=${REPO:-}
cat <<GUEST

Paste this into a terminal in $name, then paste back the GUEST lines it prints, then a line saying END:
------------------------------------------------------------------------
r(){ if eval "\$2" >/tmp/c.out 2>&1; then echo "GUEST \$1: PASS"; else echo "GUEST \$1: FAIL: \$(tail -1 /tmp/c.out | cut -c1-120)"; fi; }
r 8 'cat /sys/class/virtio-ports/*/name | grep -qx reet.1'
r 2-claude 'claude -p "say hello" | grep -q .'
r 2-gh 'gh api user --jq .login'
[ -n "$repo" ] && r 2-push '(d=\$(mktemp -d) && git clone -q https://github.com/$repo "\$d" && cd "\$d" && b=reet-fence-check-\$\$ && git checkout -qb \$b && git commit -q --allow-empty -m check && git push -q origin \$b && git push -q origin --delete \$b)'
r 10 'sudo apt-get update -qq && sudo apt-get install -y -qq jq && jq --version'
r 7 'sudo systemctl restart reet-bridge.service && sleep 5 && claude -p "say hello" | grep -q .'
------------------------------------------------------------------------
GUEST
while IFS= read -r line && [ "$line" != END ]; do
  case $line in GUEST*) note "${line#GUEST }" ;; esac
done

note "3 agent unit: ${scope[*]:-system}, KillMode=$(systemctl "${scope[@]}" show -p KillMode --value reet-agent.service)"
if ask "3 Restart the live reet agent now (its sessions and anything it started may be interrupted)?"; then
  systemctl "${scope[@]}" restart reet-agent.service; sleep 15
  if running; then r=PASS; else r=FAIL; fi
  note "3a VM still running after the agent restarted: $r"
  ask "3b Is the session in $name still working?" && note "3b session survives: PASS" || note "3b session survives: FAIL"
else
  note "3 agent restart: not run (declined)"
fi

pkill -f "agent vm egress --socket .*/$name/" || true; sleep 2
reet agent vm status >/dev/null 2>&1; sleep 2
if pgrep -f "qemu.*$vmdir/$name/" >/dev/null; then r=FAIL; else r=PASS; fi
note "4a QEMU stopped once its proxy was killed: $r"
reet agent vm start "$name" >/dev/null 2>&1
read -r -p "4b In a terminal in $name run: sudo poweroff  ... then press Enter here. " _; sleep 2
if pgrep -f "agent vm egress --socket .*/$name/" >/dev/null; then r=FAIL; else r=PASS; fi
note "4b proxy gone after the guest powered off: $r"

leaks=""
for v in "$real_gh" "$real_ak" "$real_ot"; do
  [ -n "$v" ] || continue
  leaks+=$(sudo grep -rlF -- "$v" "$vmdir/$name" 2>/dev/null)
  journalctl "${scope[@]}" -u reet-agent.service | grep -qF -- "$v" && leaks+=" reet-agent journal"
done
if [ -z "$real_gh$real_ak$real_ot" ]; then note "6 leak search: not run (no real values given)"
elif [ -z "$leaks" ]; then note "6 real values in no VM file or agent log: PASS (disk read raw; compressed clusters not searched)"
else note "6 real values found in: $leaks: FAIL"; fi

reet agent vm stop "$name" >/dev/null 2>&1
{ printf '# Fenced VM checks on a KVM machine\n\nRun %s with %s.\n\n' "$(date -u +%FT%TZ)" "$(reet --version 2>&1 | head -1)"
  printf '%s\n' "${results[@]}"; } > "$out"
echo; echo "Wrote $out. Commit and push it on the branch:"
echo "  git add docs/research/micro-vm-fence-results.md && git commit -m 'Record the fenced VM checks' && git push"
