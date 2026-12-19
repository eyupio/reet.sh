## FACTORY-AGENT-3B: Refuse a Factory outcome for an agent its machine cannot run, before saving it (19 December 2026)

A route of stage 3B in [the roadmap](../../roadmap.md). It resolves finding 6 of [start-matrix.md](../start-matrix.md).

New Factory outcome's check and create (`POST /api/v2/gaffer/outcomes/check` and `POST /api/v2/gaffer/outcomes`) now answer
`422 agent_unavailable` and save nothing when the project's machine says it cannot run the chat. That applies to the outcome's own agent,
and to any agent a stage or a stage override names. Before this, such an outcome was saved and failed at its first launch. The dialog only
offers the machine's agents, so a person using the browser does not see the refusal. It is for an older client, or one that is not the
browser.

The rule is `chatAgentMissing` in `start_resolution.go`, which the MCP start now shares. The HTTP routes judge only what the machine said:

- a machine that never reported its chats is left to the first launch, as before;
- so is an outcome whose pipelines each work in a microVM of their own, since each VM starts from its own image, not this machine;
- a resend of an outcome already saved still answers that outcome, because the replay comes first.

The MCP start keeps its stricter rule for a client that names an agent blind: it refuses a machine that has not reported at all.

**Checked:** `go vet ./internal/api`. `go test -race` of the matrix and the Factory outcome tests. `TestStartMatrixUnavailableAgent` fails
without the handler change.

**Not done:** agents that come from a pathway's own stages are judged at launch, as before. No microVM code was touched: the microVM case
is only left out of this check. No real agent or machine was used.
