## MCP-GOAL-REVIEW-1: the outcome read carries Gaffer's latest review of a goal (6 December 2026)

Why. A live round on factory-scratch against dev (`e722f55ef`) ended with a pipeline that said `needs: "goal needs you: Gaffer needs your decision. Read its latest review."`, and nothing over MCP showed that review.

What was seen.

- Outcome `7c3e91a4…` (one pipeline, code then review, started from a work order). The code stage's agent finished, Gaffer reviewed it (`reviews_used` 2) and the goal went to `needs_user`. `reet_get_factory_outcome` gave the goal's state, note, review counts and times, but no review text. `reet_get_work_report` and the stage's handover read had nothing either (the stage was not closed, so no handover).
- The web page shows it: `PipelineDetail.svelte` renders `goal.summary`. The store has it (`GafferGoal.Summary`, set when a review finishes), and Gaffer's own prompts and the outcome digest already use it. Only the MCP goal row left it out.
- So an agent working over MCP was told to read something it could not read, and could only guess what decision was wanted.

What changed.

- `internal/api/gaffer_factory_mcp.go`: the pipeline's `goal` carries `review` when the goal has a summary, clipped to `mcpReviewBytes` (1,500, as Gaffer's own decision prompt clips it). It follows the same `full` rule as handover notes: a management-scope connection, or Gaffer's own call when its provider may read session text. A goal with no review has no `review` key.
- `mcp/src/server.ts` and the regenerated `internal/api/mcp_tools.json`: `reet_get_factory_outcome` says so.
- `internal/api/gaffer_factory_mcp_review_test.go`: a goal with no review has no key; after a review is set the read has it, clipped.

Checked.

- The new test failed before the change (review empty) and passes after. `go test ./internal/api -run TestFactoryMCP` passes; `go vet ./internal/api` is clean; `npm test` in `mcp/` passes (18 tests, after `go build -o /dev/null ./mcp/test/fixture`).
- `go test ./internal/api` (whole package, no race detector): see the pull request.

Not checked.

- Live: the review text of the pipeline that prompted this was not read, because the field did not exist. After a deploy, read a goal that needs you and see what Gaffer wrote.
- The clip is a guess at what is enough. A decision may need more; the web page shows the whole summary (up to 2,000 bytes stored).
- No separate test for a connection that may not read session text: the `full` rule is shared with handovers and is tested there.

Also seen in the same round, not changed.

- The agent asked to `git add` and `git commit` twice although the work order said not to commit; the stage's own instructions seem to push it to commit. A denial was followed by a read-only check and then the same commit request again, until a Tell said not to.
- A pipeline's `updated_at` did not move across four successive approvals (three allowed, one denied), so `seen_updated_at` cannot tell one approval from the next; the approval id does that. Gaffer's `gaffer-goal-held` event fired for the first approval and again later, not for each one in between, so a watcher that waits for events would miss approvals that arrive while the goal is already held. Seen once; not repeated.
