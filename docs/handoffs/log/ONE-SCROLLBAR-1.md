## ONE-SCROLLBAR-1: one scrollbar in the machine dialogs (27 December 2026)

The owner saw two scrollbars side by side in **Machine settings**. The dialog's limit on its height includes its border,
and the part inside took the same limit, so it was 2 px taller than the room it had: both scrolled. **Machine commands**,
**Software** and **Copy a setup to other machines**, with its confirmations, were written the same way.

Now the dialog alone scrolls, as it already did on a phone. Nothing else about the dialogs changes.

Tests. `scrollingParts` in `web/tests/helpers/workspace.mjs` counts the parts of a dialog that scroll. `machines-fleet`,
`fleet-software` and `fleet-setup` expect 1 in the four dialogs; each finds 2 on the old page. `phone-dialogs` passes for
machine settings, machine commands and the confirmation, upright and sideways.

Also here, from the review of #1396: ending a chat that was still waiting to be reopened, and asking again because the
reply was lost, answers that it has ended instead of refusing. `TestAChatEndedWhileWaitingToBeReopenedIsNotStarted`
asks twice.
