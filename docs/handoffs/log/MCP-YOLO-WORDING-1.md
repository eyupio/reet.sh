## MCP-YOLO-WORDING-1: say a controlling connection can still steer a YOLO outcome (15 December 2026)

Why. After MCP-AGENT-APPROVAL-REQUEST-1 the connection that controls an outcome keeps steering it once the person has
approved YOLO. Tested live on dev: after approval, `reet_set_pipeline_stage` changed a pending stage's model on the
YOLO outcome. The tool descriptions, `docs/factory.md` and `docs/mcp.md` still said every steering tool is refused for
an outcome on YOLO, which sent a client to the Factory page for something it can do.

What changed. Wording only; the server's refusal is unchanged (it applies when nothing controls the outcome, or another
connection does).

- `mcp/src/server.ts` and the regenerated `internal/api/mcp_tools.json`: `reet_add_pipelines`,
  `reet_tell_pipeline_agent`, `reet_send_pipeline_back`, `reet_set_pipeline_stage`, `reet_choose_stage_skill`,
  `reet_answer_pipeline_agent` and `reet_decide_delivery` say "unless this connection controls it".
- `docs/factory.md`, `docs/mcp.md`: the same, and the paragraph on what a YOLO outcome allows over MCP names the exception.

Not changed: the refusal sentence itself, which names the Factory page and is still right for a connection that does not
control the outcome. The same check also covers `reet_retry_pipeline`, `reet_move_pipeline_on` and
`reet_approve_pipeline_merge`, whose descriptions never said YOLO refused them; a merge still needs **May approve
merges** and the person's own ask.

Check. `cd mcp && npm test`, `go test ./internal/api -run MCP`.
