## HARDEN-LISTS-1: a shared list that fails to load no longer reads as deleted (9 December 2026)

Why. A sweep of every routed page at 390 px with every API call answering 500, and again with every call aborted,
showed each page keeps its shell and says what failed (most with a retry). The one wrong answer was `/lists/<id>`: any
failed read said "That list is not here."

What changed.

- `ListView.svelte`: only a 403 or 404 reads as "That list is not here."; anything else says "The list could not be
  read." with Try again (`load()` now shows the skeleton again while it retries).
- `web/tests/list-load-error.e2e.mjs`: 500 then retry, and 404 with no retry, at 390 and 1280.

Not done. The sweep also answered every call with `{}`; pages that throw on that shape were left alone because the
server never sends it. Overflow at 320 to 412 px is already held by `phone-zoom.e2e.mjs` (46 screens, passes). Not
swept: the signed-out entry pages, Join, Setup, Reset and the MCP consent page.
