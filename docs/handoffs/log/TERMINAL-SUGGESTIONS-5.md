## TERMINAL-SUGGESTIONS-5: A row of chips on a touch screen (13 December 2026)

Why. With suggestions finally opening on dev (TERMINAL-SUGGESTIONS-4), a phone with its keyboard open showed the list
over the prompt line, so the typed command could not be read. I could not reproduce the exact placement fault in an
emulator; the list was placed from the cursor's page coordinates, which a keyboard that resizes or pans the page can
leave stale. Rather than guess, a touch screen no longer uses coordinates at all.

What changed. `CommandSuggestions.svelte` has an `edge` mode: a row of chips (44 px, scrolls sideways, bold typed part)
positioned inside the terminal's own frame. `TerminalPane.svelte` puts it at the top when the cursor is in the lower
half of the screen, else the bottom (`suggestEdge`, set in `positionSuggestions`). No text trails the cursor on touch.
Desktop keeps the list and the text after the cursor. Tab, → and tapping a chip accept as before.

Tests. `terminal-suggestions.e2e.mjs` phone case: chips are 44 px, inside 390 px, never overlap the cursor, still apart
after the viewport shrinks to 500 px, no trailing text. `desks-phone.e2e.mjs` and `npm run check` pass.

Not checked. Not on a real phone with a keyboard. Not done: the floating list on a desktop is unchanged, so if the same
overlap shows there, the cause is the coordinates and the desktop list needs the same treatment.
