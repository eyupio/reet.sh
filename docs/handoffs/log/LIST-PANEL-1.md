## LIST-PANEL-1: Machines and Skills are each a list with a panel beside it, remembered views, bulk actions and keys (23 December 2026)

The two pages a person opens most to look after their setup were tall and forgot everything. With five machines and 24
skills, Machines was 4,484 px tall at 1440 px wide and is now about 1,700; on a phone it was 6,080 and is now about
2,000. The owner chose the layout and the options from previews; the design is in
`docs/superpowers/specs/2026-12-23-machines-skills-list-panel-design.md`. No server, API or database change.

What changed.

- `SplitDetail.svelte`: the open row's detail. From 1200 px it is a sticky panel beside the list; below that it is under
  its row. It is one copy of the markup, right after its row in the page, at every width.
- Machines (`MachineFleet.svelte`, `MachineDetail.svelte`): a row is the name, what its skills are doing, processor,
  memory and disk, and buttons for a terminal and an agent. The detail is three tabs: Overview, Skills (the old "Review
  skills on this machine" fold) and Agents (the old "Agents on this machine" fold). An update that waits, runs or failed
  is on Overview; "Up to date" is on Agents. Refresh status and Import a machine skill are in the header's More menu.
- Skills (`SkillsPage.svelte`, `SkillRow.svelte`): the add form moved beside the heading and the "New on a machine"
  banner is one line, so the list starts about 200 px higher. Core skills sits below the list. New: grouping by tag, list
  or where from; filters for where a skill stands and where it came from; filters in use named under the toolbar.
- `listView.ts`: a view is read from the address, else this browser, else the first-visit view, and written to both.
  Search and the Skills tab are in the address only: coming back to a page hiding things over last week's search would
  look like a fault.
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
- A row's name button covers its line, so the whole line opens it. On a touch screen the button itself is 44 px tall.

Not done: labels and notes on machines (the owner did not want them), saved named views, resizing the panel, choosing
columns, and dragging to reorder.
