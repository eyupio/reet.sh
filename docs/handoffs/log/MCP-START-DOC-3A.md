## MCP-START-DOC-3A: Show a start with its request_id, and say when a valid work order is not a start (19 December 2026)

This is the second item of stage 3A in [the roadmap](../../roadmap.md). It fixes findings 7 and 8 of
[start-matrix.md](../start-matrix.md).

- **The start example.** `factory-contract/mcp.md` now has a `## Starting` section with a `reet_start_outcome` call that includes
  the required `request_id`. The tools table names it too. The section says to choose a new ID for each outcome and to send the
  same call with the same ID when an answer is lost. It also says a refusal keeps nothing.
  `TestFactoryContractStartExampleIsAStartTheSchemaTakes` checks the example in four ways:
  - it validates against the tool's input schema;
  - its work order parses;
  - it starts an outcome;
  - sent again, it starts nothing more.
- **A valid work order is not always a start.** A new section says `ok` is about the text only and `would_start` is about the start.
  `reet_check_work_order` now answers `would_start: false` for a work order with `## Tell:` or `## Send back:` sections. Its
  `start_refusal` is the sentence `reet_start_outcome` and `reet_add_pipelines` give, with or without `agent` and `project_id`.
  Before, it answered `ok: true` with only a note, and gave nothing for a `continues` order. The tool description in
  `mcp/src/server.ts` and the exported `internal/api/mcp_tools.json` say the same.
  `TestMCPWorkOrderSteeringIsPasteOnly` compares the check's refusal with the add's own.

**Checked:** the new and nearby Go tests, with and without the change (both new assertions fail without it). Also `go vet`,
`npm test` in `mcp/`, `mkdocs build --strict` and `scripts/check-docs.py`.

**Not done:** no real agent ran a start from the example. The third item of 3A (requested and effective settings before start) is
next. No microVM code was touched.
