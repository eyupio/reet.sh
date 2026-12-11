## PHONE-TERMINAL-CORRECTION-1: a phone's correction replaces the terminal word (11 December 2026)

A phone keyboard swaps a word (autocorrect, a tapped suggestion, or a composition update) by editing xterm's hidden
textarea. xterm 6.0.0 forwards only the newly composed substring, and its input handler does not know
`insertReplacementText` or a multi-character `deleteContentBackward`, so the shell received the old word plus the new
one, or a fragment.

What changed.

- `web/src/lib/terminal/inputReplacement.ts` adds `replacementFor(before, after)`, which compares by code point and
  returns the backspaces for the changed suffix plus the new text, and `terminalReplacement`, which listens for
  `beforeinput`, `input` and composition events on the helper textarea. It handles a replacement and leaves ordinary
  typing and a single Backspace to xterm.
- `TerminalPane.svelte` attaches the bridge after `term.open` and sends its bytes through the same `connection.text`
  and `report` path as `term.onData`, so a Desk's Type in all panes gets the same correction. The listeners are removed
  with the terminal.
- `docs/terminal-workspace.md` no longer says autocorrect and suggestions do nothing in the terminal.

Why. A correction must leave one corrected word in the shell, not the old and the new, and it must behave the same in
every terminal pane.

Tests: `web/src/lib/terminal/inputReplacement.test.mjs` covers a composition replacing a word, typing a word and then
correcting it, an appended composition, `insertReplacementText`, a word `deleteContentBackward`, one Backspace, normal
typing, an unchanged value and an emoji.

Not checked. No real iOS or Android keyboard was run here. The composition path assumes the final `input` event follows
`compositionend` before xterm's deferred send, which is how Chromium orders it; the tests use that order.
