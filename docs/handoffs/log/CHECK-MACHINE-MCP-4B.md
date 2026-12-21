## CHECK-MACHINE-MCP-4B: MCP checks the machine for a launch it is not sure started (21 December 2026)

A follow-up to UNCERTAIN-LAUNCH-4B in [stage-4.md](../stage-4.md), chosen by the person on 21 December 2026. The page shows a
pipeline whose launch was sent and not answered as "Not sure it started", with **Check the machine** as its one action.
MCP had no such check: its read said `failed: …`, and `reet_retry_pipeline` retried it as before. The retry was safe, because
it asks the old request first, but it went against 4B-1, which says an uncertain launch is never tried again on its own,
and a controlling agent had no way to settle the launch.

- `reet_check_pipeline_launch` (defined in `mcp/src/server.ts`, generated into `internal/api/mcp_tools.json`) calls the
  page's own `CheckPipelineLaunch`. It reads the controller's record of the launch and changes nothing on the machine.
  A launch the machine never received, or refused, leaves the pipeline stopped (failed, or not followed at a later stage), to
  try again. A session it started that
  still runs is taken up, never a second started. One that has ended since leaves the pipeline to try again afresh. While
  the machine has not answered, nothing changes and the call says so. The answer's `note` carries what the check found,
  which the outcome in short leaves out.
- The tool needs management scope and a writer account, and no `confirm`, as `reet_retry_pipeline` does. It counts as the
  controller acting. On a YOLO outcome it is refused unless this connection controls the outcome, as retry is, because it
  can take a session up. Gaffer is offered it under "Factory: control", off until the person turns it on.
- A pipeline's `needs` in both reads is now `not sure it started: check the machine with reet_check_pipeline_launch`
  instead of `failed: …`.
- `reet_retry_pipeline` refuses an uncertain pipeline and points to the check (the person's choice). Nothing is
  changed. The refusal is checked on the same read the retry is applied to, so a launch that became uncertain after the
  first read is refused too (a review finding). A pipeline key the outcome does not have is named as such by both tools,
  instead of being taken for a pipeline that is not stopped or already checked. Once checked, the retry goes ahead as before. The browser's retry route is unchanged, since the page already
  offers only the check.
- The factory-controller skill, `docs/mcp.md` and `docs/factory.md` say so. `docs/mcp.md` now says seventeen controls
  (it said fifteen beside a table of sixteen).

Tests: `TestFactoryMCPChecksALaunchItIsNotSureStartedBeforeTryingAgain` in
`internal/api/gaffer_factory_mcp_check_test.go`. It reads `needs`, is refused a retry with nothing changed, is told an
unknown key is not there (by both tools), checks a launch the
machine never received (applied, request cleared, still failed), is refused a second check, then retries. Without the
change it fails on `needs` (`failed: …`), and with only the retry refusal taken out it fails on the retry. Without the key check the check tool answers "already
knows". The race the read-at-apply closes (a pipeline turning uncertain between the first read and the update) has no
deterministic test: the update is revision-checked, so a change in between makes `latest` read and check again. The YOLO case in
`TestFactoryMCPToolsReadForWritersAndControlOnlyWithManagementScope` covers the new tool, and the tool counts in
`internal/api/mcp_test.go` and `mcp/test` are now 67. The check's other outcomes (taken up, ended since, not answered) are
the gaffer package's existing tests of `CheckPipelineLaunch`.

**Not done:** MCP still has no "stop the worker" tool. It needs its own rule, which is the person's choice. No real machine.
No microVM code changed.
