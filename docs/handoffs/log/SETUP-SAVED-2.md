## SETUP-SAVED-2: a saved setup can be copied to machines while its source is offline (5 December 2026)

Why. A saved setup could only be listed and deleted. A person can now review and copy it exactly as a fresh read, with
no machine asked for its files.

What changed.

- `internal/api/setup_fleet.go`: `setupFleetSource` takes `savedId` in place of `agentId` (exactly one). With a saved
  setup it loads the items, runs `setup.CheckFleetItems` again, skips the source read and its capability check, and
  holds the read with `SetupBatchSource{Host, ReadAt}` and no agent id, so no machine is left out as the source and
  `setupBatchStart` does not either. The answer's `source` gains `savedId` and `savedName`. An item today's check
  refuses is `422 setup_saved_invalid` and asks no machine anything; an unknown id is `404 setup_saved_not_found`.
  The fan-out is now `(*server).reviewSetup`; an empty `sourceID` leaves no machine out.
- Web: `reviewSavedFleetSetup` in `terminal/api.ts`; `FleetSetup` props `saved` and `to`, a "Copy from" select with
  `Saved setups` and `Machines` groups, `savedSourceHint` (`fleetSetup.ts`), no "Save this setup" form on a saved
  source; each saved setup on the Setups page has `Copy to machines`.
- `docs/fleet-setup.md`: the source route and the web steps.

Checked.

- Red first: `go test ./internal/api -run 'TestSetupFleet(Copies|Refuses)ASaved'` failed with `400 setup_request_invalid`
  for `savedId`; both pass now. The first test also checks that the batch started from the held read applies to the
  machine the setup was read from and records an empty source agent.
- `node web/src/lib/fleetSetup.test.mjs`, `npm run check`, and `web/tests/fleet-setup.e2e.mjs` (new section
  `saved source`, 390 px and 1280 px, light and dark).

Not checked.

- Not tried with a saved setup older than this release on a real controller; the old-item case is a fixture.
- The `to` prop is used by the compare task later; here only the page button opens the dialog on a saved setup.
- A saved setup's source host name is shown as it was when saved, and is not looked up again.
