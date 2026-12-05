## SETUP-SAVED-1: a reviewed setup can be saved on the controller under a name (5 December 2026)

Why. A setup copy needed the source machine online and a review that was still held, so a setup could not be kept to
copy later. A person can now save a reviewed read under a name; later tasks copy from it, offer it to a new machine and
compare against it.

What changed.

- `internal/store/store_setup_saved.go` (new): table `setup_saved` with a unique index on `(user_id, name COLLATE NOCASE)`,
  created at open by `migrateSetupSaved` (called after `migrateSetupBatches`), and `SaveSetupFor`, `SavedSetupsFor`,
  `SavedSetupItemsFor`, `DeleteSavedSetupFor` with `ErrSavedSetupExists`, `ErrSavedSetupName` and
  `ErrSavedSetupNotFound`. A name is trimmed plain text of 1 to 64 characters. `replace` keeps the id.
- `internal/api/setup_saved.go` (new): `POST`, `GET` and `DELETE /api/v2/setup/saved`, registered with the fleet routes
  and wrapped as they are. The read stays held after a save. Each change records a `setup-saved` event with the action,
  the name and the number of files, never text.
- Backups: a saved setup's text is in the backup copy on purpose (the batch text still is not). The comment on
  `VacuumInto` says so.
- Web: `saveFleetSetup`, `savedFleetSetups`, `deleteSavedFleetSetup` and `SavedFleetSetup` in `terminal/api.ts`;
  `SAVED_KEPT` and three sentence helpers in `fleetSetup.ts`; the review in `FleetSetup.svelte` has a name field and
  `Save setup`, with `Save over it` after a clash; the Setups page lists `Saved setups` above the profiles with a
  confirmed `Delete`. `tests/helpers/workspace.mjs` answers the list with none by default.
- `docs/fleet-setup.md`: the retention section says a saved setup is kept until deleted and is part of backups; the web
  steps and the HTTP reference describe it.

Checked.

- `TestSavedSetupIsKeptReplacedAndDeleted`, `TestSavedSetupNamesAreChecked` and
  `TestBackupCopyHoldsASavedSetupButNotABatchText` in `internal/store`; `TestSetupSavedKeepsAReadWithoutReturningItsText`
  and `TestSetupSavedIsForWritersOnly` in `internal/api`; `node web/src/lib/fleetSetup.test.mjs`; `npm run check`.
- `web/tests/fleet-setup.e2e.mjs` section `saved`: save, name clash and save over it, a refused name, close and see it on
  the Setups page, cancel and confirm a delete, at 390 px and 1280 px, light and dark; the same suite's other sections and
  `setups.e2e.mjs` still pass.

Not checked.

- Nothing copies from a saved setup yet; that is the next task, so a saved setup is only listed and deleted here.
- Saving is not offered after a copy has started from the review (the copy takes the held text), only before.
- Not tried against a controller with many saved setups or on a restored backup.
