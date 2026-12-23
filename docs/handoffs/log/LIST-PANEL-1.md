## LIST-PANEL-1: Machines and Skills are each a list with a panel beside it, remembered views, bulk actions and keys (23 December 2026)

The two pages a person opens most to look after their setup were tall and forgot everything. With five machines and 24
skills, Machines was 4,484 px tall at 1440 px wide and is now 1,789; on a phone it was 6,080 and is now 1,831. The owner
chose the layout and the options from previews; the design is in
`docs/superpowers/specs/2026-12-23-machines-skills-list-panel-design.md`. No server, API or database change.

What changed.

- `SplitDetail.svelte`: the open row's detail. From 1200 px it is a sticky panel beside the list; below that it is under
  its row. It is one copy of the markup, right after its row in the page, at every width.
- Machines (`MachineFleet.svelte`, `MachineDetail.svelte`): a row is the name, what its skills are doing, processor,
  memory and disk, and buttons for a terminal and an agent. The detail is three tabs: Overview, Skills (the old "Review
  skills on this machine" fold) and Agents (the old "Agents on this machine" fold). An update that waits, runs or failed
  is on Overview; "Up to date" is on Agents. Refresh status and Import a machine skill are in the header's More menu.
- Skills (`SkillsPage.svelte`, `SkillRow.svelte`): the add form moved beside the heading and the "New on a machine"
  banner is one line, so the first skill is at 379 px instead of 620 at 1440 px wide, and at 609 instead of 746 on a
  phone. Core skills sits below the list. New: grouping by tag, list or where from; filters for where a skill stands and
  where it came from; filters in use named under the toolbar.
- `listView.ts`: a view is read from the address, else this browser, else the first-visit view, and written to both.
  Search and the Skills tab are in the address only: coming back to a page hiding things over last week's search would
  look like a fault. A view that somebody else's address brought is not kept until the person changes something.
- `listKeys.ts`: `/`, up, down, Enter and Escape on both lists. `ToolMenu.svelte`, `ToolChoice.svelte` and `BulkBar.svelte`
  are shared by both pages.
- Several at once: machines take Update reet (after asking), Pause or Resume sync and Turn on automatic updates; skills
  take Add to list, through `POST /api/v2/lists/{id}/skills/bulk`, which was there without a button. What was refused is
  named with its reason.

Decided here, worth knowing.

- `/` on these two pages goes to the page's own search, not to Jump. Everywhere else it is still Jump.
- On a wide screen Machines opens the machine that most needs a look, and a machine that is only offline comes after one
  with something wrong on it. Pressing the open row leaves it open there; Escape or its ✕ closes it, and that is kept.
- Bulk changes to machines go one at a time through the calls that exist. A fleet of hundreds would want one call.
- On a phone or tablet a machine row keeps its buttons on its first line, so the floating launcher has a gap between rows to
  rest in. With them on two lines it climbed over the filters (`list-panel.e2e.mjs` checks this at 390 and 320 px).
- A window made wider or narrower while Start an agent is open moves its button between the row and the panel, so focus
  goes back to the one the machine has now (`startClosed` in `MachineFleet.svelte`).
- A row's name button covers its line, so the whole line opens it. On a touch screen the button itself is 44 px tall.

Not done: labels and notes on machines (the owner did not want them), saved named views, resizing the panel, choosing
columns, and dragging to reorder.

Checked: the unit tests (1,752 pass), `svelte-check` (no errors or warnings), the build, the design detector (its one
finding, an older bar down the side of a note in the opened skill, is now a full border), and screenshots at 1440, 1240,
820 and 390 px, light and dark, with the panel open, the menus open and rows ticked. The 42 browser suites that open
either page passed before the change and pass after it, with their steps moved to where things now are. New:
`web/tests/list-panel.e2e.mjs` (the panel at four widths, remembered views and shared addresses, several at once, the
keyboard) and `web/src/lib/listView.test.mjs`. Not checked: a real touch device, a screen reader, a fleet of more than
12 machines, and the Go suite, which no Go change here touches (CI runs it).
