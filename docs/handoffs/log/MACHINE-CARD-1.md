## MACHINE-CARD-1: an enrolled machine with no agent report has a card (15 December 2026)

Why. A person had five machines they could not remove. Each had enrolled and sent only the scanner's own heartbeat
(an environment whose agent is `reet`), never an agent's inventory. The Machines page made its cards from machines
that reported an agent (`inventoryMachines`), so these had none: no **Settings…**, no **Remove machine…**. They still
showed on Sync and in machine lists. The only way to remove one was a button in **Advanced machine maintenance**,
**Server-only reports**, among the controller containers' own heartbeats, under a name that does not say a machine
of yours is there.

What changed.

- `fleetMachines(machines, agents)` in `web/src/lib/machines.ts`: the machines that reported an agent, every machine
  with an enrolment whether it reported one or not, and an enrolment with no report at all (a card with no groups).
  A server's own heartbeat with no enrolment is still left out.
- `web/src/lib/EnvironmentSync.svelte` makes the cards (and the `?machine=` focus) from that list. **Server-only
  reports** now holds only what has no card. Everything else on the page still reads the old list: the Add a machine
  dialog, the step-by-step panel's own readiness, merge and the fleet refresh commands.
- Nothing changed on the controller: `DELETE /api/v2/machines?host=` already removed such a machine.

Checked. `web/src/lib/machines.test.mjs` (the new list) and `web/tests/machines-fleet.e2e.mjs`, section "enrolled
without a report" at 1440 px and 390 px: a heartbeat-only machine and a never-reported one each have a card, a
server heartbeat has none, and **Settings…**, **Remove machine…** sends the removal. Both were seen to fail first.

Left. The card of such a machine reads "Skill sync not confirmed" beside **No agent inventory**; it could say what
is true of it more plainly ("Enrolled, no agent found yet"). Home's filters and the shelf still leave these machines
out, as before.
