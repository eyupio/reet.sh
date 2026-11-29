## LAUNCHER-ROWS-1: The Ask Gaffer button no longer rests on a machine row's buttons (2026-11-29)

Left over from UI-AUDIT-FIXES-1, which tried marking the Machines rows for the button to avoid and took it out again
because the button then landed on another card's menu button.

**The cause.** `keepLauncherClear` (`web/src/lib/floatingLauncher.ts`) keeps the button off the controls inside a region
marked `data-floating-clearance="avoid"`. It listed those controls with a selector that had no `summary`, and without
asking whether each was on screen. A machine row's "More options" is a `<details>`: its summary was not counted, and
its closed menu's three items still report a box just under the row. So the button was pushed up above the items it
could not see, onto the menu's own button.

**What changed**

- `floatingLauncher.ts`: a control counts only when `checkVisibility()` says it is shown, and `summary` is a control.
  The measure also runs when `main` changes height, since rows move when content above them loads, which is neither a
  mutation it watched nor a resize of the rows.
- `web/src/lib/MachineFleet.svelte`, `web/src/lib/Backups.svelte`: the row of buttons on a machine card and on a backup
  copy is marked `avoid`.
- `web/tests/launcher-rows.e2e.mjs` (new, listed in `web/tests/ci-gaffer-settings.txt`): twelve machines, scrolled every
  97 px, at 1440 px light and 390 px dark; the button must rest on no button, link or summary of a row.

**Checked**

- The new suite fails on the code before this change and passes after it.
- Looked at, built: Machines at 1440 px and 390 px at several scroll positions. The button rests over the empty end of
  a line of text.
- `gaffer-widget-ux`, `factory-pieces`, `chat-controls`, `home`, `admin-backups`, `gaffer-factory`, `add-machine`,
  `first-machine`.

**Not done.** The button still covers the end of a line of text where a card has no free gap, which is what its own
rules choose over covering a control. Full-width disclosures on a card ("Agents on this machine", the health line) can
have their empty right end under it; they are not marked, because marking every row of every card leaves it nowhere
to rest. The Backups copy rows were marked but not looked at with a long list.
