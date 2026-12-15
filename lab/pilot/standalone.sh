#!/usr/bin/env bash
# The positive lane: two separately enrolled standalone connectors. B is Backup only, A follows Core.
# LAB_A and LAB_B are command prefixes that run a command on each machine (a container, or env HOME=...).
# LAB_SERVER is the controller's address as the machines reach it (default REET_LAB_URL).
. "$(dirname "$0")/lib.sh"
: "${LAB_A:?}" "${LAB_B:?}"
server=${LAB_SERVER:-$REET_LAB_URL}
on_a() { $LAB_A sh -c "$TREE; $1"; }
on_b() { $LAB_B sh -c "$TREE; $1"; }
S='$HOME/.agents/skills'

want 200 GET /api/version
commit=$(body .commit)
say "controller $(body -c '{version,commit}')"
for m in a b; do
	v=$(on_$m 'reet version')
	say "connector $m: $v"
	case $v in *"($commit)"*) ;; *) die "connector $m is not the controller's build" ;; esac
done

enrol() { # MACHINE-PREFIX NAME [FLAG]
	want 201 POST /api/v2/sync/enrol-codes '{}'
	$1 env REET_ENROL_CODE="$(body .code)" reet --non-interactive agent enroll --server "$server" --env "$2" --skip-terminal-setup ${3-} >/dev/null
	want 200 GET /api/v2/sync
	body --arg h "$2" '.agents[]|select(.host==$h and .enrolledVia=="code" and (.parentId//"")=="").id'
}
A=$(enrol "$LAB_A" pilot-a --allow-apply)
B=$(enrol "$LAB_B" pilot-b)
[ -n "$A" ] && [ -n "$B" ] && [ "$A" != "$B" ] || die "two code enrolments were not recorded"
say "enrolled by code: A (follows Core, may write) and B (backup only, may not write)"

on_b "mkdir -p -m 700 $S && for n in one two three; do d=$S/pilot-\$n; mkdir -m 700 \$d
	printf -- '---\nname: pilot-%s\ndescription: Synthetic pilot skill\n---\nRevision 1 of pilot-%s.\n' \$n \$n >\$d/SKILL.md; chmod 600 \$d/SKILL.md
	printf '#!/bin/sh\nexit 7\n' >\$d/check.sh; chmod 700 \$d/check.sh; done"
on_a "mkdir -p -m 700 $S"
b_before=$(on_b "tree $S")
say "B skills digest before: $b_before"

on_a 'reet agent run >/dev/null 2>&1'
on_b 'reet agent run >/dev/null 2>&1'
private() { # both ends must agree: the machine's own status and the controller's health record
	for m in a b; do on_$m 'reet agent status' | grep -q '^Private connection: connected' || return 1; done
	call GET /api/v2/machines/health
	[ "$(body '[.machines[]|select(.state=="connected" and .connection.connected)]|length')" = 2 ]
}
if [ -z "${LAB_SKIP_PRIVATE-}" ]; then
	until_ok 90 private || { on_a 'reet agent status' >&2; die "no private connection on both connectors"; }
	say "private connection, both ends: $(body -c '[.machines[]|{host,state,path:.connection.path}]')"
else
	say "private connection NOT CHECKED (LAB_SKIP_PRIVATE)"
fi

want 200 PATCH /api/v2/sync/skills/policy "{\"agentId\":\"$B\",\"expected\":\"scan-only\",\"policy\":\"backup-only\"}"
want 200 PATCH /api/v2/sync/skills/policy "{\"agentId\":\"$A\",\"expected\":\"scan-only\",\"policy\":\"follow-core\"}"
want 200 GET /api/v2/auth/status
uid=$(body .user.id)

import_is() { call GET "/api/v2/skill-imports/$1" && [ "$(body .state)" = "$2" ]; }
for n in one two three; do # B keeps running: a restart expires the preview
	want 200 POST /api/v2/skill-imports "{\"requestKey\":\"pilot_backup_$n\",\"agentId\":\"$B\",\"environmentId\":\"$uid/pilot-b/agents\",\"name\":\"pilot-$n\"}"
	id=$(body .id)
	until_ok 60 import_is "$id" reviewing || die "no backup preview for pilot-$n"
	want 200 POST "/api/v2/skill-imports/$id/approve" "{\"previewHash\":\"$(body .previewHash)\",\"excluded\":[]}"
	until_ok 60 import_is "$id" completed || die "backup of pilot-$n did not complete"
done
say "saved three skills from B"

core=/api/v2/sync/skills/core
pin() { # pins every library skill at its head
	want 200 GET $core
	want 204 PUT $core "$(body -c '{expected:.version,members:[.options[]|{item,revision:.head,name}]}')"
	want 200 GET $core
}
pin
[ "$(body '.members|length')" = 3 ] || die "three skills were not pinned"
rev() { jq -r --arg n "pilot-$1" '.members[]|select(.name==$n).revision' "$TMP/core"; }
keep_core() { cp "$TMP/body" "$TMP/core"; }
keep_core
say "pinned in Core v$(body .version): $(body -c '[.members[]|{name,revision}]')"

# From here A runs one cycle at a time, so each step lands where the lane says it does.
on_a 'reet agent stop >/dev/null 2>&1'
cycle() { on_a 'reet agent run --once >/dev/null 2>&1'; }
add=/api/v2/sync/skills/core-add
compare() { cycle && want 200 GET "/api/v2/sync/skills/compare?agentId=$A" && cp "$TMP/body" "$TMP/compare"; }
action() { jq -r --arg n "pilot-$1" '.core.entries[]|select(.name==$n).action' "$TMP/compare"; }
request() { # CHOICES-JSON
	want 202 POST $add "$(jq -c --arg a "$A" --argjson c "$1" '{agentId:$a,version:.core.version,reportedAt,choices:$c}' "$TMP/compare")"
	receipt=$(body .id)
}
states() { want 200 GET "$add?agentId=$A" && body -c '[.items[]|{name,state}]'; }

compare
[ "$(action one)$(action two)$(action three)" = candidatecandidatecandidate ] || die "three additions were not offered"
request "$(jq -c '[.members[]|{name,revision}]' "$TMP/core")"
on_a "mkdir -m 700 $S/pilot-three && echo 'keep this local file' >$S/pilot-three/KEEP"
cycle && cycle && cycle
got=$(states)
say "batch on A: $got"
[ "$got" = '[{"name":"pilot-one","state":"added"},{"name":"pilot-three","state":"occupied"},{"name":"pilot-two","state":"added"}]' ] || die "not two additions and one skip"
for n in one two; do
	[ "$(on_a "tree $S/pilot-$n")" = "$(on_b "tree $S/pilot-$n")" ] || die "pilot-$n on A is not B's bytes and modes"
done
[ "$(on_a "ls -A $S/pilot-three; cat $S/pilot-three/KEEP")" = "KEEP
keep this local file" ] || die "the occupied folder was not left alone"
say "two exact additions; the occupied folder is intact"

revise() { # NAME: a newer library revision, made in the library so B is never touched
	want 200 GET /api/v2/skill-bundles
	local bundle head
	bundle=$(body --arg n "pilot-$1" '.bundles[]|select(.name==$n).id')
	head=$(body --arg n "pilot-$1" '.bundles[]|select(.name==$n).head')
	want 200 GET "/api/v2/skill-bundles/$bundle/revisions/$head"
	printf -- '---\nname: pilot-%s\ndescription: Synthetic pilot skill\n---\nRevision 2 of pilot-%s.\n' "$1" "$1" >"$TMP/new"
	want 200 POST "/api/v2/skill-bundles/$bundle/revisions" "$(body -c --arg n "pilot-$1" --arg h "$head" --arg d "$(base64 -w0 "$TMP/new")" \
		'{requestId:("pilot_revise_"+$n+"_"+$h),expectedBase:$h,name:$n,origin:{kind:"user"},files:[.files[]|if .path=="SKILL.md" then .data=$d else . end]}')"
}

# A clean update: the previous revision is kept, bytes and modes.
old=$(rev one)
revise one
pin && keep_core
compare
[ "$(action one)" = update ] || die "no update offered for pilot-one: $(jq -c .core.entries "$TMP/compare")"
request "[{\"name\":\"pilot-one\",\"revision\":\"$(rev one)\",\"fromRevision\":\"$old\"}]"
cycle
got=$(states)
[ "$got" = '[{"name":"pilot-one","state":"updated"}]' ] || die "the update did not confirm: $got"
[ "$(body .fromRevision)" = "$old" ] && [ "$(body .revision)" = "$(rev one)" ] || die "the receipt does not name both revisions"
previous="$S/.reet-core-backups/$receipt/previous"
[ "$(on_a "tree $previous")" = "$(on_b "tree $S/pilot-one")" ] || die "the kept previous folder is not the previous bytes and modes"
[ "$(on_a "sha256sum <$S/pilot-one/SKILL.md; stat -c %a $S/pilot-one/SKILL.md $S/pilot-one/check.sh; cmp $S/pilot-one/check.sh $previous/check.sh && echo same")" = \
	"$(sha256sum <"$TMP/new")
600
700
same" ] || die "the new install is not the pinned bytes and modes"
say "update on A: receipt $receipt, $old to $(rev one); previous folder and new install match, scripts still 0700"

if [ -n "${LAB_RESTORE-}" ]; then
# Restore the previous version from that confirmed receipt: refused while either folder differs, then done.
new=$(rev one)
core_before=$(want 200 GET $core && body -cS .)
restore() { # asks for the restore from a fresh preview; the answer's status is in $CODE
	compare
	call POST /api/v2/sync/skills/core-restore "$(jq -c --arg a "$A" --arg u "$receipt" --arg to "$old" --arg from "$new" \
		'{agentId:$a,updateId:$u,name:"pilot-one",revision:$to,fromRevision:$from,version:.core.version,reportedAt}' "$TMP/compare")"
}
restore_state() { want 200 GET "/api/v2/sync/skills/core-restore?agentId=$A" && body .state; }
installed=$(on_a "tree $S/pilot-one")
restore && [ "$CODE" = 202 ] || die "the restore was not accepted: $CODE"
on_a "cp -p $previous/SKILL.md /tmp/kept && echo tampered >>$previous/SKILL.md"
cycle
[ "$(restore_state)" = backup-changed ] || die "a tampered backup was not refused: $(body -c .)"
[ "$(on_a "tree $S/pilot-one")" = "$installed" ] || die "a refused restore changed the installation"
on_a "cp -p /tmp/kept $previous/SKILL.md"
restore && [ "$CODE" = 202 ] || die "the restore was not accepted again: $CODE"
on_a "cp -p $S/pilot-one/SKILL.md /tmp/live && echo 'my late local edit' >>$S/pilot-one/SKILL.md"
edited=$(on_a "tree $S/pilot-one")
cycle
[ "$(restore_state)" = local-changed ] || die "a late edit did not stop the restore: $(body -c .)"
[ "$(on_a "tree $S/pilot-one")" = "$edited" ] || die "a late edit was lost to a restore"
[ "$(on_a "tree $previous")" = "$(on_b "tree $S/pilot-one")" ] || die "a refused restore changed the kept folder"
on_a "cp -p /tmp/live $S/pilot-one/SKILL.md"
restore && [ "$CODE" = 202 ] || die "the restore was not accepted a third time: $CODE"
restored=$(body .id)
cycle
[ "$(restore_state)" = restored ] || die "the restore did not confirm: $(body -c .)"
[ "$(on_a "tree $S/pilot-one")" = "$(on_b "tree $S/pilot-one")" ] || die "the restored install is not the previous bytes and modes"
[ "$(on_a "tree $S/.reet-core-backups/$restored/previous")" = "$installed" ] || die "the replaced copy was not kept whole"
[ "$(on_a "ls -A $S/.reet-core-backups/$receipt")" = "" ] || die "the kept folder was copied, not moved"
[ "$(want 200 GET $core && body -cS .)" = "$core_before" ] || die "the restore changed Core"
restore && [ "$CODE" = 409 ] || die "a spent receipt restored again: $CODE"
say "restore on A: tampered backup and late edit each refused with nothing changed; then restore $restored put $old back, kept $new, Core unchanged"
fi

# A local edit made after approval survives.
old=$(rev two)
revise two
pin && keep_core
compare
[ "$(action two)" = update ] || die "no update offered for pilot-two"
request "[{\"name\":\"pilot-two\",\"revision\":\"$(rev two)\",\"fromRevision\":\"$old\"}]"
on_a "echo 'my late local edit' >>$S/pilot-two/SKILL.md"
edited=$(on_a "tree $S/pilot-two")
cycle
got=$(states)
[ "$got" = '[{"name":"pilot-two","state":"local-changed"}]' ] || die "a late edit was not refused: $got"
cycle
[ "$(on_a "tree $S/pilot-two")" = "$edited" ] || die "the late local edit did not survive"
say "late local edit on A: refused as local-changed, the edit survives another cycle"

b_after=$(on_b "tree $S")
[ "$b_after" = "$b_before" ] || die "B changed: $b_after"
say "B skills digest after:  $b_after (unchanged)"
on_a 'reet agent run >/dev/null 2>&1'
if [ -z "${LAB_SKIP_PRIVATE-}" ]; then
	until_ok 90 private || die "the private connections did not come back"
	say "private connection at the end, both ends: connected"
fi
say "standalone lane passed"
