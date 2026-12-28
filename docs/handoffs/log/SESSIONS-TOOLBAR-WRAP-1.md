## SESSIONS-TOOLBAR-WRAP-1: the workspace toolbar wraps on a phone instead of clipping its right-hand controls (26 December 2026)

Why. On a phone at 320–412 px the Sessions toolbar's back arrow, panel toggle, heading, plan meters,
Help and New session exceeded one row. The workspace clips overflow, so the right-hand controls,
including New session, were cut off with no way to scroll to them.

What changed.

- `web/src/lib/terminal/TerminalWorkspace.svelte`: under 650 px the workspace toolbar allows wrapping
  (`height:auto; min-height:44px; flex-wrap:wrap`) and its actions wrap right-aligned. At 320 px the
  actions fit on their own row, so every control stays inside the screen.
- `web/tests/sessions-phone.e2e.mjs`: the phone matrix now checks every visible toolbar link and
  button lies inside the viewport on the Sessions list and the session screen.

Tests. `npm run check` in `web/` (176 test files and svelte-check) passed. `web/tests/sessions-phone.e2e.mjs`
passed against the built UI with Chromium, including the new toolbar-bounds check at 412, 360, 320 and
844 × 390 px.

Not checked. A physical phone. On narrow phones the toolbar now takes two rows instead of one (about
44 px more height) on the sessions list.
