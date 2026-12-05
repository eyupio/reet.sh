## FLEET-SETUP-UNDO-1: a finished setup copy can be undone from any browser, and a lost connection no longer hides a copy that landed (5 December 2026)

Why. The dialog remembered the last finished copy in one browser's local storage, so a copy could only be undone where
it was made. And when a machine's connection dropped while it applied, Skip and Abandon marked it skipped even when the
copy had gone through, which left the files changed with no undo button.

What changed.

- `internal/store/store_setup_batches.go`: `(*Store).RecentSetupBatchesFor(uid, limit)` lists a person's batches of any
  state, newest first, never more than 20.
- `internal/api/setup_fleet.go`: `GET /api/v2/setup/fleet/batches` answers `{"batches":[...]}`.
- `internal/setuprun/run.go`: `landed` asks a machine whose apply failed with `connection_lost` or `timed_out` for a
  plan. A plan equal to the reviewed fingerprint, a refusal or an error means nothing landed. Otherwise it sends the
  member's own apply again, which writes nothing: the machine returns the journal of the copy that landed, or refuses.
  A journal records the member as applied (so it can be undone). `Skip` runs it first and carries on without skipping
  when it finds a copy; `Abandon` runs it for every failed member and returns the finished batch when that ends it.
- `web/src/lib/terminal/api.ts`: `fleetSetupBatches()`. `FleetSetup.svelte` takes `open` (a batch id) and no longer
  uses `localStorage` (`LAST` and `remember` are gone). `SetupProfiles.svelte` lists Recent copies ("From <host>,
  <date>", the batch's headline, Open). `setupMemberNote` for a skipped member with `connection_lost` or `timed_out`
  says reet could not check and how to undo it by hand.
- Browser test stubs answer `{batches: []}` for the new route. `docs/fleet-setup.md` describes the list and the check.

Checked.

- `TestSkipAfterALostConnectionFindsTheCopyThatLanded` (three cases) and `TestSetupFleetListsRecentCopies` failed first
  (the first case skipped the member, the others never asked for a plan, and the route answered 405), and pass now.
- Browser suites against a built UI: fleet-setup (its "all undone" and "remembered" checks now open the copy from
  Recent copies; a new "recent copies" check at 390 px and 1280 px), setups, phone-zoom, control, add-machine,
  empty-states, navigation, supporting-nav.

Not checked.

- Not tried between real machines: the fake machine answers the repeated apply as the machine would, from reading its
  code, not from a real dropped connection.
- A plan that differs from the reviewed one because someone else changed the machine, not because the copy landed, is
  followed by an apply that the machine refuses as `changed`, so the member stays skipped; that path is covered by the
  machine's own refusal, not by a test here.
