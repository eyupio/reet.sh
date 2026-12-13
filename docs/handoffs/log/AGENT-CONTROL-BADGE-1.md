## AGENT-CONTROL-BADGE-1: say which outside agent runs a Factory pipeline or its session (13 December 2026)

Why. An outcome controlled by an agent over MCP read as an ordinary Running pipeline. Only the pipeline detail and a
pipeline waiting on the agent named it, so on Home and in the session lists nothing said an outside agent was in charge.

What changed.

- `AgentControl.svelte` (new): one badge, an authored mark and "Run by <name>" in `--info` with a faint wash and a
  full border, so it reads as a different fact from the pill status chips and the accent Factory badge. `compact`
  drops "Run by" for tight lists (board cards, Continue working, the session sidebar), keeping the name.
- `factory/factoryList.ts`: `FactoryItem.orchestrator` is the controlling agent's name whenever the outcome has a
  controller. `controller` keeps its meaning (the pipeline waits on the agent) and still drives the chip and caption.
- `gafferOutcome.ts`: `FactoryMember.controller` carries the same name to every session of that outcome.
- Drawn in `WaitingItem` (list, card, row), Home's working rows, `StageGlance`, `InFlight`, `SessionBoard`,
  `SessionSidebar` and `SessionScreen`'s header. The name is the connection's own name, or "Your agent" when it has none.

Home's working line and the session sidebar row set their own `aria-label`, which hides the badge text from a screen
reader, so both labels now say "run by <name>" too.

No Go or API change. Plain sessions an MCP client can only message are not marked: that needs a new field on the
session list, and was left out on purpose.

Tests. `factoryList.test.mjs` and `gafferOutcome.test.mjs` cover the name on a running pipeline, the fallback name and
no field without a controller. `home-waiting.e2e.mjs` now has a controlled outcome and checks Home's working line.
`factory-controller.e2e.mjs` still passes.

Not checked. Light and dark and 390 px checked in the Factory list and Home; the Sessions page, the session header and
the sidebar were built and type-checked but not looked at. A very long connection name is cut with an ellipsis (its
tooltip has the whole name), as on the tightest board card.
