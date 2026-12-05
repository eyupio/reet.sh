## FLEET-SETUP-LEFT-OUT-1: the setup copy review names the files the source left out, and one large file no longer blocks the rest (5 December 2026)

Why. A read of the source machine skipped, without a word, a file that was a link or that reet could not parse, and
refused the whole read as too large when the text was over about 60 KB in all. A person saw a review that was missing
files and could not tell why.

What changed.

- `ReadFleet` and `readFleet` (`internal/setup/fleet.go`) return a second list: the files the machine had and would have
  carried, with `State: "blocked"` and `Reason` `symlink` or `unreadable`, 32 at most. A file that is not there is not
  listed. A credential hit still refuses the whole read, as before (the `// shortcut:` note on
  `fleetLooksLikeCredential` stands).
- The connector (`internal/terminalagent/conn_setup.go`) sends that list in `SetupFleetResult.Files`, and while the answer
  is over `MaxSetupBytes` it moves the largest item to the list with `too_large`. With no item left the refusal is
  `nothing`, naming the first file left out.
- The controller (`internal/api/setup_fleet.go`) answers the source request with `leftOut` (`agent`, `kind`, `name`,
  `reason`; an empty list for a saved setup) and words `nothing` with a name as `reet can't read <name> (<agent>) on that
  machine, and found nothing else to copy.`
- The page (`web/src/lib/FleetSetup.svelte`, `fleetSetup.ts`) shows `Left out on <host>:` and a line per file, worded by
  `leftOutReason`.
- No protocol feature is added: a read already may carry `Files`, so an older controller ignores the list. A comment in
  `internal/terminalproto/setup.go` says so. `docs/fleet-setup.md` describes the list.

Checked.

- New tests failed first: `TestReadFleetNamesFilesItLeavesOut` (build failure, `readFleet` returned two values),
  the two connector tests (read refused as `too_large`), `TestSetupFleetReviewNamesFilesTheSourceLeftOut` (no `leftOut`)
  and the `leftOutReason` unit test. All pass now.
- A browser check in `web/tests/fleet-setup.e2e.mjs` for the `Left out on <host>:` lines at 390 px and desktop, light and
  dark; `setups.e2e.mjs` and `phone-zoom.e2e.mjs` still pass.

Not checked.

- A file the machine left out that is not an instruction file or a fleet settings file is not listed (there is no
  claim about it). A real connector against an older controller was not run; the frame stays inside what older peers
  accept by construction.
