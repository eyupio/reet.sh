## TERMINAL-FIRST-SIZE-1: A terminal is sized from the settled layout, and two more unstable suites are explained (30 December 2026)

- **`terminal-phone`, a 53 by 32 frame after the first attach.** A fault in the page. The workspace drew itself at a guessed
  height, 4 px too tall on a phone, measured the real one a frame later, and the terminal refitted a frame or two after
  that. A session list that answered inside those frames got an attach ticket for the taller grid, and a resize followed.
  The workspace now measures as it is drawn, and the terminal fits itself as it asks for the ticket. It shows only where
  the 4 px cross a row: at 844 px high in the old layout, at 840 px in today's.
- **`terminal-clipboard`, the marker after 1.4 MB of OSC 52.** The test's fault. It sent a 16 KiB frame every 5 ms or so
  whatever the page did; a slow page had more than 256 KiB waiting, and the pane reconnected as it is meant to, which
  dropped the rest and the marker. Each frame now waits for the redraw after the one before.
- **`desks-phone`, the sideways drag.** Already fixed by #1345. The old header wrapped to a second line while it said
  "Saving…" and moved the tab bar 31 px, so a save that ended between the test's reading and its touch put the finger below
  the tabs. The tab bar no longer moves. Nothing was changed for it here.

**Checked.** Each failure was made to happen on demand first: late animation frames, a page slowed 8 times, and a save held
until the tab had been read (on the build before #1345). `terminal-phone` has a new case with late frames, which fails on
the old page. **Not changed:** a slow browser still reconnects when a program prints more than 256 KiB faster than it can draw.
