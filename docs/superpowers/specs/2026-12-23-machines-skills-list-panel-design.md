# Machines and Skills: a list with a side panel

Status: agreed with the owner on 23 December 2026 (layout and options chosen from previews), then built.

## Why

The two pages a person opens most to look after their setup were the hardest to read. Measured on the build before this
change, with five machines and 24 skills:

- Machines was 4,484 px tall at 1440 px wide, and 6,080 px on a phone. Every machine drew its health, filesystems, VMs,
  skills and agents in full, and said several facts two or three times.
- Skills put about 560 px of header, form, banner and disclosure above the first skill on a 900 px screen.
- Nothing chosen on either page (sort, filter) was there on return. Machines could not be sorted at all, and its status
  filter appeared only above six machines. Several machines could not be changed together.

Success is: every machine on one screen, one press from a row to everything about it, and a page that is as the person
left it.

## What the owner decided

- **Layout:** one compact row per machine or skill, with the detail in a panel beside the list. On a phone or tablet the
  detail opens under its row.
- **Views that remember:** sort, grouping (Skills), filters and row size are there on return, and the address carries them
  so a view can be shared.
- **Act on several:** machines can be updated, paused, resumed or set to update themselves together; skills can also be
  added to a list together.
- **Keyboard:** `/` searches, up and down move through the list, Enter opens, Escape closes.
- **Not wanted:** labels and notes on machines. So nothing here changes the server, the API or the database.

## Approaches

1. **The detail stays in its row in the page, and a wide screen places it beside the list** (picked). One copy of the
   markup serves every width. Tab order, screen readers and the browser suites find the detail where the row is. The cost
   is that the list's container has to reserve the panel's room and height.
2. **A separate panel component beside the list.** Simpler CSS, but the narrow layout needs a second copy of the detail
   under the row, and focus has to be carried between two places.
3. **A page per machine and per skill.** Most room, but it loses the list, which is what a person compares against.

## The parts

- `SplitDetail.svelte`: the open row's detail. From 1200 px it is a sticky panel, 400 to 520 px wide, that scrolls by
  itself; below that it is in the flow under the row. Its nearest `.split` ancestor makes the room.
- `listView.ts`: reads a view from the address, else from this browser, else the first-visit view; writes it to both. The
  search text and the Skills tab go in the address only: coming back to a page that is hiding things because of last
  week's search would look like a fault.
- `listKeys.ts`: the keyboard rules, shared by both pages.
- `ToolMenu.svelte`: the toolbar's drop-down (Filters, View, More). `BulkBar.svelte`: the bar that acts on what is ticked,
  taken out of the Skills one.

## My calls

- `/` already goes to Jump in the top bar. On these two pages it goes to the page's own search instead; everywhere else it
  is still Jump.
- On a wide screen Machines opens the machine that most needs a look, so the panel is never an empty space. Closing it
  gives the list the full width, and that is remembered. Skills starts closed.
- "Needs a look first" now puts machines that need a look above those that are working. A machine whose disk is low or
  nearly full counts as needing a look.
- A row's quick buttons (Open terminal, Start an agent) step aside when the machine is open, because the panel has them
  with their names. There is one set per machine at a time.
- Bulk changes to machines go one at a time through the calls that exist, and the result is said once: what was done, and
  which machines refused and why. Locked and unenrolled machines are left out and counted.
- Grouping skills by tag or list shows a skill in each of its groups.

## Not in scope

Drag to reorder, saved named views, column choice, resizing the panel, and anything that needs the server.
