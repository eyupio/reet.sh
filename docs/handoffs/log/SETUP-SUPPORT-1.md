## SETUP-SUPPORT-1: the setup pages say which agents and platforms a copy covers (5 December 2026)

Why. A setup copy only works between Linux and macOS machines, and only for the agents reet reads. A Windows machine was
met with "Update reet on that machine", which is wrong, and `reet setup support` listed five agents without saying which
of them a fleet copy covers or that Cline, Antigravity and Copilot are not covered at all.

What changed.

- `internal/api/setup_fleet.go`: a machine source that runs Windows is refused `409 setup_platform`, and a target that
  runs Windows is left out with code `platform`, both saying `Setup copies work on Linux and macOS machines. That one
  runs Windows.` The check comes before each "Update reet" answer. A saved setup has no source machine, so it has none.
- `web/src/lib/fleetSetup.ts`: plain sentences for `platform` and `setup_platform`.
- `internal/setup/support.go`, `cli.go`: `SupportRow.FleetCopy` (`fleet_copy`) on every row, printed as `fleet_copy=`;
  rows for Cline, Antigravity and GitHub Copilot, unsupported in every column; the limitation `A fleet setup copy needs
  Linux or macOS on both machines.`
- `docs/fleet-setup.md`: a section with the same table.

Checked.

- `TestSetupFleetSaysWhenAMachineRunsWindows` and `TestSupportMatrixCLI` failed first (the Windows target was `ready`;
  five agents) and pass now.
- The fleetSetup web unit test, `go test ./internal/setup` and `go test ./internal/api`.

Not checked.

- Not tried with a real Windows machine; the test enrols one by its reported capabilities (a Windows machine cannot
  report `ready`, so it reports `unsupported`).
- The web review was not opened with a Windows machine.
