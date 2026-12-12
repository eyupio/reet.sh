# MACHINE-SKILLS-3-POLICY: choose how each machine handles skills

Second slice of [Stage 3](MACHINE-SKILLS-1.md), after the
[read-only preview](MACHINE-SKILLS-3-PREVIEW.md). A new enrolment starts in
Scan only. Existing rows migrate with a separate Existing sync value; in-place
re-enrolment preserves the value. The account- and enrolment-scoped setting
uses an expected current value and never changes local consent, library
membership or any file. Exiting Existing sync is explicit and one-way in this
UI. The next poll uses the new setting; it cannot undo a pass already sent.

Backup only does not schedule or verify backups; the existing private capture
still asks the user to review and save individual copies. Follow Core records
a mode, not membership or installation approval. The Active-skills comparison
is still read-only and is not a configured Core set. No new connector protocol:
off-policy polls use the protocol mismatch behaviour already understood by
version-2 connectors, so an absent desired payload cannot cause cached
automatic reconciliation. Scans, update jobs and running terminal sessions are
not paused. Reconciliation counts, retries, and automatic library capture are
limited to Existing sync. Ordinary reviewed private copies remain independent.

Next: configure one initially empty Core set with explicit member revisions;
only then implement a separately approved, exclusive add-only first apply.
No production machines modified.

## Verification

Store and API tests verify the old database default, code/session/token
enrolment, replacement, stale forms, viewer and other-account refusal, and
separation of the ordinary reviewed private backup from the active library.
The reconciliation integration test uses real agent cycles in three temporary
homes: a fresh one with local consent stays scan-only, and a grandfathered
connector with a cached plan leaves a local edit alone once switched. The
installer test checks it no longer grants local file changes at enrolment.

Impeccable Operate, clarify, adapt, harden, polish and audit: kept the setting
inside the existing machine review, named the target before saving, labelled
mode and consent separately, and made the setup flow Ready after a complete
scan without waiting for reconciliation. The browser fixture exercises 320,
390 and 1440 px, light/dark, keyboard focus, touch, a read-only viewer, one
exact enrolment write, and a stale-save refusal. Before/after screenshots and
the detector were inspected. These are fixture runs, not a live fleet or
physical device test.

CI follow-up: align browser assertions for Keep, history restore preview and
the Sync summary with the Existing sync wording. Keep the checks for exact
hosts, focus, posted actions and paused machines intact.

A reviewed backup can append a revision to an archived private machine copy.
The source enrolment and the chosen revision still need to match at save. A
destination that is restored, published or no longer private is refused. A new
copy cannot silently update an existing library item. Non-legacy captures do
not introduce library removals.
