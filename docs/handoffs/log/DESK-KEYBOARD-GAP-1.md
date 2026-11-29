## DESK-KEYBOARD-GAP-1: A desk on a phone no longer leaves a blank band above the on-screen keyboard (2026-11-29)

On a phone, typing in a desk pane left about 90 px of empty page between the pane's keys bar and the keyboard.

**Cause.** The terminal workspace already knew this case (see the usable height rule in `docs/terminal-workspace.md`):
one Android browser's visual viewport still subtracts a bottom toolbar it hides while typing, so a page fitted to the
visual viewport ends short of the keyboard. The workspace avoids it by asking the browser to resize the page for the
keyboard (`interactive-widget=resizes-content`) and trusting `innerHeight`. The desk screen fitted itself to the visual
viewport only and never asked, so it got the band.

**What changed** (web only)

- `web/src/lib/terminal/sizing.ts`: `resizeForKeyboard()` adds `interactive-widget=resizes-content` to the viewport meta
  and returns what restores it. The terminal workspace now calls it instead of its own copy of the same lines.
- `web/src/lib/desks/DeskScreen.svelte`: calls it while the desk is open. `typing` (the tab bar stays, the rest folds
  away, the pane gets the room) was only set when the screen had been fitted above an overlaying keyboard; it is now
  also set when the browser shrank the page itself (page at least 15% shorter than its tallest at that width, unzoomed).
- `web/tests/desks.e2e.mjs`: a 390 px phone whose page shrinks to 480 px while the visual viewport reports 60 px less.
  The desk and its panes end at 480 px, the site header and desk header are hidden, the meta is set on the desk and is
  back to the default on the Desks list.

**Checked.** `desks.e2e.mjs`, `desks-phone.e2e.mjs` and `terminal-phone.e2e.mjs` against a preview build (Chromium,
emulated phone, a stand-in visual viewport); `terminal-sizing.test.mjs`; `svelte-check`.

**Not checked.** A real phone. The reading that fits the 90 px band is the one `docs/terminal-workspace.md` records for
the workspace, which this fix reuses, but nothing here proves which browser reports what. Open a desk with the keyboard
up on the phone that showed it: the keys bar should sit on the keyboard. If a band remains, add `?viewport-debug=1`
to a terminal page (the readout is not on the desk screen) and compare `innerHeight` with `visualViewport.height`.
