## SKILL-CARD-NO-MACHINE-1: an Active skill's card says no machine is following the library instead of "Off every machine" (5 December 2026)

Why. The store gives a skill state `off` with no machines when no unpaused, current machine follows the library. On an
Active skill the card then said "Off every machine", which reads as if the skill had been taken off (audit finding
G-14). The card also carried a `needs-update` case the store never gives a skill (it is a Sync page state only).

What changed.

- `healthLine` (`web/src/lib/skills/skillsPage.ts`): state `off` on an Active skill says "No machine is following your
  library yet" (tone `off`); an Archived one keeps "Off every machine". The `needs-update` case is gone, so that state
  now falls to the default "Checking", and `onMachines` no longer lists it.
- `HealthState` (`web/src/lib/api.ts`) loses `needs-update`; `SyncMachineState` keeps it.

Checked.

- `web/src/lib/skills/skillsPage.test.mjs` failed on the new `off` rows before the change; `npm run check` and `npm test`
  in `web/` pass.
