## MCP-AGENT-APPROVAL-REQUEST-1: a controlling agent asks the person for YOLO (12 December 2026)

Why. A controlled outcome's stage agent waited on a command only the person could allow. YOLO was refused while an
agent controlled the outcome, so the agent had no way to ask, and the person had to take control to switch it.

What changed.

- `internal/store/store_gaffer_outcomes.go`: `GafferOutcome.ApprovalAsk` (kind, reason, time), kept in the outcome.
- `internal/gaffer/outcome_approval.go`: `RequestOutcomeApproval` (only the controlling connection; refused when YOLO is
  on or an agent cannot take it) and `AnswerOutcomeApproval` (yes calls `SetOutcomeYolo`, no clears the ask). Both
  audit `gaffer-approval-requested` / `gaffer-approval-answered`, which the agent reads with `reet_list_events`.
- `SetOutcomeYolo` lets YOLO on for a controlled outcome only while an ask is pending, and clears the ask. Control is
  not taken. Taking control back or losing the controller clears the ask.
- `internal/api/gaffer_factory_mcp.go`: tool `reet_request_approval`; the MCP steering refusal on YOLO now applies only
  to an outcome no agent controls; the outcome read shows `approval_request`.
- `POST /api/v2/gaffer/outcomes/{id}/approval` (`revision`, `approve`); approving needs the account's Allow YOLO setting.
- Web: an ask panel with Approve YOLO and Decline in `PipelineDetail.svelte`; activity lines in `events.ts`.
- `mcp/src/server.ts`, `mcp_tools.json` (generated), `docs/mcp.md`, the controller skill.

Not changed. Starting an outcome with `control` and YOLO together is still refused. Stage-agent command approvals are
still the person's; YOLO is how an agent asks to be rid of them.

Check. `go test ./internal/gaffer ./internal/api ./internal/store`; `cd mcp && npm test`; `svelte-check`.
