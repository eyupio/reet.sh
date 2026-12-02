#!/usr/bin/env bash
# Checks the prune rule against a fake registry.
# shellcheck disable=SC2317 # the fakes below are called by the script sourced next, not from here
set -euo pipefail
# shellcheck source-path=SCRIPTDIR source=ghcr-prune.sh
source "$(dirname "$0")/ghcr-prune.sh"

# A call that times out the first time, as on the pool now and then, is tried again. This uses the script's own
# delete_version, so it comes before the fakes below take its place.
bin=$(mktemp -d)
trap 'rm -rf "$bin"' EXIT
cat > "$bin/gh" <<'SH'
#!/bin/sh
if ! grep -qxF -- "$*" "$GH_SEEN" 2>/dev/null; then
  echo "$*" >> "$GH_SEEN"
  echo 'Delete "https://api.github.com/x": dial tcp 20.26.156.210:443: i/o timeout' >&2
  exit 1
fi
SH
chmod +x "$bin/gh"
export GH_SEEN="$bin/seen" GH_PAUSE=0
API=/orgs/eyupio/packages/container/reet.sh
if ! PATH="$bin:$PATH" delete_version 5; then
  echo "FAIL: a delete that timed out the first time was not tried again"
  exit 1
fi

old=2020-01-01T00:00:00Z
new=$(date -u +%Y-%m-%dT%H:%M:%SZ)
DRY_RUN=false KEEP_DAYS=14
# index sha:idx (tagged) -> children sha:amd, sha:arm, sha:att; sha:orphan and sha:newer are untagged.
list_versions() {
  cat <<JSON
[{"id":1,"name":"sha:idx","created_at":"$old","tags":["latest"]},
 {"id":2,"name":"sha:amd","created_at":"$old","tags":[]},
 {"id":3,"name":"sha:arm","created_at":"$old","tags":[]},
 {"id":4,"name":"sha:att","created_at":"$old","tags":[]},
 {"id":5,"name":"sha:orphan","created_at":"$old","tags":[]},
 {"id":6,"name":"sha:newer","created_at":"$new","tags":[]}]
JSON
}
fetch_manifest() {
  case $1 in
    sha:idx) echo '{"manifests":[{"digest":"sha:amd"},{"digest":"sha:arm"},{"digest":"sha:att"}]}' ;;
    *) echo '{"layers":[]}' ;;
  esac
}
deleted=()
delete_version() { deleted+=("$1"); }

prune >/dev/null
[ "${deleted[*]}" = 5 ] || { echo "FAIL: expected only version 5 deleted, got: ${deleted[*]:-none}"; exit 1; }

deleted=()
fetch_manifest() { return 1; }
if prune >/dev/null 2>&1; then echo "FAIL: unreadable manifest should abort"; exit 1; fi
[ ${#deleted[@]} -eq 0 ] || { echo "FAIL: deleted despite unreadable manifest"; exit 1; }
echo "ghcr-prune: ok"
