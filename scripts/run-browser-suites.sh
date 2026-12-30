#!/bin/sh
# Runs browser suites from web/tests and reports every failure, not only the first.
#
#   scripts/run-browser-suites.sh NAME...                          run web/tests/NAME.e2e.mjs for each NAME
#   scripts/run-browser-suites.sh --list FILE --shard N --of M     run shard N of M of the suites in FILE
#
# Each line of FILE is a suite and the seconds it takes in CI. The longest go first, each to the shard with the least so far,
# so the shards end at about the same time. The seconds only balance: a line without them counts as 60, and when the
# shards drift apart, take new ones from a job's log.
#
# A suite that fails does not stop the rest. Its output is printed again after its group so it is not folded away, and
# the run ends by naming every suite that failed. The exit status is 1 if any did. A run that is cancelled while a suite is
# going (the job's time limit, or a person) names it and prints the end of what it had written, which is otherwise only
# printed when a suite ends, so a hung suite used to leave nothing in the log. A job that reaches its time limit on the
# runner is killed without that signal, though, so each suite also has a limit of its own (REET_SUITE_SECONDS, 900 by
# default, where `timeout` exists): a suite that runs past it fails by name, prints what it had written, and the rest
# still run. The slowest suite took 451 s on the pool, and the pool's runners have about one and a half CPUs. A suite
# prints little until it ends, so Playwright's own record of each browser call goes to a file, and the last calls are
# printed when a suite fails, times out or is cancelled: the call still waiting is where it hung. 200 of them, because 25
# did not reach back to the start of a 5 s wait, where a slow page lost its time. The preview server and
# REET_UI_URL are the caller's to set up, as they are for running a suite by hand.
set -u

list="" shard="" of=""
while [ $# -gt 0 ]; do
	case "$1" in
	--list) list=$2; shift 2 ;;
	--shard) shard=$2; shift 2 ;;
	--of) of=$2; shift 2 ;;
	--) shift; break ;;
	*) break ;;
	esac
done

if [ -n "$list" ]; then
	[ -n "$shard" ] && [ -n "$of" ] || { echo "--list needs --shard and --of" >&2; exit 2; }
	names=$(awk 'NF { print $1, (NF > 1 ? $2 : 60) }' "$list" | sort -k2,2nr -k1,1 | awk -v n="$shard" -v m="$of" '
		{ to = 1; for (i = 2; i <= m; i++) if (sum[i] + 0 < sum[to] + 0) to = i; sum[to] += $2; if (to == n) print $1 }')
else
	names="$*"
fi
[ -n "$names" ] || { echo "no suites to run" >&2; exit 2; }

seconds=${REET_SUITE_SECONDS:-900}
limit=""
command -v timeout >/dev/null 2>&1 && limit="timeout -k 10 $seconds"
out=$(mktemp)
calls=$(mktemp)
current="" child=""
trap 'rm -f "$out" "$calls"' EXIT
last_calls() {
	[ -s "$calls" ] || return 0
	echo "The last browser calls web/tests/$current.e2e.mjs made (a call that started and never ended is where it waited):"
	tail -n 200 "$calls"
}
cancelled() {
	[ -n "$child" ] && kill "$child" 2>/dev/null
	echo "::endgroup::"
	echo "::error title=$current cancelled::cancelled while running web/tests/$current.e2e.mjs; the end of what it had written follows."
	tail -n 60 "$out"
	last_calls
	exit 143
}
trap cancelled INT TERM
failed=""
total=0
for name in $names; do
	total=$((total + 1))
	current=$name
	echo "::group::$name"
	# In the background and waited for, so that a signal is handled at once and not after the suite ends.
	DEBUG="${DEBUG:+$DEBUG,}pw:api" DEBUG_FILE="$calls" $limit node "web/tests/$name.e2e.mjs" >"$out" 2>&1 &
	child=$!
	if wait "$child"; then
		child=""
		cat "$out"
		echo "::endgroup::"
	else
		status=$?
		child=""
		cat "$out"
		echo "::endgroup::"
		if [ -n "$limit" ] && { [ "$status" = 124 ] || [ "$status" = 137 ]; }; then
			echo "::error title=$name timed out::web/tests/$name.e2e.mjs ran for more than $seconds s and was stopped; the end of its output follows."
		else
			echo "::error title=$name failed::web/tests/$name.e2e.mjs failed; the end of its output follows."
		fi
		tail -n 40 "$out"
		last_calls
		failed="$failed $name"
	fi
done

if [ -n "$failed" ]; then
	echo "Failed:$failed" >&2
	echo "$(echo "$failed" | wc -w | tr -d ' ') of $total suites failed." >&2
	exit 1
fi
echo "All $total suites passed."
