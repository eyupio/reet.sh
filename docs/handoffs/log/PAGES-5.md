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

- **The period before** is a second read of the same route. The page never waits for it. The answer is kept for an hour while
  the period stays the same, and the words are worked out from it and the figures on screen, so they move together. It is
  not read when reet was not counting yet for the whole of it. A failure shows nothing and is tried again with the next
  minute's refresh. 90 days has no comparison, because the days before those are not kept; Today has none either.
- **The controller's own sources are read when their section comes near the screen**, after what stands above it has been
  read, or at once for an address that names them. They walk files on the controller's disk or ask a provider, so opening
  the page does not start them. They read again only for another period.
- **Plans: an ordinary read can ask a machine too**, as before. Opening the page and each minute's refresh read
  `GET /api/v2/machines/{id}/accounts`, which gives the controller's kept answer while it is under five minutes old, no
  window in it has reset since it was read and every signed-in plan's limits were asked for; otherwise it asks the machine,
  if it is online (`machineAccounts` and `answeredLimits` in `internal/api/accounts.go`). **Check plan limits** has every
  machine read again, however new the kept answer is.
- **Gaffer's requests are counted apart from the agents' reports**, and `since` covers the reports only. So Gaffer's section
  shows for an account whose agents have reported nothing, and the sentence there speaks of the agents.
- **Every date is written by `time.ts`** (`dayLabel`, or `formatWhen` with its time), in the order the person chose, or the
  device's when they chose none.
- **A session records only its latest agent, model, machine and project**, so choosing a row lists the sessions that used
  it last. The page says so. Agents count sessions; the other groupings count reports, which is all the server sends.
- **Cost can't be sorted with two currencies** in the table, so that heading then is not a button.
- **The chart is one stop for Tab.** The day is worked out from where the pointer is over the chart, because 90 bars on a
  phone are about 4 px each. The bars, and the shares under **Where it went**, are filled with `--accent-text`: the same as
  `--accent` in light, and 6.4 to 1 on the dark card, where `--accent` is 2.7 to 1.
- **`usageRows` answers `[]` while the answer on screen is for another grouping.** The page shows it is reading then.
- The styles the parts share are in `UsagePage.svelte` under `:where(.usage) :global`, which has no weight of its own, so
  a part's own styles win.

**Limits:**

- The running-low cards come once the plans have been read, and move the page down when they do.
- The period before ends at the time of day it was read, so it can be up to an hour short of the figures beside it, and the
  percentage can be off by more than an hour's share when that hour held a burst. One more than 90 minutes old (a tab that
  slept) is dropped until it has been read again.
- Printed without scrolling down first, **Read from the controller** has no figures: they are read when it comes near.
- The list of sessions is the latest 200 the controller sends, folded at 20. A chosen row can have used sessions that are
  not among them, and the page says how many it is showing.

**Checked:** every unit test file and `svelte-check`; the browser suites `usage`, `navigation`, `supporting-nav`,
`chat-usage`, `phone-zoom`, `empty-states` and `loading-width` on the final build, `usage` also with the page's CPU
slowed four times. The page was looked at from 320 px to 1440 px, light and dark, with plenty of data, one agent,
nothing recorded, long names, two currencies, 90 days and a failing section. A viewer, a server without accounts and
terminals switched off were compared with the page before.

**Not checked:** a real controller with real machines (the browser suites answer every request themselves), Safari, Firefox
or a real phone, and a screen reader. No Go code changed, so the Go suite was not run.

**The last task of the pull request (24 December):**

- **Skill insights** says Skills & tools and is as wide as its header. Its two text links are 44 px on coarse pointers.
- **Year, month, day** was written with Swedish words ("3 nov. 2026"). `time.ts` now writes `2026-11-03 14:05`,
  `2026-11-03`, and `Nov 3` for a day without its year, as on the chart's axis; the preview in Personal settings uses the
  same rule. An Activity heading keeps its weekday: `Tuesday, November 3`, or `Tuesday 2026-11-03` in another year. The
  other orders are unchanged.
- **Setups with remote terminals unavailable** (off by default, or no HTTPS public URL) opened on Saved setups with an
  error: every fleet route answers 403 then. The page asks `/api/v2/terminal/status` as it starts the other reads, and
  draws no tabs, buttons or dialogs until it is known that terminals are on (the status says so, or a fleet read answers).
  When they are not, it shows the command line's setups and one sentence saying what the rest needs, and a saved setup's
  review link is dropped from the address. A status that fails or takes over 10 s counts as on. The browser suites that
  look at the tabbed page answer the status as available; without that the shared mock says terminals are off.
- The Activity case in `navigation.e2e.mjs` failed just after midnight; its page's clock is pinned to midday.
- **Left as it is:** on a phone, the foot of Save a setup grows with a refusal and can cover the chosen machine's row.
  Clearing it needs the row scrolled once the message is in, not CSS alone.

**Checked for the last task:** `check.sh`, `go vet ./...`, and on the final build the suites `usage`, `navigation`,
`supporting-nav`, `skill-buddy`, `setups`, `fleet-setup`, `lists`, `account-profile`, `chat-usage`, `empty-states`,
`loading-width`, `phone-zoom` and `phone-dialogs`. Lists, one list, Setups, Usage, Cline usage and Skill insights were
looked at 1440 px and 390 px, light and dark, against made-up answers, and each one's main control was reached by Tab.
No Go code changed, so the Go tests were not run. Not checked: a real controller, Safari, Firefox, a real phone or a
screen reader. Skill insights' receipt times are now written in the profile's order and zone, and its accent words use
`--accent-text` (6.4 to 1 on the dark card, was 2.7).

## After the review of the whole group

- A read that fails on Usage (the page's own, a grouping, the plans or a source) always has **Try again**
  (`usage/TryAgain.svelte`), inside a `role="alert"`. It stays until there is an answer and then hands the focus to the
  heading named by its `to`; use it for any new read on the page. Under **Where it went** it goes as soon as it is pressed:
  the waiting rows take its place, and the focus moves then.
- The page's totals sentence is a live region only for a read the person asked for, not for the minute's refresh, unless
  the last read failed: then the figures that refresh brings are told too, if they changed.
- Choosing another period clears a failure of the one before. The old figures are dimmed until the new ones are here.
- **Go changed now**: one check in the Ollama Cloud client (`internal/ollamacloud/client.go`). A read its caller left (the
  browser cancels one when the period changes) is no longer remembered as a failure for 30 s. A timeout, a broken
  connection and a refusal still are. That package's tests and the API's Ollama tests ran with `-race`.
- **See all usage** opens `/usage?view=plans`, from the plan panel and from Settings, Agents.
- A plan's reset is rounded to whole hours before it is split into days (`resetsIn` in `agentAccounts.ts`), wherever it is shown.
- A day without reports reads "no reports" on the chart, and the dates and zone stand on the page with nothing reported or read.
- **Left for later:** the OpenCode and Ollama Cloud rows give no age on a page left open; a Cline read over 15 s says "signal
  timed out"; two workspaces of one account name give two identical low cards; at 200% text on a phone Tokens and Share overlap.
