## UI-AUDIT-FIXES-2: the twelve findings of the web client audit are fixed (29 December 2026)

One commit per finding, so each can be read or reverted alone.

- **Focus.** Every rule for a focused element that drew its ring in `--accent` (2.7:1 on a dark card) uses `--focus`. Three
  menus that only tinted the focused item now show the ring too. `theme.test.mjs` fails a focus outline in the plain accent.
- **Contrast.** The skill suggestion card's links and the "needs you" state take `--accent-text`. Earlier evidence, a disabled
  account and a switched-off pathway no longer fade their text: their dashed line, badge or switch says it.
- **Dialogs.** Every backdrop and large dialog shadow uses `--scrim`. Mixed from `--ink`, they glowed in the dark theme.
- **Gaffer's chat** is a chunk of its own, fetched by `gafferChat` in `App.svelte` when a person who can use it is signed in.
  The room its launcher takes is kept from the start. A failed fetch says so in a toast and nothing else breaks.
  `gafferChatEntry` is empty until it arrives, so the **Ask Gaffer** buttons appear a moment after the page does.
- **Targets.** A stage's dot is 24 px to press, and the touch controls the audit measured below 44 px are 44 px.
- **Structure and names.** An open session's title is an `h1`. Button names begin with or hold their visible words; several
  browser suites looked for the old names and were changed with them.
- **The rest.** `LatestCodeChoice` read `--surface`, which nothing sets (a test now catches that); `applyTheme` and the boot
  script switch the `theme-color` tags by their `media`; bare `small` has a 14 px floor in `app.css`; option labels
  use a colon instead of an em dash.

Left as they are: names of whole cards and filter chips ("Needs you, 0"), which hold their visible words with commas between
them, and the stripe down one side of some notices.
