# MACHINE-SKILLS-3-PREVIEW: plan before changing a machine

This is the first slice of [Stage 3](MACHINE-SKILLS-1.md). Under **Machines → Review skills on this machine →
Preview a first sync**, reuse the exact-enrolment shared-home comparison. Show the machine, home-relative folder,
saved revision, last reported access and one of: Already matches, Could add, Leave alone, Needs review. Put decisions
first. Keep observed file facts separate from hypothetical actions, especially when a same-name skill has diverged.

The preview uses the effective **Active skills with saved files** as a starting point. It does not name or create a
Core set yet. A missing skill in an inventory is not proof that its path is empty; it can only be a candidate to add.
A differently cased, unresolved or duplicate name does not get a target path. An archived copy on the machine
is left alone, even if the existing legacy reconciler has a removal recorded. The UI is about the new first-sync
workflow, not a promise to suspend existing legacy reconciliation.

The existing GET adds the preview in the same read transaction as the comparison. It performs no writes and does
not return a runnable plan or consent token. Stale, missing, incomplete and superseded observations do not produce
actions; machines whose report says locked, other enrolment, offline or incompatible receive no add candidates.
An existing connector with local writes off can inspect candidates without unlocking it. No changes to enrolment,
permissions, desired state, library membership, legacy sync, or connector protocol.

## Next slices

1. Machine policy: add an explicit per-enrolment setting for new scan-only enrolments; preserve a separate legacy
   value for every existing enrolment. Offer Backup only and Follow Core, clearly separate from the machine's
   local consent switch. Keep Backup only on the reviewed private-capture path, with no shared-set writes.
2. One explicit Core set, initially empty; never silently derive membership from today's Active skills. Show the
   exact candidate revisions and paths; represent a local exception as an explicit skip. Block on offline, lock,
   duplicate home ownership, too-old connectors, uncertain occupancy, and any changed source or consent.
3. One reviewed first apply for a disposable machine: revalidate enrolment, generation, scope, revision,
   destination and consent both before scheduling and at the actual write. Prefer an add-only exclusive install,
   with no removals and no overwrite. Record planned vs applied outcomes and return a fresh preview on change.
   Use two isolated homes initially; verify with two disposable connected hosts before claiming live coverage.
4. Then consider Stage 4 drift and safe updates. Desk and Sessions remain out of scope.

No production machine is changed or enrolled by this slice.

## Verification

Go tests cover exact enrolment/account isolation, missing and superseded reports, unsupported protocol, offline and
blocked access, a name collision and an archived local copy that must not become a removal. The preview preserves the
existing desired state. The existing browser suite verifies read-only use, target and revision display, stale-state
recovery, keyboard and touch at 320, 390 and 1440 px in both themes across the fixture runs. The phone-zoom suite passed
46 screens at 320, 360, 390 and 412 px. Impeccable Operate, clarify, adapt, harden and polish were applied using the
existing machine card and an inline disclosure; before/after fixtures were inspected and the detector reported no
findings on the changed component. These checks are not physical device or live multi-machine verification.
