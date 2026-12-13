## TERMINAL-SUGGESTIONS-4: Suggestions under tmux (13 December 2026)

Why. After TERMINAL-SUGGESTIONS-3 a Desk pane on dev still showed nothing for `docker `. Every real session is a tmux
client, and a real `tmux attach` with `TERM=xterm-256color` begins with `ESC[?1049h` (checked here with a pty), so the
browser terminal is always on xterm's alternate buffer. `TerminalPane` and `echoMatches` both returned nothing unless
the buffer was `normal`, so suggestions never opened in a real session. The e2e fixture sent plain text and never saw it.

What changed. `terminal/suggest.ts` (`echoMatches`) and `TerminalPane.svelte` no longer require the ordinary buffer.
The line must still be echoed at the cursor, so a password prompt or a program that hides input still gets nothing.

Tests. `suggest.test.mjs`: a shell on the alternate buffer matches, a screen that does not echo the line does not.
`terminal-suggestions.e2e.mjs` now starts its fake shell with `ESC[?1049h`; it fails on the old code and passes now.
`npm run check` passes.

Not checked. Not on the real dev session. Known limit: tmux hides a full-screen program from the browser, so an editor
in insert mode that echoes the same line at the cursor can also show suggestions (marked `shortcut:` in `suggest.ts`).
