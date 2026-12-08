## DIALOG-KEYBOARD-GAP-1: a phone dialog no longer stops short of the keyboard when the browser resized the page for it (8 December 2026)

On a phone, a full-screen dialog (the Factory outcome dialog was where it was seen) could leave a blank band between its
bottom edge and the top of the keyboard.

**Cause.** `web/src/lib/dialogShell.ts` measured the keyboard two ways. When the browser shrinks only the visual viewport
(Safari, and Chrome on Android by default) that viewport is the visible page, so fitting the dialog to it is right. When
the browser resizes the page itself (`interactive-widget=resizes-content`, as the terminal asks for), `innerHeight` is
the visible page, but one Android browser's visual viewport still subtracts a bottom toolbar the page has already lost.
The shell treated that shorter visual viewport as a keyboard over an unchanged page and set `--shell-height` to it, so
the sheet ended early. `terminal/sizing.ts` (`ViewportTracker`) already guards the same case for the terminal.

**What changed** (web only)

- `web/src/lib/dialogShell.ts`: the dialog shell checks for a layout resize first (a touch screen at least 15% shorter
  than the tallest seen at that width) and, when it sees one, fits the dialog to `innerHeight` and `offsetTop` 0 instead
  of the visual viewport. A visual-only keyboard is measured as before.
- `web/tests/phone-dialogs.e2e.mjs`: the Start dialog's keyboard check gains a third simulation, `both`: the page is
  resized to 55% of its height and the visual viewport reports 80% of the resized page. The dialog must end at the
  resized page's edge. It failed at `0..371 of 0..464` before the fix.

**Checked.** `phone-dialogs.e2e.mjs` for Start, terminal workspace, the confirmation sheet and the session-actions sheet at
all six phone sizes; without the fix the new `both` case reports `not a full-screen sheet: 0..371 of 0..464`. All web
unit tests and `svelte-check` pass.

**Not checked.** A real iOS or Android keyboard. The simulation covers the reading the terminal already documents; open a
dialog with the keyboard up on the phone that showed the gap and confirm its bottom edge sits on the keyboard.
