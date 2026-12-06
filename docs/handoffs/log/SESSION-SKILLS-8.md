## SESSION-SKILLS-8: Suggested skills opens from a desk, and a session can say what it is working on (5 December 2026)

Why. The desk toolbar had Skills but no way to open Suggested skills, which only a pane's own toolbar offered, and a
terminal session has no draft for the suggestions to read, so they could only follow the session and its stage.

What changed.

- `TerminalActions` gains `canSuggest` (true for an agent's pane, not a shell) and `suggestSkills()`, which opens the
  pane's Suggested skills dialog. `DeskToolbar.svelte` shows a "Suggest" button after Skills (named "Suggested skills" for
  a screen reader, with the title "Suggested system and personal skills for this task"), off for a shell or no pane.
- The dialog has a text field, "What are you working on?" (200 characters at most), passed to the panel as
  `context.task`; the panel already asks again when the task changes. It takes its colours from the tokens and is 44 px
  on coarse pointers.
- The desk toolbar's label thresholds moved up (icons only below 1640 px, the longest labels hidden below 1910 px) so the
  extra button does not bring a scroll bar at 1600 px.

Checked. `desks`, `desks-phone` and `terminal-workspace` browser suites; `npm run check` in `web/`. The new desks test
fails before the change with no "Suggested skills" button, and the workspace test with no "What are you working on?" field.
