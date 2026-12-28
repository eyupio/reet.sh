## MACHINE-DISK-USAGE-1: show disk usage on the Start page machine cards (27 December 2026)

Why. Disk usage already travelled from the agent to the API and was shown on Home, Machines, the health strip, the
hover card and the status bar. The Start page's machine cards still listed only CPU and memory, and several views
assumed every report carried a `disk` object.

What changed.

- `terminal/machineRows.ts` / `StartPage.svelte`: `machineFacts` formats the machine card's shell user, fresh CPU,
  memory and disk percentages; a missing, stale, zero-sized or failed disk reading leaves the disk figure out.
- `terminal/api.ts`: `HealthReport.disk` is optional, matching reports that may omit it.
- `terminal/MachineHealthStrip.svelte`, `SessionHoverCard.svelte`, `StatusBar.svelte`, `MachineFleet.svelte`: read
  `report.disk` through optional chaining, so an old or failed report renders a dash/unavailable state instead of
  throwing.

No Go or payload change: `agenthealth.diskReading` already reports `totalBytes` and `availableBytes` for the mount
holding the agent user's home directory, falling back to `/` when home is empty; used is derived from those two.

Tests. `terminal/machineRows.test.mjs` covers the Start card facts with disk present, absent and failed; `home.test.mjs`
covers cards receiving a report with no disk figure. Full web unit tests, `svelte-check` and the web build pass.

Not checked. No browser/visual pass here; the later verify stage checks the Start page in light and dark.
