## MCP-GOAL-REVIEW-2: the goal's review is no longer cut before what the person must decide (6 December 2026)

Why. After #1084 reached dev (`749f6958c`), the outcome read was used on two stopped outcomes in factory-scratch (`7c3e91a4…`, `a1b2c3d4…`). Both reviews came back ending in `...`, cut at 1,500 bytes, one in the middle of "What needs you" and the other in the middle of "My recommendation". Gaffer writes that part last, so the clip removed the part a goal that needs you is read for.

What changed.

- `internal/api/gaffer_factory_mcp.go`: `mcpReviewBytes` is 2,000, the most the store keeps of a review (`goalSummary`), so the read carries all of it. The 1,500 had been copied from Gaffer's own decision prompt, which reads a review for another purpose.
- `mcp/src/server.ts`, `internal/api/mcp_tools.json` and the changelog fragment say 2,000.
- `internal/api/gaffer_factory_mcp_review_test.go`: a review of 1,999 bytes comes back whole. It failed before the change (1,503 of 1,999 bytes) and passes after.

Not checked.

- A review the store itself cut at 2,000 bytes can still lose its tail. That cap is in `goalSummary` and is the web page's limit too; not changed.
- Live: not re-read after the change; needs the next deploy.
