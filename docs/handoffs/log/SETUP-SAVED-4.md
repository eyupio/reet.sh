## SETUP-SAVED-4: a saved setup can be offered to a machine as it is added (5 December 2026)

Why. A saved setup could be copied and compared, but nothing told a person about it at the moment they added a machine,
which is when it is most wanted. One saved setup can now be marked to be offered, and the Add a machine dialog, the
step-by-step setup and the Setups page say so.

What changed.

- `internal/store/store_setup_saved.go`: `SetSavedSetupForNewMachinesFor(uid, id, on)` turns the offer on or off, and
  turning one on turns the person's others off in the same transaction. `SavedSetup.NewMachines` (JSON `newMachines`)
  holds the enrolled machines with no `setup_saved_machines` row for the setup. It is filled only while the setup is
  offered, and is an empty list otherwise.
- `internal/api/setup_saved.go`: `PATCH /api/v2/setup/saved/{id}` with `{"forNewMachines":true}` (a writer only, like
  the other saved setup routes; an unknown field or a missing flag is `setup_request_invalid`, an unknown id is
  `setup_saved_not_found`). It answers with the saved setup and records a `setup-saved` event with action `offer`.
- `web/src/lib/SetupProfiles.svelte`: a tick box `Offer this setup when a machine is added` on each saved setup, a line
  `<host> has not had this setup yet.` with `Review and copy` for each new machine, and the page reads `saved` and
  `to` from its address on load and opens the review of that saved setup with that machine ticked.
- `web/src/lib/AddMachineDialog.svelte`: once the machine is ready and a saved setup is offered, `Your saved setup
  <name> is ready for this machine.` and a link `Review and copy setup` (one block before the footer).
- `web/src/lib/MachineSetup.svelte`: the same line and link above the profile commands in step 2, once the machine has
  enrolled; and the sentence under step 2 no longer claims skills are restored.
- `web/src/lib/fleetSetup.ts`, `web/src/lib/terminal/api.ts`: the texts, the address helpers and `offerSavedFleetSetup`.
- `web/tests/add-machine.e2e.mjs`: answers the saved setups read, which the dialog now makes once a machine is ready.

Ruling. The page is at `/profiles` in the navigation and `/setups` is also routed to it (`isProfiles` in `App.svelte`),
so the address in the plan, `/setups?saved=<id>&to=<agentId>`, needed no new route. The links use it, and the page
removes `saved` and `to` from the address once it has opened the review, so a reload does not open it again.

Checked.

- New store and API tests (`TestSavedSetupOfferedToNewMachinesIsOneAtATime`,
  `TestSavedSetupIsOfferedToMachinesItWasNeverComparedWith`) and a web unit test; they failed to build before the
  change and pass now.
- `web/tests/setups.e2e.mjs` (tick, the line, the button opens the review with that machine ticked at 390 and 1280
  wide, and the same from the Add a machine dialog), plus `fleet-setup`, `add-machine`, `first-machine` and
  `empty-states`.

Not checked.

- Light and dark were not looked at by eye; the new text uses the existing tokens only.
- The line in step 2 of the step-by-step setup shows only once the machine has enrolled, which is after the step that
  shows it on a first visit, so a person usually meets the offer in the dialog or on the Setups page instead.
- No timed check: a machine added while nobody has the Setups page open is only listed when someone looks.
