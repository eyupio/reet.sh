## FLEET-SETUP-ITEMS-1: the review of a setup copy lets a person choose which files to copy (5 December 2026)

Why. A setup copy always carried every file the source held, so a person who wanted only the instruction file had to
copy settings as well, or none. The audit finding (C-8) asked for a choice.

What changed.

- `POST /api/v2/setup/fleet/source` accepts `"items":[{"agent","kind","name"}]` for a machine source and for a saved
  one (`savedId`). `filterSetupItems` and `setupItemKey` (`internal/api/setup_fleet.go`) narrow the checked items before
  any target is asked, so the plans, the fingerprints and the held read cover the chosen files only. A list that
  matches nothing is `400 setup_request_invalid`, "Choose at least one file to copy."; leaving `items` out copies
  everything as before.
- A saved setup reviewed with a choice does not rewrite the machine rows the Setups page compares against, because a
  partial review would make every machine look different. Saving from a filtered review keeps only the chosen files
  (it saves the held read).
- Web: `readFleetSetup` and `reviewSavedFleetSetup` take `items` as a fourth argument. In `FleetSetup.svelte` each file
  has a tick box, all ticked; when the ticks differ from the reviewed files the action bar shows `Review again with N
  files` in place of `Copy to N machines`, and Save setup is disabled. Unticked files stay listed so they can be ticked
  again.

Checked.

- `TestSetupFleetCopiesOnlyTheChosenFiles`, `TestFilterSetupItemsKeepsOrderAndIgnoresUnknownKeys` and
  `TestSetupFleetCopiesOnlyTheChosenFilesOfASavedSetupAndSavesOnlyThose` failed before (400 on the unknown field) and
  pass now. The `choose` suite in `web/tests/fleet-setup.e2e.mjs` (390 px and 1280 px, light and dark) failed before
  and passes; `setups.e2e.mjs` and `phone-zoom.e2e.mjs` pass.

Not checked.

- The source machine is still read in full; the choice narrows only what is planned and copied (narrowing the read
  would be a protocol change). The size limit is a separate task.
- No browser check of the choice on a saved setup; the Go test covers that path.
