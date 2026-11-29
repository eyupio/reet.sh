## SMALL-FIXES-1: a changelog fragment that stopped the release script, the bell's reads, and the backup size limit (29 November 2026)

Three small, unrelated fixes, one commit each.

### A fragment that was not a bullet

`python3 scripts/changelog_collect.py` stopped with
`changelog.d/skill-preferences.md: a fragment is one bullet and must start with '- '`. The fragment was two plain
lines. It is now one bullet with a bold lead and the same meaning.

Nothing in CI read a fragment: `scripts/check-notes.sh` only counted new files. It now runs the release script without
`--write` first, so the same parser that cuts a release reads every fragment on every pull request, and a malformed one
fails the `notes` check with the file's name. `scripts/check_notes_test.go` runs the real two scripts in a scratch
repository: a one-bullet fragment passes, a plain-text one fails and is named. The second test fails without the new
line in `check-notes.sh`.

Checked: the script without `--write` reads all 93 fragments and exits 0. Not checked: the workflow's own run on
GitHub (the runner image has `python3`; the first pull request after this one is the first real run). Because the
check reads every fragment and not only the pull request's own, a bad fragment that reached `main` some other way
would fail every pull request until it is fixed; that is the point, but it is worth knowing.

### The bell's reads: measured, not changed

Measured with scratch browser scripts against the built UI and synthetic API answers (first load, then two 15-second
polls, 40 ms an answer).

- Opening the bell makes no request. `/api/v2/notifications/count` is read once on a first load. On Home the bell reads
  nothing: Home hands it what waits.
- On every other page the bell (`loadAttention` in `web/src/App.svelte`) and the page under it each read the same
  lists on their own 15-second timers. The session list is read twice on a first load and twice a poll on Sessions,
  Factory, Desks and Machines; desks twice a poll on Sessions and Desks; outcomes twice a poll on Sessions. On the
  Factory page outcomes and goals are already handed over on polls and are read twice on the first load only.
- The two reads do not coincide. On Sessions the page's read left about 225 ms after the bell's left and about 145 ms
  after it had landed, on the first load and so on every poll after it.

Sharing a read that is still on its way (tried: one request per list in `web/src/lib/terminal/api.ts`, with each
caller's signal ending its own wait and a write ending the sharing) is therefore not the fix. With five pages loading
at once it removed none of the bell's second reads; it only joined reads a page starts twice in one tick (the Factory's
`loadSetup` and `loadRail` both read machines and folder projects). It also lets a read that follows a pushed event
join one that left before the event, which the separate reads never do. It was taken out again; nothing in `web/`
changed for this.

The follow-up that removes it: the page hands its session list to the bell, as Home hands its entries and the Factory
its outcomes (`factoryRead`). `loadAttention` reads and counts in one function; it has to be split so a handed list is
counted from the lists the bell last read, without reading them again, and a list that left before the bell's own last
read is not taken. About 50 lines in `App.svelte`, a hook in `terminalSessions`, and cases in
`web/tests/attention-contract.e2e.mjs`.

That suite is unstable on `main`: its Factory block failed 2 runs of 8 on an unchanged build (`pagePoll`, a page poll
that reads nothing within 5 s), and 3 of 8 with the tried change. It is not in `docs/handoffs/flaky-tests.md` yet.

Also seen and left alone: `/api/version` is read two or three times and `/api/v2/profile` twice on a first load.
