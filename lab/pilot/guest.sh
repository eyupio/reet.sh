#!/usr/bin/env bash
# The native VM lane, on a throwaway KVM host: reet's own CLI makes the template and the VM.
# Run after standalone.sh, so Core has pins a child could be asked to take.
. "$(dirname "$0")/lib.sh"
name=${LAB_VM:?a fresh VM name}
host=pilot-host
vm=$name.$host
console=$HOME/.reet/vms/$name/console.log
S=$HOME/.agents/skills

want 200 GET /api/version
commit=$(body .commit)
case $(reet version) in *"($commit)"*) ;; *) die "the VM host is not the controller's build" ;; esac
want 201 POST /api/v2/sync/enrol-codes '{}'
REET_ENROL_CODE=$(body .code) reet --non-interactive agent enroll --server "$REET_LAB_URL" --env $host --skip-terminal-setup --allow-apply >/dev/null
mkdir -p -m 700 "$S"
reet agent run >/dev/null 2>&1
sync_now() { want 200 GET /api/v2/sync && cp "$TMP/body" "$TMP/sync"; }
sync_now
H=$(jq -r --arg h $host '.agents[]|select(.host==$h and .enrolledVia=="code").id' "$TMP/sync")
[ -n "$H" ] || die "the host did not enrol by code"

# The only addition to the stock template: a unit that prints, to the VM's console, what a host
# cannot otherwise see of a guest (its own private connection, identity and skills folder).
cat >"$TMP/diag-setup" <<'SETUP'
#!/bin/sh
set -eu
sudo tee /usr/local/sbin/pilot-diag >/dev/null <<'DIAG'
#!/bin/sh
u="sudo -u ubuntu -H env XDG_RUNTIME_DIR=/run/user/1000"
while sleep 10; do
	p=$($u /usr/local/bin/reet agent status 2>&1 | sed -n 's/^Private connection: //p' | head -n 1)
	a=$($u sh -c 'sed -n "s/.*\"id\": *\"\([0-9a-f]\{12\}\).*/\1/p" ~/.config/reet/agent.json | head -n 1')
	s=$($u sh -c 'cd; { find .agents -printf "%y %m %s %p\n"; find .agents -type f -exec sha256sum {} +; } 2>/dev/null | sort | sha256sum | cut -c1-16')
	echo "PILOT-GUEST boot=$(cut -c1-8 /proc/sys/kernel/random/boot_id) machine=$(cut -c1-8 /etc/machine-id) virt=$(systemd-detect-virt) host=$(hostname) agent=$a private=${p:-none} skills=$s $(/usr/local/bin/reet version | head -n 1)" >/dev/ttyS0
done
DIAG
sudo chmod 0755 /usr/local/sbin/pilot-diag
printf '[Service]\nExecStart=/usr/local/sbin/pilot-diag\n[Install]\nWantedBy=multi-user.target\n' | sudo tee /etc/systemd/system/pilot-diag.service >/dev/null
sudo systemctl enable pilot-diag.service
SETUP

say "before prepare: $(reet agent vm status 2>&1 | tr '\n' '|')"
reet agent vm prepare --setup "$TMP/diag-setup" 2>&1 | tee "$TMP/prepare" || { grep -a 'REET-PREPARE' ~/.reet/vms/.prepare/console.log | tail -n 40 >&2; die "the template was not made"; }
grep -aq "installed reet .*($commit)" "$TMP/prepare" || die "the template does not hold the controller's build"
say "template holds: $(grep -ao 'installed reet .*' "$TMP/prepare" | head -n 1)"
reet agent vm on >/dev/null
reet agent vm status

out=$(reet agent vm start "$name" 2>&1) || { echo "$out" >&2; tail -n 40 "$console" >&2; die "the VM did not start"; }
say "start: $out"
say "passt runs as: $(pgrep -a passt | cut -d" " -f3- | tr "\n" "|")"
case $out in *"$name is enrolled as $vm."*) ;; *) tail -n 40 "$console" >&2; die "the guest did not enrol under its host" ;; esac

child() { jq -c --arg h "$vm" '[.vms[]?|select(.host==$h)]' "$TMP/sync"; }
sync_now
[ "$(child | jq length)" = 1 ] || die "the VM is not recorded once"
V=$(child | jq -r '.[0].id')
[ "$(child | jq -r '.[0]|.parentId+" "+.commit')" = "$H $commit" ] || die "the VM is not a child of its host on the same build"
jq -e --arg v "$V" '[.agents[]|select(.id==$v)]|length==0' "$TMP/sync" >/dev/null || die "the VM is listed as a machine"
want 200 GET /api/v2/machines/health
[ "$(body --arg v "$V" '[.machines[]|select(.id==$v or .agentId==$v)]|length')" = 0 ] || die "the VM has a machine health card"
[ "$(body --arg h "$H" '[.machines[]|select((.id==$h or .agentId==$h) and .state=="connected")]|length')" = 1 ] || say "note: host health is $(body -c '[.machines[]|{host,state}]')"
want 200 GET /api/v2/terminal/machines
! grep -q "$V" "$TMP/body" || die "the VM is offered where sessions pick a machine"
say "the VM is a child of $host only: $(child | jq -c '.[0]|{host,version,commit,skillPolicy,enrolledVia}')"

guest() { grep -a 'PILOT-GUEST' "$console" | tail -n 1; }
guest_private() { guest | grep -q 'private=connected'; }
until_ok 240 guest_private || { tail -n 60 "$console" >&2; die "the guest reports no private connection"; }
first=$(guest)
say "guest, from its own console: $first"
case $first in *"virt=kvm"*"($commit)"*) ;; *) die "the guest is not a KVM guest on the pinned build" ;; esac
field() { sed -n "s/.* $1=\([^ ]*\).*/\1/p" <<<"$2"; }

# The child takes its host's skill mode, and none of its own.
mode() { sync_now && child | jq -r '.[0].skillPolicy'; }
want 200 PATCH /api/v2/sync/skills/policy "{\"agentId\":\"$H\",\"expected\":\"scan-only\",\"policy\":\"backup-only\"}"
[ "$(mode)" = backup-only ] || die "the child did not take backup-only from its host"
want 200 PATCH /api/v2/sync/skills/policy "{\"agentId\":\"$H\",\"expected\":\"backup-only\",\"policy\":\"follow-core\"}"
[ "$(mode)" = follow-core ] || die "the child did not take follow-core from its host"
want 409 PATCH /api/v2/sync/skills/policy "{\"agentId\":\"$V\",\"expected\":\"follow-core\",\"policy\":\"backup-only\"}"
say "skill mode follows the host both ways; the child's own is refused: $(body .error)"

# Asked directly, as its owner would be: nothing may be queued, written or changed.
snapshot() {
	call GET /api/v2/skill-imports && body -cS '[.requests[]?|{id,state}]'
	call GET /api/v2/sync/skills/core && body -cS .
	call GET "/api/v2/sync/skills/core-add?agentId=$V" && echo "$CODE $(body -cS .)"
	call GET "/api/v2/sync/skills/core-add?agentId=$H" && echo "$CODE $(body -cS .)"
	call GET "/api/v2/sync/skills/core-restore?agentId=$V" && echo "$CODE $(body -cS .)"
	call GET "/api/v2/sync/skills/core-restore?agentId=$H" && echo "$CODE $(body -cS .)"
	bash -c "$TREE; tree $S"
}
snapshot >"$TMP/before"
skills_before=$(field skills "$(guest)")
want 200 GET /api/v2/auth/status
uid=$(body .user.id)
want 200 GET /api/v2/sync/skills/core
member=$(body -c '.members[0]')
[ "$member" != null ] || die "Core has no pin to ask a child to take: run the standalone lane first"
refused() { # LABEL, after a call
	case $CODE in 4??) say "refused for the child: $1 answered $CODE $(body -c .)" ;; *) die "$1 was not refused for a VM: $CODE" ;; esac
}
call POST /api/v2/skill-imports "{\"requestKey\":\"pilot_child_backup_1\",\"agentId\":\"$V\",\"environmentId\":\"$uid/$vm/agents\",\"name\":\"pilot-one\"}"
refused "an explicit backup"
call POST "/api/v2/skills/$(jq -r .item <<<"$member")/use-version" "{\"agentId\":\"$V\"}"
refused "use this version"
call GET "/api/v2/sync/skills/compare?agentId=$V"
say "comparing the child answers $CODE $(body -c '{state,entries:(.core.entries|length?)}' 2>/dev/null || head -c 120 "$TMP/body")"
want 200 GET /api/v2/sync/skills/core
call POST /api/v2/sync/skills/core-add "$(body -c --arg a "$V" --argjson now "$(date +%s%3N)" '{agentId:$a,version,reportedAt:$now,choices:[.members[0]|{name,revision}]}')"
refused "a reviewed Core addition"
if [ -n "${LAB_RESTORE-}" ]; then
want 200 GET /api/v2/sync/skills/core
call POST /api/v2/sync/skills/core-restore "$(body -c --arg a "$V" --argjson now "$(date +%s%3N)" \
	'{agentId:$a,updateId:"AAAAAAAAAAAAAAAAAAAAAAAAAA",name:.members[0].name,revision:("a"*32),fromRevision:.members[0].revision,version,reportedAt:$now}')"
refused "a reviewed restore"
fi
sleep 30 # three of the guest's own reports, and several polls by it and by its host
snapshot >"$TMP/after"
cmp -s "$TMP/before" "$TMP/after" || { diff "$TMP/before" "$TMP/after" >&2; die "a refused request left something behind"; }
[ "$(field skills "$(guest)")" = "$skills_before" ] || die "the guest's skills folder changed"
say "after the refusals: no import queued, Core and all four receipts unchanged, host folder and guest folder ($skills_before) unchanged"

# Stop and start: the same enrolment, not a second one.
reet agent vm stop "$name"
out=$(reet agent vm start "$name" 2>&1)
say "second start: $out"
case $out in *enrolled*) die "a second start enrolled again" ;; esac
came_back() { [ "$(field boot "$(guest)")" != "$(field boot "$first")" ] && guest_private; }
until_ok 240 came_back || { tail -n 60 "$console" >&2; die "the guest did not come back with a private connection"; }
again=$(guest)
say "guest after stop and start: $again"
for f in machine agent host; do
	[ "$(field $f "$again")" = "$(field $f "$first")" ] || die "the guest's $f changed across stop and start"
done
sync_now
[ "$(jq '.vms|length' "$TMP/sync")" = 1 ] && [ "$(child | jq -r '.[0].id')" = "$V" ] || die "stop and start made a second enrolment"
say "one enrolment, same identity, new boot"

reet agent vm stop "$name"
reet agent vm destroy "$name" --confirm
reet agent stop >/dev/null 2>&1 || true
say "native VM lane passed"
