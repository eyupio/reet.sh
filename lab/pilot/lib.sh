# Shared by the pilot lanes. Synthetic data and a throwaway controller only.
set -euo pipefail
: "${REET_LAB_URL:?the lab controller's address}" "${REET_LAB_COOKIE:?the lab account's session}"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

say() { printf 'PILOT %s\n' "$*"; }
die() { printf 'PILOT FAIL %s\n' "$*" >&2; [ -f "$TMP/body" ] && head -c 600 "$TMP/body" >&2; echo >&2; exit 1; }

# call METHOD PATH [JSON]: the answer is in $TMP/body and its status in $CODE.
call() {
	CODE=$(curl -sS -o "$TMP/body" -w '%{http_code}' -X "$1" -H "Cookie: reet_session=$REET_LAB_COOKIE" \
		-H 'Content-Type: application/json' -H "Origin: $REET_LAB_URL" ${3:+-d "$3"} "$REET_LAB_URL$2")
}
# want STATUS METHOD PATH [JSON]: call, and stop unless the status is the one wanted.
want() {
	local status=$1
	shift
	call "$@"
	[ "$CODE" = "$status" ] || die "$1 $2 answered $CODE, not $status"
}
body() { jq -r "$@" "$TMP/body"; }

# Paths, kinds, modes, sizes and bytes of a folder, as one digest. Run inside a machine.
TREE='tree() { (cd "$1" && { find . -mindepth 1 \( -type f -printf "f %m %s %p\n" -o -type d -printf "d %m %p\n" -o -printf "%y %p %l\n" \) | LC_ALL=C sort; find . -type f -print0 | LC_ALL=C sort -z | xargs -0r sha256sum; } | sha256sum | cut -d" " -f1); }'

# until_ok SECONDS COMMAND...: try once a second until it succeeds.
until_ok() {
	local n=$1
	shift
	while ! "$@"; do
		n=$((n - 1))
		[ "$n" -gt 0 ] || return 1
		sleep 1
	done
}
