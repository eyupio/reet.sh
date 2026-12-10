## DESK-GAFFER-DRAFT-1: a line handed from the Desk command bar to Gaffer no longer overwrites that shell's draft (10 December 2026)

Why. Stage 1 of the Reet usability plan. After #1102 and #1103 the command bar handed a typed line to Gaffer as the
focused shell's draft (`drafts[session]`), but replaced any draft already there and cleared the bar at once. Reproduced
in `web/tests/desks.e2e.mjs` before the fix: draft "check staging logs" on reet (studio), a hand-off from platform logs
(lab) left it alone, then a hand-off of "restart the worker" back on reet replaced it with no question.

What changed.

- `GafferChatEntry` takes a fourth argument, `done(taken)`. `CommandBar.svelte` clears its line only when `taken` is
  true and the line is unchanged; on Cancel the line stays and the field gets the keyboard back.
- `GafferChatWidget.svelte`: a hand-off whose shell already has a different non-blank draft opens a `ConfirmDialog`
  ("Gaffer already has a draft for {shell} on {machine}") showing both texts, with Cancel (focused), Replace and
  Append (Append joins with a new line). Nothing changes, and the panel does not open, until one is chosen. The same
  text again is not a clash: the chat opens as it is. No draft: as before.
- The clash is bound to its session id. If the shell in scope changes before a choice (`gafferSessionContext` moves),
  nothing is applied anywhere, the bar is told `false`, and the dialog becomes "{shell} on {machine} is no longer in
  view" with the line shown and Copy line / Close, since the bar that held it may have been rebuilt.
- `GafferSessionContext.machine` (optional): the Desk sets it from the pane's host, so the dialog can name the machine.

Tests. `gafferDraftPart` in `web/tests/desks.e2e.mjs`: two machines and two shells; empty and no-clash hand-offs;
Cancel by click and Esc (both texts kept, focus back in the bar); the suggestion row by keyboard; Append, Replace and an
identical repeat with exact drafts; the other shell's draft untouched; the shell changing under the question; Enter
still runs in the shell; no hand-off sends a Gaffer or permission write or types into a shell; a 390 px touch phone with
44 px buttons and tap. Screenshots under `REET_UI_SCREENSHOTS`: `desk-gaffer-clash-{light,dark}.png` and
`desk-gaffer-clash-phone-{light,dark}.png`.

Not checked. Fixture APIs only; no live machines or physical handset (the phone is Chromium emulation, not an Android
IME). Copy line has no confirmation of its own. The line typed in the bar is still lost when the focus moves pane
(noted in #1103); only the clash dialog keeps it.

Next. Stage 2 of the plan: Home resume and one attention record (`Home.svelte`, `home/whatWaits.ts`,
`home/deskSessions.ts`, `home-waiting.e2e.mjs`).
