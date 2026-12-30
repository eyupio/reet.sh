## UNSTABLE-TESTS-1: Seven unstable tests are fixed or explained, and CI keeps enough to explain the rest (30 December 2026)

The list was checked against the log of every job that failed since 10 December. Some rows that said "once" had failed two
or three times. Each fix was made to fail on demand first, and somebody else then undid it, saw it fail and put it back.
[TERMINAL-FIRST-SIZE-1](TERMINAL-FIRST-SIZE-1.md) has `terminal-phone` (a fault in the page), `terminal-clipboard` and
`desks-phone`. The others:

- **`desks`, late saves.** The fixture puts every desk back at version 1, which no controller does, so a save still on its way
  from the page before was accepted over the fresh desk. That was "Reopen in ~/old", the long pane name, the `deploy` tab and
  the start-up command. The fixture now refuses a save for a desk nobody has read since the reset.
- **`desks`, the on-screen keyboard.** The step that failed was the one after it: `/desks` opened the last desk again, which
  rightly asks for the keyboard setting. The case now forgets the last desk, and waits for the list before it looks.
- **`TestDeskPaneRestoredAfterTmuxServerEnds`.** A tmux server asked to end leaves a child that holds its socket for a moment,
  and the next server met it and gave up. The test now kills it outright, as a reboot does. The service starts tmux again
  by itself, so reet was not affected.
- **`terminal-palette`, Enter straight after typing.** Not on the list: it failed once, on this pull request. A fault in the
  page. Enter pressed before the saved commands and sessions were read found nothing to open and was dropped, and the right
  row then appeared, chosen. It is now kept until they are read; typing on takes it back. The suite holds the read to show it.
- **`scripts/run-browser-suites.sh`** prints the last 200 browser calls of a failed suite, not 25.

**Fixed before this, now confirmed:** the stale reopen (#1316), the command bar's suggestions (#1403), the shell's sizes (#1404),
the continuing time limit (#1442), the figures of a delivery (#1445 and #1455), the MCP delivery decision (#1429) and, by its
log and dates only, `TestTerminalRolloutFlagAndSecureOriginFailClosed` (#1439).

**Not solved.** A pane that is still opening after 5 s: the pages were slow, not stuck, but what stalled them is not known. No
wait was lengthened. `navigation` and `terminal-compose` could not be made to fail and are in no CI log since 10 December, so
the owner had their rows removed on 30 December: add them back if either fails again. The rows about the browser itself
stalling (`home`, `phone-zoom`, `compact-work-items`, `start-agent`) were not looked at.

**Known, not changed.** Several steps of the `desks` panes suite wait 0.7 s and then read the last save, so a save answered 0.3 s
late or more fails them. None has failed in CI.
