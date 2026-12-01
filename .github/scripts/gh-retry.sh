# Source this (from sh or bash) to make `gh` try again when a call fails for a reason a second try can cure.
#
# The cleanup jobs run on the self-hosted pool, where a call to api.github.com now and then fails with
# "dial tcp ...: i/o timeout" or an HTTP 502, and a script that stops at its first failed call leaves the rest of
# the day's work undone. A call is tried again, after a pause that doubles, when it failed with a timeout, a reset or
# refused connection, a failed lookup, or HTTP 429 or 5xx. Any other failure (not found, forbidden, a bad request, no
# login) is final at once, as before. A failed try leaves no output behind, so a paginated list is never printed twice.
# A DELETE that finds its target already gone (404) has done its job: the try before it may have gone through with its
# reply lost. A call that reads its input from stdin (--input -) cannot be tried again.
#
# env: GH_TRIES (default 4), GH_PAUSE (seconds before the second try, default 5, doubled each time)
gh() (
  tries=${GH_TRIES:-4}
  pause=${GH_PAUSE:-5}
  tmp=$(mktemp -d) || exit 1
  trap 'rm -rf "$tmp"' EXIT
  while :; do
    command gh "$@" >"$tmp/out" 2>"$tmp/err" && { cat "$tmp/out"; exit 0; }
    status=$?
    case " $* " in
      *" DELETE "*) if grep -q 'HTTP 404' "$tmp/err"; then exit 0; fi ;;
    esac
    tries=$((tries - 1))
    if [ "$tries" -gt 0 ] &&
      grep -Eiq 'timeout|timed out|deadline exceeded|connection (reset|refused)|unexpected EOF|temporary failure|no such host|HTTP (429|5[0-9][0-9])' "$tmp/err"; then
      echo "gh: $(head -n 1 "$tmp/err"); trying again in ${pause}s" >&2
      sleep "$pause"
      pause=$((pause * 2))
      continue
    fi
    cat "$tmp/err" >&2
    exit "$status"
  done
)
