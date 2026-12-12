## STORAGE-FORECAST-1: Show conditional disk forecasts and cleanup estimates (2026-12-12)

Use the report timestamp and existing 15 to 32 minute growth window. Suppress stale readings, declines
under 1 MiB and projections beyond 30 days. Short bursts can skew forecasts. The planner reuses
connector cache measurements and provides local size checks for the shell account.

Verified the web build, Svelte checks and disk cleanup browser cases at 320, 390, 800 and 1440 px.
Replayed the checklist in xterm at 800 by 1280. Live deployment and physical tablet remain unverified.
