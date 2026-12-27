#!/bin/sh
# Runs one shard of the Go suite under the race detector, so CI can run the shards on separate runners at once.
#
#   scripts/ci-go-shard.sh store|api-1|api-2|api-3|api-4|gaffer|rest [--print]
#
# internal/api has the most to run under -race, so it gets four runners, and each runs its tests in two processes at once:
# one process keeps fewer than two of a runner's four processors busy. The eight parts take every eighth test of one
# `go test -list`, which stays balanced as tests are added or removed. internal/store and internal/gaffer each get their
# own runner. rest is every other package. Together they run each test exactly once.
# --print shows what would run.
#
# REET_CI_PACKAGES, when it is set, names the only packages to run, one a line (scripts/ci-affected.py lists the ones a pull
# request can affect); a shard with none of them passes at once. Unset, everything runs.
#
# SQLite's C code, translated to Go (modernc.org/sqlite/lib), is compiled without the race detector: instrumenting it took
# more than half of a store test's time. Everything else, reet's code and the SQLite driver included, is still instrumented.
#
# -count=1 because the compile cache that CI keeps also holds test results, and Go would answer with an old one. It does not
# see what a test reads through another program, such as the web client's files that node transpiles.
set -eu

shard=${1:?usage: ci-go-shard.sh store|api-1|api-2|api-3|api-4|gaffer|rest [--print]}
print=${2:-}
flags="-race -gcflags=modernc.org/sqlite/lib=-race=false"
fresh="-count=1"

only() { # only <packages on stdin>: the ones of them that this change can affect
	if [ -n "${REET_CI_PACKAGES+set}" ]; then grep -Fx -e "$REET_CI_PACKAGES" || true; else cat; fi
}

run() { # run <timeout> <packages>
	# shellcheck disable=SC2086
	if [ -z "$2" ]; then echo "$shard: this change affects none of its packages"
	elif [ "$print" = "--print" ]; then echo go test $flags $fresh "-timeout=$1" $2
	else go test $flags $fresh "-timeout=$1" $2; fi
}

eighths() { # eighths <package> <first> <second>: two eighths of its tests, side by side
	[ -n "$1" ] || { run 40m ""; return; }
	work=$(mktemp -d)
	trap 'rm -rf "$work"' EXIT
	# shellcheck disable=SC2086
	go test $flags -c -o "$work/tests" "$1"
	dir=$(go list -f '{{.Dir}}' "$1")
	(cd "$dir" && "$work/tests" -test.list '^Test') >"$work/names"
	for part in "$2" "$3"; do
		awk -v n="$part" 'NR % 8 == n % 8' "$work/names" | paste -sd'|' - >"$work/$part.run"
		[ -s "$work/$part.run" ] || { echo "no tests listed for $1" >&2; exit 1; }
	done
	if [ "$print" = "--print" ]; then
		for part in "$2" "$3"; do echo "go test $flags -timeout=40m -run ^($(cat "$work/$part.run"))\$ $1"; done
		return
	fi
	(cd "$dir" && exec "$work/tests" -test.timeout=40m -test.run "^($(cat "$work/$2.run"))\$") >"$work/$2.log" 2>&1 &
	first=$!
	(cd "$dir" && exec "$work/tests" -test.timeout=40m -test.run "^($(cat "$work/$3.run"))\$") >"$work/$3.log" 2>&1 &
	second=$!
	failed=0
	wait "$first" || failed=1
	wait "$second" || failed=1
	# One after the other, so that the two do not mix.
	cat "$work/$2.log" "$work/$3.log"
	return "$failed"
}

# Read once, outside a pipe: a listing that fails must stop the run and not look like a shard with nothing to do.
module=$(go list -m)
all=$(go list ./...)
case "$shard" in
store)
	run 40m "$(echo "$all" | grep -e '/internal/store$' -e '/internal/store/' | only)"
	;;
api-1)
	eighths "$(echo "$module/internal/api" | only)" 1 5
	;;
api-2)
	eighths "$(echo "$module/internal/api" | only)" 2 6
	;;
api-3)
	eighths "$(echo "$module/internal/api" | only)" 3 7
	;;
api-4)
	eighths "$(echo "$module/internal/api" | only)" 4 8
	;;
gaffer)
	run 40m "$(echo "$module/internal/gaffer" | only)"
	;;
rest)
	run 30m "$(echo "$all" | grep -v -e '/internal/store$' -e '/internal/store/' -e '/internal/api$' -e '/internal/gaffer$' | only)"
	;;
*)
	echo "unknown shard: $shard" >&2
	exit 1
	;;
esac
