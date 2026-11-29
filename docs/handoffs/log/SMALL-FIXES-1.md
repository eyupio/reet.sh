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

### The 512 MiB backup limit

A copy is held whole in memory: the snapshot is read into a slice, sealed, opened again to check it, written and
uploaded from that slice, and a restore, an import and a fetch from a destination read one whole. The limit bounds that
memory, in `internal/sealed/archive.go` (`MaxObjectBytes`, used by `internal/backup` and `internal/setup`),
`internal/objectstore/s3.go` (a fetch) and `internal/backup/restore.go` (`MaxImportBytes`, an upload to
`/api/v2/admin/backups/import`). Streaming means a sealed format written and checked in pieces, a multipart upload and
a restore that reads from disk: well over 150 lines, so the limit stays.

What already held: a snapshot over the limit fails before it is read into memory, with its size and the limit; the run
is recorded as failed and shown as the last run; a scheduled run tells the administrators (`OnScheduledFailure`). The
limit was a constant, so no test covered it. `docs/backups.md` said the limit; the page did not.

Changed:

- `maxObjectBytes` in `internal/backup` is a variable, so tests can lower it.
- A copy is refused when it passes the limit once sealed. Sealing adds a header, so a copy that does not compress
  could fit before and not after, and every way of bringing it back would refuse it.
- The page's status has a `backup.near_limit` warning for the instance once the database file is over four fifths of
  the limit, and `maxCopyBytes`. The page shows the warning under Needs attention, as it shows any finding, and
  **Largest copy** under Backup policy. `docs/backups.md` says both.

`internal/backup/size_limit_test.go`: a scheduled copy over the limit fails with the sentence, leaves a failed run and
nothing on disk, and is told once (this one passes without the change apart from needing the variable); a copy over
the limit only once sealed is not taken; the warning appears past four fifths, for the instance only. The last two fail
without the change. `web/tests/admin-backups.e2e.mjs` checks the policy row in light and dark at 1440, 390 and 320 px
(fails on the old build) and the warning at 1440 px light and 390 px dark.

Not done: the warning reads the database file, which holds free pages a snapshot leaves out, so it can come early, and
a person's own copy (a JSON export) has no warning. No real database near 512 MiB was copied; the tests lower the
limit. Streaming is the follow-up, in this order: seal and check in pieces to a file, upload that file in parts, then
restore from a file.
