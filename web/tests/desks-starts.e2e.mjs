// An agent started from a desk, microVMs, templates and changes from another browser: one of the four suites of desks.e2e.mjs, which CI runs side by side.
process.env.REET_DESKS_ONLY = 'starts'
await import('./desks.e2e.mjs')
