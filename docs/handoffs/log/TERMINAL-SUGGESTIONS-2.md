## TERMINAL-SUGGESTIONS-2: Suggestions in a shell pane read as part of the line (13 December 2026)

Why. TERMINAL-SUGGESTIONS-1 drew a list under the cursor with a source label on every row. On a tablet or phone the
on-screen keyboard is under the prompt, the labels made the list wide, and nothing on the line itself said what Tab
would take. The list also never opened after a typed space (`cd `), the most common place to want it.

What changed. Sessions and Desk panes share `TerminalPane`, so both get it. Agent panes are unchanged.

- `terminal/CommandSuggestions.svelte`: the rest of the first (or highlighted) command is drawn after the cursor in
  the terminal's own font, in the palette's `brightBlack`, one box per character so it stays on the cell grid. Rows
  show what was typed in bold and the rest muted, with a hairline between rows and no bar on the highlighted row.
  The source of a row is still in its accessible name, not on screen.
- `terminal/TerminalPane.svelte` (`positionSuggestions`): the list goes above the prompt line while it fits inside
  the terminal screen, otherwise below, and its text starts in the column where the typed command starts. Its width
  is what is left of the window from there. Right arrow accepts as Tab does (the cursor is always at the end of the
  line when the list is open), and so do the Tab and → keys of the touch key row.
- `terminal/suggest.ts` (`echoMatches`): the cursor's row is read up to the cursor instead of trimmed, so a typed
  trailing space matches. Only blank cells may follow the cursor, as before.

Tests. `suggest.test.mjs` covers the trailing space on a padded row. `terminal-suggestions.e2e.mjs` checks the bold
part, the text after the cursor (and that it follows the highlighted row), the list above the line with its text
ending at the cursor, Right arrow, and the same placement at 390 px. `npm run check`, `terminal-workspace.e2e.mjs`
and `desks.e2e.mjs` pass. Looked at in light and dark, 390 px and desktop, bar and block cursor.

Not checked. No physical phone or tablet with its own keyboard. A block cursor covers the first character after it
while it is lit. Wide characters (CJK) in a command sit one cell each in the text after the cursor, so they drift.
The pane toolbar's locked-modifier key has a one-sided inset bar that the design check flags; it was there before.
