#!/bin/sh
# Exercise gh-retry.sh with a fake `gh` that fails the way the real one does on the pool: a dial timeout, an HTTP 502,
# a not found, and a try that printed half a page before it failed.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/bin"

# Each call is answered by the next line of $work/plan: ok, partial, timeout, 502 or 404; anything else is an error
# nobody can cure.
cat > "$work/bin/gh" <<SH
#!/bin/sh
n=\$(cat "$work/calls" 2>/dev/null || echo 0)
n=\$((n + 1))
echo "\$n" > "$work/calls"
case \$(sed -n "\${n}p" "$work/plan") in
  ok) echo "page \$n" ;;
  partial) echo "half a page"; echo 'Get "https://api.github.com/x": dial tcp 20.26.156.210:443: i/o timeout' >&2; exit 1 ;;
  timeout) echo 'Get "https://api.github.com/x": dial tcp 20.26.156.210:443: i/o timeout' >&2; exit 1 ;;
  502) echo 'gh: Bad Gateway (HTTP 502)' >&2; exit 1 ;;
  404) echo 'gh: Not Found (HTTP 404)' >&2; exit 1 ;;
  *) echo 'gh: something nobody can cure' >&2; exit 1 ;;
esac
SH
chmod +x "$work/bin/gh"
PATH="$work/bin:$PATH"
GH_PAUSE=0
export GH_PAUSE
# shellcheck source-path=SCRIPTDIR source=gh-retry.sh
. "$here/gh-retry.sh"

# try "PLAN" ARGS...: run gh against the plan, leaving out, status and calls behind.
try() {
  printf '%s\n' "$1" | tr ' ' '\n' > "$work/plan"
  shift
  rm -f "$work/calls"
  status=0
  out=$(gh "$@" 2>"$work/err") || status=$?
  calls=$(cat "$work/calls")
}
fail() {
  echo "FAIL: $1 (status $status, calls $calls, out [$out], err [$(cat "$work/err")])"
  exit 1
}

try "timeout 502 ok" api /x
{ [ "$status" = 0 ] && [ "$calls" = 3 ] && [ "$out" = "page 3" ]; } || fail "a timeout and a 502 should be tried again, and the third answer used"

try "partial ok" api --paginate /x
{ [ "$status" = 0 ] && [ "$out" = "page 2" ]; } || fail "a try that failed left its output behind"

try "timeout timeout timeout timeout ok" api /x
{ [ "$status" != 0 ] && [ "$calls" = 4 ] && grep -q 'i/o timeout' "$work/err"; } || fail "four timeouts in a row should fail after four tries, saying why"

try "404 ok" api /x
{ [ "$status" != 0 ] && [ "$calls" = 1 ] && grep -q 'HTTP 404' "$work/err"; } || fail "not found should fail at once"

try "boom ok" api /x
{ [ "$status" != 0 ] && [ "$calls" = 1 ]; } || fail "a failure nobody can cure should not be tried again"

try "timeout 404" api -X DELETE /x
{ [ "$status" = 0 ] && [ "$calls" = 2 ]; } || fail "a delete that finds its target gone should count as done"

try "404" api --method DELETE /x
{ [ "$status" = 0 ] && [ "$calls" = 1 ]; } || fail "a delete of something already gone should count as done"

try "ok" api -X DELETE /x
{ [ "$status" = 0 ] && [ "$out" = "page 1" ]; } || fail "a delete that works should say what it printed"
echo "gh-retry: ok"
