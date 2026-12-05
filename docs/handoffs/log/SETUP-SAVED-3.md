## SETUP-SAVED-3: the Setups page shows which machines differ from a saved setup (5 December 2026)

Why. A saved setup could be copied, but nothing said where it had been copied or which machines had since drifted from
it. The controller now remembers how each machine stood the last time it was compared, and the Setups page says so.

What changed.

- `internal/store/store_setup_saved.go`: table `setup_saved_machines` (one row per saved setup and machine: `same`,
  `differs` or `left_out` with its code, and when it was checked; deleted with the saved setup). `SavedSetupMachine`,
  `SetSavedSetupMachinesFor(uid, savedID, rows, replace)` and `SavedSetup.Machines`, filled for enrolled machines only,
  by host. The `// shortcut:` note says comparing is on request and after a copy only, with no timer.
- `internal/api/setup_saved.go`: saving writes the review's machines (`ready` is `differs`, `unchanged` is `same`,
  `excluded` is `left_out` with its code) and the machine read from as `same`, replacing the setup's earlier rows.
  `internal/api/setup_fleet.go`: every review from a saved setup updates the rows of the machines it reviewed.
  A failure to remember is logged and does not fail the review or the save.
- Web: `savedSetupLine` in `fleetSetup.ts`; on the Setups page each saved setup says `Same on N machines.`, `Differs on
  <hosts>.`, `Not checked: <hosts>.`, has `Compare with machines`, and `Review and copy` beside each differing host
  (opens the dialog with `saved` and `to=[agentId]`). `FleetSetup` calls `onclose(true)` when it started a copy, and the
  page then compares again unless the copy is still running.
- `docs/fleet-setup.md`: the remembered comparison, the buttons and the `machines` field.

Checked.

- Red first: the store and API tests did not build (`SavedSetupMachine`, `SetSavedSetupMachinesFor` and
  `SavedSetup.Machines` undefined) and `node web/src/lib/fleetSetup.test.mjs` failed with `savedSetupLine is not a
  function`. All pass now: `go test ./internal/store`, `go test ./internal/api -run 'Saved|SetupFleet'`.
- `web/tests/setups.e2e.mjs` (new `saved setups` section, 390 px and 1280 px, light theme) and
  `web/tests/fleet-setup.e2e.mjs`; `npm run check`.

Not checked.

- Not tried against a real fleet; the machines' plans are fixtures. Dark theme is not captured for the new line.
- A copy that is still running when the dialog closes is not compared when it ends; the next close after it compares.
- A machine forgotten and enrolled again under the same name has a new id, so it shows as not compared.
