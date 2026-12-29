## ENDED-SIGN-IN-1: a 401 from the terminal client leads to the sign-in screen (29 December 2026)

`fail()` in `App.svelte` ended the sign-in only for an `UnauthorizedError`. Account → Maintenance (`MaintenanceSection`,
`MaintenanceVMs`) hands it a `TerminalError` with status 401, which was stored and never shown, so the page's buttons did
nothing. `fail()` now takes any error with status 401 as an ended sign-in.

It does not show other errors, on purpose: every page that calls `onerror` shows its own message, so a toast here would say
each one twice. Two background reads, `load()` (Jump) and `loadMeta()`, still fail without a word.

Checked: `account-maintenance.e2e.mjs` has a case that failed before the change.
