// The desk list, a desk's tabs, its splits and the toolbar: one of the four suites of desks.e2e.mjs, which CI runs side by side.
process.env.REET_DESKS_ONLY = 'tabs'
await import('./desks.e2e.mjs')
