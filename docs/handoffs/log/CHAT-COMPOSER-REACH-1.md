## CHAT-COMPOSER-REACH-1: the whole chat composer is reachable on a short phone (8 December 2026)

Why. A phone screenshot showed a Gaffer chat out of super focus with the composer cut off at the bottom: the message
field and its Stop and Queue buttons were visible, then Prompts, and then the Effort and Model row was gone, with no way
to scroll to it. Two causes compounded. An empty `textarea` with `field-sizing: content` sized itself to its wrapped
placeholder, so "Queue a message to steer the next turn…" in the narrow space beside Stop and Queue made the field five
rows tall. And when the browser's own chrome or the keyboard left the pane shorter than the session, the chat pane
(`overflow: hidden`) had no way to reach the composer's toolbar: the composer shrank and clipped its own footer.

What changed (`web/src/lib/terminal/ChatPane.svelte`).

- `.composer-input::placeholder { white-space: nowrap }`: an empty field stays one row. `field-sizing: content` no
  longer counts the placeholder's wrapped lines, and its height no longer grows from copy. Typed text still sizes the
  field to its lines as before.
- A phone-width rule (the same query as `PHONE_SCREEN`): the pane scrolls its status, notices and conversation as one and
  the composer is pinned with `position: sticky; bottom: 0`. The log keeps its own scroll and a `min-height: 8rem` so a
  short pane still shows messages. Nothing at the bottom is out of reach, and outside a phone the desktop layout is
  untouched.

Checked.

- `terminal-focus.e2e.mjs` (`chat typing`): a new check at 390 × 560, out of focus, requires the composer toolbar's foot
  at or above the viewport and the composer's content not to overflow its box. It failed on the old build (the toolbar
  sat below the fold) and passes.
- `chat`, `sessions-phone`, and the `terminal-focus` sections `phone focus`, `chat typing`, `chat queue`, `chat
  dictation`, `notch` and `overlays and insets` pass against a built UI. `calm-session` and `factory-decision` pass.
- `web` unit tests and `svelte-check` pass (147 test files, 0 errors, 0 warnings).

Not checked.

- A real phone browser that overlays its toolbar without shrinking the visual viewport: the pane is measured from the
  visual viewport, so the fix relies on the browser reporting the smaller height.
- The inline prompt menu (the `\` trigger) inside the now scrollable pane on a very short screen; the Prompts, Skills,
  Effort and Model controls themselves open as dialogs and are unaffected.
- `terminal-focus.e2e.mjs`'s `sessions tab` section, which fails on this checkout before the change (its fixture's three
  running rows no longer match the expected text) and is unrelated to the composer.
