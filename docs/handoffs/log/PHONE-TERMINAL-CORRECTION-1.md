## PHONE-TERMINAL-CORRECTION-1: a phone's correction replaces the terminal word (11 December 2026)

A phone keyboard swaps a word (autocorrect, a tapped suggestion, or a composition update) by editing xterm's hidden
textarea. xterm 6.0.0 forwards only the newly composed substring, and its input handler does not know
`insertReplacementText` or a multi-character `deleteContentBackward`, so the shell received the old word plus the new
one, or a fragment.

What changed.

- `web/src/lib/terminal/inputReplacement.ts` adds `replacementFor(before, after)`, which compares by code point and
  returns the backspaces for the changed suffix plus the new text, and `terminalReplacement`, which listens for
  `beforeinput`, `input`, `keydown` and composition events on the helper textarea. It handles a replacement and leaves
  ordinary typing and a single Backspace to xterm. A 229 keydown is remembered so a word deletion sends one DEL fewer,
  because xterm sends one itself. The composition-end fallback is registered in the bubble phase, after xterm's own
  handler queues its deferred send of the new word's tail.
- `TerminalPane.svelte` attaches the bridge after `term.open` and sends its bytes through the same `connection.text`
  and `report` path as `term.onData`, so a Desk's Type in all panes gets the same correction. The listeners are removed
  with the terminal.
- `docs/terminal-workspace.md` no longer says autocorrect and suggestions do nothing in the terminal.

Why. A correction must leave one corrected word in the shell, not the old and the new, and it must behave the same in
every terminal pane.

Tests: `web/src/lib/terminal/inputReplacement.test.mjs` covers a composition replacing a word, a length-changing
composition, a composition ending with and without a final `input`, typing a word and then correcting it, an appended
composition, `insertReplacementText`, a word `deleteContentBackward` with and without a 229 keydown, one Backspace,
normal typing, an unchanged value and an emoji. The combined result in each case is the corrected word once.

Not checked. No real iOS or Android keyboard was run here. The event order is modelled on xterm 6.0.0: the final `input`
follows `compositionend`, and xterm's deferred composition send runs before the bridge's fallback.
