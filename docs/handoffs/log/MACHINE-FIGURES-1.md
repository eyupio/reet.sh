## MACHINE-FIGURES-1: Show disk and microVM use wherever a machine shows its load (27 December 2026)

The Machines list and Start showed CPU, memory, disk and microVMs; the other places left some out. They now show all four:

- Home's machine rows and cards (`FleetStrip.svelte`). A calm disk was hidden in the rows; it is always drawn now, as the
  per cent used, with the space left in its title and in the card's accessible name.
- The machine list in the side panel of Sessions and desks (`MachineList.svelte`), which had only CPU. The figures stand on
  their own lines under the name and are now the button's description. `MachineRow.cpu` became `resources`.
- The status bar of a session and a desk, the session hover card, and the health strip on a machine's page and in a
  session's diagnostics gained microVMs. The hover card's disk is the per cent used, not the space left. In the status bar
  the folder now shrinks before the machine's name.

The microVM count is `vmUse` everywhere: nothing is drawn for a machine that cannot host VMs, whose reet does not send a
count, or that is not connected. All places taken reads as high, never critical. No server change.

**Checked:** the web unit tests, `svelte-check`, and the browser suites for Home, Sessions, desks, the machine list, Start and
the terminal workspace; screenshots of Home at 390 px, desktop and dark, Sessions in both themes, the hover card and a
machine's page, all with fixtures.

**Not done:** not seen against a real machine.
