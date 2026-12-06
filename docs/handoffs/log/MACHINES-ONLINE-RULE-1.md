## MACHINES-ONLINE-RULE-1: Machines and Sync agree on who is online, one name is one card, and forgetting a report says it comes back (5 December 2026)

Why. Machines called a sync agent online for 90 seconds after its last poll, while Sync called the same machine online
for five minutes (`skillOfflineAfter`), so one machine could be online on one page and offline on the other. A host
spelled `Laptop` by one report and `laptop` by another made two cards for one machine. The "Forget" dialog for one agent
report said "A future scan can report it again", which hid that a connected machine does so within about a minute.

What changed.

- `web/src/lib/machines.ts` exports `OFFLINE_AFTER_MS` (five minutes) and `agentOnline(agent, now)`. The Machines card
  tone and label (`agentTone`, `agentState` in `MachineFleet.svelte`) and the Home fallback list of connected machines
  (`fromAgents` in `Home.svelte`) use it in place of their 90-second comparisons.
- `GroupMachines` (`internal/store/store_sync.go`) keys its groups and skill counts by the lower-cased host; the card keeps
  the first spelling it saw.
- In `MachineFleet.svelte` the lookups that compared a card's host exactly (the highlight of a just-added machine, the
  settings machine, and its terminal health row) now compare ignoring case, as `agentFor` already did.
- The forget-one-report dialog and `MachineSettings.svelte` say a connected machine reports it again within about a minute.

Checked.

- `TestOneCardForOneNameWhateverItsCase` failed with "cards: 2" and passes; the `agentOnline` test in `machines.test.mjs`
  failed before the helper existed and passes.
- `go test ./internal/store`, `go test ./internal/api -run 'Machine|Sync'`, `node src/lib/machines.test.mjs`,
  `npm run check` and the `machines-fleet` browser suite.

Not checked.

- The health strip's own 90-second rule (`terminal/health.ts`) and the 14-day "inventory current" window are unchanged.
  With this change a card says "Sync agent offline" five minutes after the last poll, next to the inventory line.
