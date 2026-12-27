## START-MACHINE-METRICS-1: structure layout, colour and typography for Start page machine resource metrics (27 December 2026)

Why. After disk usage was added to the Start page machine cards (`MACHINE-DISK-USAGE-1`), the inline middot string
(`root · CPU 3% · Memory 13% · Disk 74%`) wrapped onto a ragged second line with a trailing separator, blurred the shell
user into live telemetry, and rendered every percentage in flat muted grey regardless of load.

What changed.

- `web/src/lib/terminal/machineRows.ts`: added `machineResources(health, now)` returning structured fresh CPU, memory
  and disk readings with whole-percent values and semantic load levels (`normal`, `high` at 80%+ or low disk pressure,
  `critical` at 95%+ or critical disk pressure). Kept `machineFacts` backed by `machineResources`.
- `web/src/lib/terminal/StartPage.svelte`: separated each machine card into three distinct zones: a header row pairing
  the online dot and host name with the OS shell user in monospace (`--mono`), a three-column resource strip with
  labelled tabular percentages and 4px semantic progress bars (`--good`, `--warn`, `--bad` on `--line` tracks, plus
  screen-reader load levels and `forced-colors` support), and a hairline-separated session count footer. Kept every text
  role at or above the 14px floor and used design tokens only.
- `web/src/lib/terminal/machineRows.test.mjs`: added coverage for `machineResources` thresholds, disk pressure levels,
  stale reports and missing readings.

Tests. `machineRows.test.mjs`, `theme.test.mjs`, `typeScale.test.mjs`, the full web unit suite (176 files),
`svelte-check`, `npm run build`, `tests/terminal-start.e2e.mjs` and `tests/terminal-workspace.e2e.mjs` all pass.
Visually verified in headless Chromium in light and dark themes at desktop (1360x900) and phone (390x844) widths with no
horizontal overflow.
