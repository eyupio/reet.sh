## PAGES-5: Usage on one page, what is running low first (23 December 2026)

**Why:** Usage was three views behind three buttons, and Cline had a page of its own. What a person comes for (is anything
running out, how much went, where) took three presses to put together. This is the Usage part of the
[plan](../../superpowers/plans/2026-12-23-lists-setups-skills-usage.md) (tasks 11 and 12), from the
[design](../../superpowers/specs/2026-12-23-lists-setups-skills-usage-design.md).

**What changed:**

- One page, in this order: running low, the period in figures with a bar for each day, where it went, Gaffer's requests,
  plan limits, sessions, and what the controller reads for itself. 90 days is new, as long as the controller keeps reports.
- `UsagePage.svelte` reads, keeps the address and says what failed. The parts in `web/src/lib/usage/` draw. The rules
  (what is low, what changed, shares, sorting, the words) are in `usage.ts` and have unit tests.
- `/usage/cline` is this page opened at Cline's details, on all its recorded days. Its menu entry is gone.
- `?by=` is the grouping. `?view=activity`, `?view=plans` and `?view=sources` still open the page, at their section.
  Choosing things replaces the address and adds nothing to the history.
- `periodBefore` ends where the current period starts, so an hour near an autumn clock change is not counted twice.

**Worth knowing:**

- **The period before** is a second read of the same route. The page never waits for it. It is made once an hour while the
  period stays the same, and not when reet was not counting yet for the whole of it. A failure shows nothing. 90 days has
  no comparison, because the days before those are not kept; Today has none either.
- **The controller's own sources are read when their section comes near the screen**, after what stands above it has been
  read, or at once for an address that names them. They walk files on the controller's disk or ask a provider, so opening
  the page does not start them. They read again only for another period.
- **Plans are asked of the machines only by Check plan limits**, as before. The minute's refresh reads the kept answers.
- **A session records only its latest agent, model, machine and project**, so choosing a row lists the sessions that used
  it last. The page says so. Agents count sessions; the other groupings count reports, which is all the server sends.
- **Cost can't be sorted with two currencies** in the table, so that heading then is not a button.
- **The chart is one stop for Tab.** The day is worked out from where the pointer is over the chart, because 90 bars on a
  phone are about 4 px each. On a dark background the bars' contrast is 2.7 to 1, under the 3 to 1 asked of graphics: the
  day's figure in text and **Show as a table** say the same thing. The colour is the accent the rest of the client uses.
- **`usageRows` answers `[]` while the answer on screen is for another grouping.** The page shows it is reading then.
- The styles the parts share are in `UsagePage.svelte` under `:where(.usage) :global`, which has no weight of its own, so
  a part's own styles win.

**Limits:**

- The running-low cards come once the plans have been read, and move the page down when they do.
- The comparison is made when the period is first read and stays for the hour, while the figures beside it refresh each
  minute.
- The list of sessions is the latest 200 the controller sends, folded at 20. A chosen row can have used sessions that are
  not among them, and the page says how many it is showing.

**Checked:** every unit test file and `svelte-check`; the browser suites `usage`, `navigation`, `supporting-nav`,
`chat-usage`, `phone-zoom`, `empty-states` and `loading-width` on the final build. The page was looked at from 320 px to
1440 px, light and dark, with plenty of data, one agent, nothing recorded, long names, two currencies, 90 days and a
failing section. A viewer, a server without accounts and terminals switched off were compared with the page before.

**Not checked:** a real controller with real machines (the browser suites answer every request themselves), Safari, Firefox
or a real phone, and a screen reader. No Go code changed, so the Go suite was not run.
