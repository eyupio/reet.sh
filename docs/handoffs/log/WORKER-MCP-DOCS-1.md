## WORKER-MCP-DOCS-1: the docs say a session reet starts has no reet tools (5 December 2026)

Why. Nothing said whether a worker reet starts can call reet's own tools, and a reader of the skill lookup could take
`reet_recommend_skills` and `reet_load_skill` to be the worker's (E-11, decision D5).

What changed.

- One paragraph, the same words in `docs/factory.md` (From an AI client), `docs/mcp.md` (after the access controls
  table) and `docs/skill-buddy.md` (end of Dynamic lookup from an agent): a session reet starts for a Factory stage, or
  as a chat, is given no reet tools; reet passes it no MCP server; it gets its stage's skills in its opening prompt and
  the skills installed on its machine for its agent; an agent you connect yourself under Account → MCP access is
  separate. Checked against the code: `sessionRequest` in `internal/acpagent/spec.go` sends `"mcpServers": []any{}`
  on every `session/new` and `session/load`, and no terminal launch passes an MCP configuration.
- `docs/skill-buddy.md`: long library skills reach a connected MCP agent, not "MCP" in general.
- Gaffer and the crew: `docs/factory.md` says Gaffer is also not given `reet_set_pipeline_stage` or
  `reet_choose_stage_skill`, and `docs/mcp.md` says so beside the crew switch and in both tools' rows. This matches
  `gafferToolOffered` (`internal/api/gaffer_tools.go`), which leaves out every tool in `mcpCrewChanges`: a Gaffer
  connection has no permission to choose the crew, so either call would always be refused.

Tests. None (docs only).

Left as it was. `docs/gaffer-ai.md` still says Gaffer gets "the same tools an MCP client gets" and lists only the
per-session grant tools as left out; the two crew tools are not named there.
