## PAGES-3: Setups rearranged, and which machines match each one (23 December 2026)

**Why:** Setups showed two different things under one name, and said how machines stood in one sentence without saying
when. The [design](../../superpowers/specs/2026-12-23-lists-setups-skills-usage-design.md) has the layout; this is the
Setups part of the [plan](../../superpowers/plans/2026-12-23-lists-setups-skills-usage.md). Lists is in
[PAGES-1](PAGES-1.md).

**Built:**

- Renaming a saved setup (`PATCH /api/v2/setup/saved/{id}` with a name). It keeps its place in the list.
- The page has three tabs, each with its count: Saved setups, Recent copies, From the command line. The open tab is in the
  address. Without accounts, and for a viewer, the page is the command line's setups alone.
- Each saved setup names its machines with how each stood, and when they were compared. The ⋯ menu has what is inside,
  Rename, Offer to new machines and Delete.
- A line above the tabs, on every tab, names the new machines that have not had the setup new machines are offered. Its
  Review opens with all of them ticked. Each also keeps its place, with a Review of its own, on the setup's row.
- The command line's setups are a table. One opens at full width at `?tab=command-line&profile=NAME`, with everything the
  old detail had.
- `SetupProfiles.svelte` keeps the reads, the dialogs and the messages; `lib/setups/` has a component for each tab.
- **Save a setup** (`lib/setups/SaveSetup.svelte`), in the header and on the empty Saved setups tab: Machine, What to
  keep, Name. It reads with `targets: [that machine]`, reads again with `items` only when files were unticked, and the
  page compares the new setup once the dialog closes.
- The page's Compare sends `compare: true` to `POST /api/v2/setup/fleet/source`. It holds no read, so it cannot expire
  the review a person has open.

**What keeps "matches" honest:**

- The server dates a comparison from before it read the setup, so one that a save overtook is older than the setup.
- An answer dated later than now, after a server clock stepped back, gives way to a new one.
- A machine keeps its newest answer: a comparison that began earlier and answers later is let go.
- When a copy or an undo may have changed a machine, the server turns every remembered answer of that person's saved
  setups for it into `left_out` with the code `files_changed`, in the transaction that records the outcome
  (`setupMachinesChangedTx` in `internal/store`). So the page, another tab and MCP all say it was not checked. A failure
  counts unless the driver never sent the copy (`content_expired`, `apply_unsupported`), so a machine that refused a copy
  is not checked either. A machine without an answer keeps having none, and stays new.
- Saving over a setup keeps a row for every machine it remembered, `left_out` with the code `saved_over` and no date,
  so none of them is called new. The save's own review replaces the rows it answers.
- A comparison left part way is not remembered on the page's route, the browser's tool route or Gaffer's; over `/mcp` it
  runs to its end and its answers are kept.
- The page shows a machine as not checked when its comparison is older than the setup's `updatedAt`, and "compared" gives
  the oldest answer shown, as reviewing one machine renews only that machine's. A copy is dated too, and is not counted.
- The page compares the setup a copy was made from again. If another setup is being compared then, it waits its turn.
- Each list drops an answer that a later read has overtaken, and a failed read keeps what was showing.

**Known limits:** nothing compares by itself, so a machine changed by hand still says "matches" with the older time until
someone compares. Recent copies and the "in progress" line are read when the page opens and when the copy dialog closes,
not on a timer, so a copy that outlives its dialog is compared only after another look at it. An undo made from Recent
copies does not compare again, as a copy does not record which saved setup it came from; the machine says "not checked"
until someone does. Saving a setup dates its machines from the save, though its review can be up to 15 minutes older: an
undo or a retried copy from another tab in between is not seen. Nor is a copy that ends while a machine is being compared
with a setup for the first time: there is no answer yet for the copy to take away.

**Checked:** `npm run check`; the browser suites `setups`, `fleet-setup`, `add-machine`, `empty-states`, `supporting-nav`,
`more-menu`, `navigation`, `phone-zoom` and `phone-dialogs`; the Go tests of `internal/store` and `internal/api`. The page
was looked at at 1440 px and 390 px, light and dark, with long names, empty, failing, for a viewer and without accounts.

**Not checked:** the other browser suites, Safari, Firefox, a real phone or a screen reader, and a real copy between
machines: the browser suites answer the API from fixtures. In the full run of `internal/api`,
`TestABrowserStartInAKeptVMWakesItFirst` failed once and then passed six times on its own; it tests sessions, not setups.
