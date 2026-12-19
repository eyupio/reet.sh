## OUTCOME-FORM-LAYOUT-1: New Factory outcome's first step leads with the choice and the outcome, and says why it cannot start (19 December 2026)

Why. The first step of New Factory outcome put four layers above the box the person came to fill: a "Gaffer plan ·
You approve the plan before it starts" line that repeated the choice below it, the three ways to start, a paragraph
about the way chosen, and "Start from a template" on a row of its own. At 390 px the three ways squeezed into three
columns of five-line labels, because `.choice{display:inline-flex}` came after `.route{display:grid}` and won. Why
"Ask Gaffer for a plan" was disabled was said above the sticky foot, so it scrolled out of view.

What changed (`web/src/lib/GafferOutcome.svelte`).

- The mode line shows on the pipeline and confirm steps only; on the first step the choice says the same.
- The three ways are cards, each with one line under its name (`ROUTES`), stacked under 640 px. The line is outside
  the `<label>` and joined by `aria-describedby`, so each radio's accessible name is unchanged; a `::after` on the
  label makes the whole card the target, and the radio sits above it so it is still clickable itself.
- Gaffer's paragraph is gone (its card says it); the agent and MCP paragraphs are reworded, same facts.
  "Start from a template" sits at the right of the Outcome label (`box(..., templates)`).
- The image attachment sits under the box in one group; in `ImageAttachment.svelte` its hint is beside the button
  when there is room (also in Gaffer's goal form).
- Who plans with which model, and what is still needed, moved into the sticky foot with the buttons (`.foot`).
- `where()`: Sessions comes straight after Project (and Machine), via `sessionsField()`, so DOM and tab order match
  the rows. Where the form is 640 px or wider (a container query, so the narrow template side panel keeps two
  columns), it is Project | Sessions, then Agent | Model | Effort; with a GitHub repository, Project | Machine |
  Sessions. The work-order way (`where('rest')`) keeps Sessions after Effort.
- With no saved crew (or a failed read) "Your Gaffer settings" is a hint line, not a boxed card; a saved crew keeps
  its card.
- `:global(dialog):has(.outcome){overflow:clip}`. The frame is meant never to scroll, but `overflow:hidden` still lets a
  scroll into view move it: at 390 px the stacked cards put "Start from a template" low enough that clicking it
  scrolled the frame 34 px and pushed the title out of view (`factory-templates.e2e.mjs` `titleInView`). Clip on
  every dialog in `WorkspaceDialog` broke `phone-dialogs.e2e.mjs` at 320 px (the terminal dialog's 2 px sideways focus
  scroll panned the screen instead), so it is this dialog's frame only.

Tests. Every browser suite against a preview build. Failing on main too, at the same place: `desks`,
`loading-workspace`, `terminal-focus`. `work-order.e2e.mjs` checks Sessions, not Agent, beside Project.

Two unstable suites fixed, and their lines taken out of `docs/handoffs/flaky-tests.md`.

- `home-waiting` (Gaffer button covering a waiting item). The button moves on the scroll event
  (`floatingLauncher.ts`), and under load that event can arrive after `settled()` has seen two still frames, so the
  test measured the button where it was before the scroll (clearance 556 px, not 40). `scrolled()` waits for the
  scroll's own event when the page moved. Old test: 3 of 6 failed run six at once; new: 16 of 16 passed run eight at once.
- `gaffer-offline-live`, `offline (native)` (chat stayed "General chat"). Straight after a controller restart the
  session is listed only once its machine has connected again, but the native floating launcher can be pressed at
  once, so the chat opened with no session in scope. `session()` now waits for the session's heading first (the
  docker run's phone entry only appears once the session has loaded, which is why only native failed).

Not checked. Safari and Firefox were not run; `overflow:clip` needs Safari 16 or later (older ones keep `hidden`).
