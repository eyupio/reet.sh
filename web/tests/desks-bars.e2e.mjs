// The row and status bar, the side panel, the command bar, inline Gaffer, output logs and what is still to be saved: one of the four suites of desks.e2e.mjs, which CI runs side by side.
process.env.REET_DESKS_ONLY = 'bars'
await import('./desks.e2e.mjs')
