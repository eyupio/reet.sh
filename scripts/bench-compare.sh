#!/usr/bin/env bash
# Keep each revision's samples close together on a shared CI runner.
set -euo pipefail
if test "$#" != 3; then
  echo 'Usage: scripts/bench-compare.sh BASE_DIR PR_DIR OUTPUT_DIR' >&2
  exit 2
fi
bench_base="$(cd "$1" && pwd)"
bench_pr="$(cd "$2" && pwd)"
mkdir -p "$3"
bench_out="$(cd "$3" && pwd)"
bench_work="$(mktemp -d "${TMPDIR:-/tmp}/reet-bench.XXXXXXXX")"
trap 'rm -rf "$bench_work"' EXIT
bench_regex="${BENCH_REGEX:-^Benchmark(Community|ListFor|ListForCompact|ListSkillsAPI(/.*)?|TerminalSessionsFor|AppendTerminalChatEventFor|AppendTerminalChatEventsFor32|PublishChatEvent)$}"
bench_packages=(api store terminalbroker)
bench_rounds="${BENCH_ROUNDS:-8}"
# The processor count is part of a benchmark's name (ListFor-2, ListFor-3), and a
# shared runner's count can change between samples. benchstat then reads one
# benchmark as two and compares fewer samples than were taken, so the count is
# fixed here and every sample carries the same name.
bench_cpu="${BENCH_CPU:-2}"

# Finish all compilation before measuring either revision. Each binary runs in
# its package directory, matching go test's working-directory contract. Without
# paths and version stamps in it, a package that a change does not reach builds
# to the same bytes on both sides: there is nothing to compare, so it is skipped.
for bench_side in base pr; do
  bench_tree="$bench_base"
  if test "$bench_side" = pr; then bench_tree="$bench_pr"; fi
  for bench_package in "${bench_packages[@]}"; do
    # The API test compiler can exhaust a shared runner before sampling starts.
    # Bound build parallelism and heap growth for both revisions only while compiling.
    (cd "$bench_tree" && GOMAXPROCS=2 GOMEMLIMIT=1200MiB go test -c -trimpath -buildvcs=false -o "$bench_work/$bench_side-$bench_package.test" "./internal/$bench_package")
  done
done
bench_changed=()
for bench_package in "${bench_packages[@]}"; do
  if cmp -s "$bench_work/base-$bench_package.test" "$bench_work/pr-$bench_package.test"; then
    echo "$bench_package: the same binary on both sides, not measured"
  else
    bench_changed+=("$bench_package")
  fi
done
: > "$bench_out/base.txt"
: > "$bench_out/new.txt"
if test "${#bench_changed[@]}" = 0; then exit 0; fi
for bench_round in $(seq 1 "$bench_rounds"); do
  bench_order=(base pr)
  if (( bench_round % 2 == 0 )); then bench_order=(pr base); fi
  for bench_package in "${bench_changed[@]}"; do
    for bench_side in "${bench_order[@]}"; do
      bench_tree="$bench_base"
      bench_file="$bench_out/base.txt"
      if test "$bench_side" = pr; then bench_tree="$bench_pr"; bench_file="$bench_out/new.txt"; fi
      printf '%s: %s, sample %s/%s\n' "$bench_side" "$bench_package" "$bench_round" "$bench_rounds"
      (cd "$bench_tree/internal/$bench_package" && "$bench_work/$bench_side-$bench_package.test" \
        -test.run '^$' -test.bench "$bench_regex" -test.benchmem -test.count=1 -test.benchtime=1s -test.cpu "$bench_cpu") \
        | tee -a "$bench_file"
    done
  done
done
