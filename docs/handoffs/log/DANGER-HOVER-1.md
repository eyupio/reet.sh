## DANGER-HOVER-1: filled danger buttons keep a readable label on hover (19 December 2026)

Why. The global `.btn.danger:hover { color: var(--bad) }` was written for text-only danger buttons (`btn quiet
danger`) but also matched filled ones (`btn primary danger`). Hovering **Remove anyway** in the Sync confirm dialog
turned its label red on a red fill, so it could not be read. `WorktreeDialog` and `OwnCopyCompare` had no red fill of
their own, so their danger button was orange with a red label on hover.

What changed.

- `app.css`: the red-text hover now applies only to danger buttons that are not `primary`. One shared rule gives every
  `btn primary danger` its red fill and `--bg` label, plus the darker-or-lighter hover that ConfirmDialog used. A
  disabled one keeps the neutral disabled primary fill; a busy one stays red.
- The copies of that fill in `ConfirmDialog`, `RemoveProjectDialog` and `FleetSoftware` are removed.

Tests. `theme.test.mjs` passes. A Playwright check against the built CSS read the colours in light and dark: hovered
filled danger is `--bg` on a mixed red in light (about 6:1) and dark text on a lighter red in dark; quiet danger still
turns red on hover.

Not checked. Not driven through the real dialogs with a signed-in controller; 390 px not looked at (no layout change).
