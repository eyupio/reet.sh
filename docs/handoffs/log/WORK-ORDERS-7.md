## WORK-ORDERS-7: The work order's short sheet offers YOLO and the other launch choices (2026-12-03)

A plan brought from an outside agent ("Bring a plan from your agent") opened on a short sheet that fixed Approvals at
Ask me and kept YOLO, Decisions, the review limits, reporting, merging by itself and folder trust behind **Edit the
plan**. The Gaffer route offered all of them on its plan step. They are now one click on the sheet too.

**Web (`web/src/lib/GafferOutcome.svelte`)**

- The sheet's `.sheet-start` line is, for a new outcome, the `<summary>` of a collapsed `details.sheet-launch` that
  renders the same `launchChoices()` snippet the full review does, so there is one set of controls and one `approve()`.
  Limits that are not whole numbers in range open it (`bind:open={launchOpen}` and an effect; a plain
  `open={!limitsOk}` closed it again whenever YOLO or Decisions changed). `sheetHeld` no longer counts the limits,
  since the sheet can fix them: Approve stays the primary button and the line says where to change them. Adding to a
  running outcome (`adding`) keeps the read-only line: those choices belong to the outcome.
- The sheet's hint used to say "A work order cannot switch on YOLO, folder trust or a merge by itself.", which read
  backwards once the person can choose them there. It now says "YOLO, folder trust and merging by itself are yours to
  choose. A work order cannot turn them on." (the check route still refuses a `yolo:` key). The full review's summary
  line keeps its older wording, which already ends "those stay as you set them here".

**Checked**

- `web/tests/work-order.e2e.mjs`: the sheet's summary and collapsed state; a new case chooses YOLO (confirmation) and
  Gaffer decides on the sheet and the approved request carries `yolo: true, automation: true`.

**Not checked / left**

- Launch choices are not offered on the first step (before the work order is read), as the Gaffer route does not
  offer them there either.
- `docs/superpowers/specs/2026-11-28-work-order-round-trip-design.md` still says the sheet shows the account's
  defaults, "never YOLO". It is a record of the earlier design; `docs/factory.md` has the current behaviour.
