// What each pane state offers, Type in all panes, and sessions put on a desk: one of the four suites of desks.e2e.mjs, which CI runs side by side.
process.env.REET_DESKS_ONLY = 'panes'
await import('./desks.e2e.mjs')
