## BELL-HANDOFF-1: the page hands its lists to the bell, which stops reading them again (29 November 2026)

The follow-up SMALL-FIXES-1 named. The bell (`loadAttention` in `web/src/App.svelte`) and the page under it each read
the same lists on their own 15 second timers. Now the page hands over what it reads, as Home hands its entries and the
Factory handed its outcomes, and the bell's poll leaves those lists alone.

**What changed**

- `web/src/lib/home/whatWaits.ts`: the types `PageLists` (sessions, desks, outcomes, goals, each optional) and
  `OnPageRead` (`(lists, startedAt, included?)`).
- `web/src/App.svelte`: `factoryRead` is now `pageRead`, for any of the four lists. `loadAttention` only reads;
  `countAttention` counts from the lists as last read or handed over and reads none of them (the projects and machine
  names it needs are kept from the bell's last read; a desk's panes are still read once per version of the desk).
  - A handed list is counted at once, so the bell follows the page's read without waiting for its own poll.
  - The poll does not read a list handed over in the last 15 seconds (by when the page's read started). With no
    hand-over it reads the list itself, as before: a page that failed, is paused or is hidden hands nothing over, so the
    bell's next poll reads. A load after an answer or a signal always reads everything.
  - A page read that started before the bell's own last read of that list is not taken (the Factory's rule, now per
    list), and the bell's own read is dropped where the page handed over a newer one while it was on its way.
- The pages: `TerminalWorkspace.svelte` (what `/sessions` shows; through `Machines.svelte`) hands sessions, desks and
  outcomes; `SessionsPage.svelte` (`/sessions?view=list`) the same; `DesksPage.svelte` desks and sessions;
  `Factory.svelte` outcomes and goals as before, and now its rail's sessions.
- The workspace asks the list to keep its open session, which the plain list leaves out when it belongs to an
  archived or deleted pipeline. The bell must not count that one, so the workspace says which session it asked for
  (`included`) and the bell takes such a list only while its own last read, no more than a minute old, held that
  session too. So with a session open the bell reads the sessions itself about once a minute instead of every poll
  (marked `shortcut:` in the code; a list read that says which session it added would end it).

**Requests per poll period** (sessions, desks, outcomes, goals; synthetic API, timers run by hand; the Factory's period
is three 5 second polls and one 15 second poll)

| Page | before | after |
| --- | --- | --- |
| Sessions (`/sessions`), with or without a session open | 2, 2, 2, 1 | 1, 1, 1, 1 |
| Sessions list (`/sessions?view=list`) | 2, 2, 2, 1 | 1, 1, 1, 1 |
| Desks | 2, 2, 1, 1 | 1, 1, 1, 1 |
| Factory | 2, 1, 3, 3 | 1, 1, 3, 3 |
| Machines, Skills | 1, 1, 1, 1 | 1, 1, 1, 1 |

**Not changed**

- First loads. The bell reads before the page has loaded, so the first load still asks twice (Sessions 2, 2, 2, 1;
  Desks 2, 2, 1, 1; Factory 2, 1, 2, 2; Machines 2, 1, 1, 1). Skipping the bell's first read would leave it empty if
  the page then failed.
- The first poll after a load can still read twice, when the page's first read left before the bell's own.
- Two timers of the same length keep whatever phase the load gave them. Where the page's poll leaves just before the
  bell's (inside the time one read takes), its read has not landed when the bell asks, so the bell reads too, every
  period, for as long as that page stays open. The count is right either way.
- Machines reads the session list on its first load only, so it hands nothing over.

**Tests**

`web/tests/attention-contract.e2e.mjs` has a new block: on `/sessions`, `/sessions` with a session open,
`/sessions?view=list`, Desks and the Factory, over two periods, each list is asked for once a period (the counts
above); a session only the workspace's list holds is not counted and makes the bell read for itself; a session that
fails is counted after the page's poll alone; after 15 quiet seconds, and on Skills, the bell's poll reads all four.
Against a build of `main` the block fails at its first count (2, 2, 2 where 1, 1, 1 is expected), 4 runs of 4.

**The suite's instability was not the second reader**

`docs/handoffs/flaky-tests.md` put the `pagePoll` failures down to the two readers. The first run with this change
still failed there. The cause is in the suite: `pagePoll` gave the Factory's 5 second tick as soon as the last read's
request had been counted, and the page starts no read while its last one is still landing
(`reading` in `Factory.svelte`), so a tick given in that gap read nothing and the wait ran out. `factoryPoll` in the
suite now gives the tick again until a read has left; a tick during a read starts none, so it is still one read. No
timeout was lengthened.

After that: 10 passes of 10 on this change (and 10 of 10 on the version before the fixture's open session was
changed to an ended one, plus one more after the last rebuild). The suite's line is deleted from `flaky-tests.md`.

Also run on this build, each once and passing: `home`, `home-waiting`, `sessions`, `desks`, `gaffer-factory`,
`factory-pieces`, `navigation`, and `npm run check`.

**No changelog fragment**: nothing a person running reet would see changes; the bell shows the same count, a little
sooner on these pages.

**Not checked**: a real controller (all of this is against synthetic answers), a phone, the Go suite (no Go changed),
and the unchanged `main` suite's failure rate with only the suite's fix (4 runs, none failed at `pagePoll`; at 2 in 8
that is not proof by itself).
