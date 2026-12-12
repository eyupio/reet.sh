## REVIEW-FIXES-1: close the gaps found reviewing #1135 to #1138 (2026-12-12)

Why. #1135 lifted the YOLO steering refusal for every connection once an outcome had a controller, not only the
controller. The review also found an unused root cleanup script and a test button that claimed more than it checked.

What changed.

- `internal/api/gaffer_factory_mcp.go`: steering a YOLO outcome is refused unless the caller is its controller
  (`ControllerID` zero or another connection is refused, so the in-app browser stays refused). `reet_request_approval`
  is refused up front when the account does not allow YOLO.
- `internal/gaffer/outcome_approval.go`: asking again with the same reason changes nothing, so the revision the
  person holds stays valid and no second audit row is written. The reason limit counts characters, not bytes.
- `internal/api/mcp_access.go`: the test message says the service answers for the account and no longer prints the
  read-only tool count. `web/tests/account-mcp.e2e.mjs`, `docs/mcp.md` follow.
- `scripts/ubuntu-cleanup.sh` is deleted. Nothing ran it and it was never tested. The Desk's copy-paste plan stays.
  The note in DISK-REVIEW-1 that mentions it is history.
- `MachineHealthStrip.svelte`: one redundant selector removed.

Checked. `TestControllerAsksForYoloAndKeepsControl` now covers another connection refused on YOLO, the ask refused
without Allow YOLO, and the same ask leaving the revision alone. `TestMCPTestConnectionAndLastClient` passes.
Not run: the browser suites and a visual check of the health strip.
