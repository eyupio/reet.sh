## BELL-HANDOFF-1: the page hands its lists to the bell, which stops reading them again (29 November 2026)

The follow-up SMALL-FIXES-1 named. The bell (`loadAttention` in `web/src/App.svelte`) and the page under it each read
the same lists on their own 15 second timers. Now the page hands over what it reads, as Home hands its entries and the
Factory handed its outcomes, and the bell's poll leaves those lists alone.

The standard it is held to: the bell's count is never older or wronger than when the bell read every list itself every
15 seconds; it may be fresher. A review of the first version found five ways it was not, and they are fixed here (the
second commit); each is named below with its test.

**What changed**

- `web/src/lib/home/whatWaits.ts`: the types `PageLists` (sessions, desks, outcomes, goals, each optional) and
  `OnPageRead` (`(lists, startedAt)`).
- `web/src/App.svelte`: `factoryRead` is now `pageRead`, for any of the four lists. `loadAttention` only reads;
  `countAttention` counts from the lists as last read or handed over and reads none of them (the projects and machine
  names it needs are kept from the bell's last read).
  - A handed list is counted at once, so the bell follows the page's read without waiting for its own poll.
  - The poll does not read a list handed over in the last 15 seconds (by when the page's read started). With no
    hand-over it reads the list itself, as before. A load after an answer or a signal always reads everything.
  - A page read that started before the bell's own last read of that list is not taken (the Factory's rule, now per
    list), and the bell's own read is dropped where the page handed over a newer one while it was on its way.
- The pages: `TerminalWorkspace.svelte` (what `/sessions` shows; through `Machines.svelte`) hands sessions, desks and
  outcomes; `SessionsPage.svelte` (`/sessions?view=list`) the same; `DesksPage.svelte` desks and sessions;
  `Factory.svelte` outcomes and goals as before, and now its rail's sessions.

**The five findings**

1. *A list could be up to 30 seconds old.* The poll after a hand-over leaves the list alone; if the page then hands
   nothing more (a read fails, a dialog holds its poll), the next read was a whole period later. Now a poll that
   leaves lists alone watches them (`watchHanded`): a list the page has handed no newer read of, 17 seconds after the
   last, is read then, by itself (`loadAttention(true, only)` reads just those lists and no other). Lists handed over
   within half a second of each other are read together; a second late list read while the first is on its way reads
   both, so neither read is lost.
2. *A session the plain list leaves out could be counted.* The workspace asks the list to keep its open session, which
   the plain list leaves out when its pipeline was archived or deleted. The first version guessed (it took such a list
   only while the bell's own read, under a minute old, held the session), which was wrong for up to 90 seconds when
   the pipeline was archived elsewhere, and made the bell read the sessions itself once a minute. Now the server says:
   `TerminalSessionsForListing` (`internal/store/store_terminal.go`) marks the one row it kept only because it was
   asked for (`included`, absent from the JSON when false; one extra single-row query, only when a session is asked
   for), and `pageRead` drops a marked row. The minute rule and its `shortcut:` are gone. Nothing else reads that
   field; the MCP server does not read this list.
3. *A poll could throw away a load that always reads.* A poll that started while an answer's load was on its way took
   its place and, the page having just handed its list over, read nothing, so an answered item stayed until the next
   poll. Now a poll (or a watch's read) that starts while such a load is on its way reads everything too (`answering`).
4. *A clock set back held the handed lists.* Every stamp is `Date.now()`. A stamp ahead of the clock is now forgotten
   (`checkClock`, at the top of `pageRead` and `loadAttention`).
5. *A desk that cannot be read was asked for more often.* Counting on every hand-over read the panes each time. Now
   only the bell's own poll reads panes; a hand-over counts with the panes last read.

Also: signing out, or a sign-in that ended, forgets the lists, the stamps and the bell's entries (`forgetAttention`).

**Requests per poll period** (sessions, desks, outcomes, goals; synthetic API, timers run by hand; the Factory's period
is three 5 second polls and one 15 second poll)

| Page | `main` | now |
| --- | --- | --- |
| Sessions (`/sessions`), with or without a session open | 2, 2, 2, 1 | 1, 1, 1, 1 |
| Sessions list (`/sessions?view=list`) | 2, 2, 2, 1 | 1, 1, 1, 1 |
| Desks | 2, 2, 1, 1 | 1, 1, 1, 1 |
| Factory | 2, 1, 3, 3 | 1, 1, 3, 3 |
| Machines, Skills | 1, 1, 1, 1 | 1, 1, 1, 1 |

The same over four periods after each load. Never more than `main`.

**Not changed**

- First loads. The bell reads before the page has loaded, so the first load still asks twice (Sessions 2, 2, 2, 1;
  Desks 2, 2, 1, 1; Factory 2, 1, 2, 2; Machines 2, 1, 1, 1). Skipping the bell's first read would leave it empty if
  the page then failed.
- The first poll after a load can still read twice, when the page's first read left before the bell's own.
- Two timers of the same length keep whatever phase the load gave them. Where the page's poll leaves just before the
  bell's (inside the time one read takes), its read has not landed when the bell asks, so the bell reads too, every
  period, for as long as that page stays open. The count is right either way.
- Machines reads the session list on its first load only, so it hands nothing over.
- A list the page stops handing over is read 17 seconds after its last hand-over, where `main` read it within 15.
  The two seconds are the room a page's read is given to land before the bell reads in its place.

**Tests**

`web/tests/attention-contract.e2e.mjs`, two new blocks.

- The first: on `/sessions`, `/sessions` with a session open, `/sessions?view=list`, Desks and the Factory, over two
  periods, each list is asked for once a period; with the open session one the server marked `included` (and failed),
  the page's list is still taken and that row is not counted (finding 2); a session that fails is counted after the
  page's poll alone; after 15 quiet seconds, and on Skills, the bell's poll reads all four. Against a build of `main`
  it fails at its first count (2, 2, 2 where 1, 1, 1 is expected).
- The second, one case a finding: a desk that cannot be read is asked for once a period (5); six periods with a
  session open, the clock moved by hand, each list once a period (1); the bell's poll 13 seconds after a hand-over
  leaves the page's lists alone and they are read about 4 seconds later with no poll (1); with the clock set back a
  minute the page's read is still taken and the bell's poll still reads (4); an approval answered in the bell on
  Desks, with the trailing load held on its way when the poll comes, still leaves the bell (3).
- Each was seen to fail with its fix taken out of `App.svelte` and the UI rebuilt: 1 at the watch's read (0, 0 where
  1, 1), 2 at the bell's count on the marked session's page, 3 at the bell's count after the answer, 4 at the count
  after the clock was set back, 5 at the desk reads (2 where 1).
- `internal/store/store_terminal_listing_test.go`: only the row kept for the link is marked, only where the plain list
  leaves it out, and a plain list marks none.

**The suite's instability was not the second reader**

`docs/handoffs/flaky-tests.md` put the `pagePoll` failures down to the two readers. The first run with the hand-over
still failed there. The cause is in the suite: `pagePoll` gave the Factory's 5 second tick as soon as the last read's
request had been counted, and the page starts no read while its last one is still landing
(`reading` in `Factory.svelte`), so a tick given in that gap read nothing and the wait ran out. `factoryPoll` in the
suite now gives the tick again until a read has left; a tick during a read starts none, so it is still one read. No
timeout was lengthened.

The suite passed 10 runs of 10 on the final build (and 10 of 10 on the first version). Its line is deleted from
`flaky-tests.md`.

Also run on the final build, each once and passing: `home`, `home-waiting`, `sessions`, `desks`, `gaffer-factory`,
`factory-pieces`, `navigation`, `session-workspace`, `npm run check`, `go build ./...`, `go vet ./...`, and
`go test` for `internal/store` and `internal/api`.

**No changelog fragment**: nothing a person running reet would see changes; the bell shows the same count, a little
sooner on these pages.

**Not checked**: a real controller (the browser cases are all against synthetic answers, so the `included` mark is
tested in the store and in the browser but not end to end), a phone, the rest of the Go suite, and the unchanged
`main` suite's failure rate with only the suite's fix (4 runs, none failed at `pagePoll`; at 2 in 8 that is not proof
by itself). The watch's second-late-list path (two lists handed over more than half a second apart, both gone stale)
has no test of its own.
