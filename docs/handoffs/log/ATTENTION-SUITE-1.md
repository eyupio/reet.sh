## ATTENTION-SUITE-1: the attention suite is stable; the bell keeps its own reads (29 November 2026)

SMALL-FIXES-1 left two things: `web/tests/attention-contract.e2e.mjs` failed about one run in four, and the bell and
the page under it each read the same lists every 15 seconds.

**The suite**

The failures were not caused by the two readers. The suite gives the Factory's 5 second tick by hand, and gave it as
soon as the last read's request had been counted. The page starts no read while its last one is still landing
(`reading` in `Factory.svelte`), so a tick given then read nothing and the suite waited for a read that never left.
`factoryPoll` now gives the tick again until a read has left, and still expects exactly one read. No timeout changed
and nothing is skipped. 12 of 12 runs passed against a build of this branch, where 2 of 8 failed before. The suite's
line is gone from `docs/handoffs/flaky-tests.md`.

**The bell: built, reviewed twice, and not shipped**

The page handing its lists to the bell was built (`pageRead` in `App.svelte`, hand-overs from the workspace, the
Sessions list, Desks and the Factory). It did halve the reads: per 15 seconds, sessions, desks and outcomes went from
two reads each to one on Sessions and Desks.

It was taken out again. A first review found five ways it made the bell staler or wrong (up to 30 seconds old where
`main` is 15; a session the workspace keeps by `?session=` counted for up to 90 seconds; a poll dropping the read that
follows an answer; a backward clock step; repeated reads of a desk that cannot be read). The fixes added a watch
timer, a count of loads in flight, a clock check and a server mark on the kept row. A second review of those found
seven more: a watch read replacing a slow poll and reading only its own list, state refilling during sign-out, the
marked row pushing a real one out of the 100 row limit, an older count briefly written over a newer one, and three
smaller ones. Each round of fixes bred more timing cases, to save one small request per list per period.

The decision (the owner's): the bell reads for itself, as on `main`. It is always at most one poll old and has no
timing rules to get wrong, which matters more on call than the requests saved.

**If this is picked up again**

Do not hand lists over by time stamps. The clean shape is one owner of each list: a small store that reads a list
once per period and that both the bell and the page subscribe to, so there is one reader and nothing to reconcile.
That is a larger change to the four pages than the hand-over was.

**Checked**

- `attention-contract` 12 of 12 against a build of this branch (no bell change in it).
- `npm run check` passes.

**Not checked**

- The suite fix is in test code only; it was not run in CI before this pull request.
