## FACTORY-AGENT-CONTROLLER-1: your own agent can run a Factory outcome in Gaffer's place (11 December 2026)

Why. An outside agent could already hand reet a plan and steer it over MCP, but Gaffer's model still reviewed every
stage. The person wants their own agent to take Gaffer's seat for an outcome while all the work still runs on their
machines with their crew. Design: `docs/superpowers/specs/2026-12-11-factory-agent-controller-design.md`; plan:
`docs/superpowers/plans/2026-12-11-factory-agent-controller.md`.

What changed.

- A per-connection switch, **May control Factory outcomes** (`control_factory` on `mcp_connections`), beside the other
  three Factory switches under Account → MCP access. Making a connection read-only turns it off.
- `reet_start_outcome` (and `reet_check_work_order`) take `control: true`, gated by the switch and refused together with
  automation, `reports_by_itself` and YOLO. The outcome records the connection as its controller. Reads show
  `decisions_by: "agent"`, `controller {name, last_acted_at}` and, on a pipeline waiting on it, `needs_controller`.
  `reet_move_pipeline_on` takes `summary`, the handover for the next stage. The `confirm` rule now ends "or to steer an
  outcome this connection controls". Merges stay the person's.
- When a stage stops, a controlled outcome waits on its controller instead of calling Gaffer's model. After 30 minutes
  with no call from the controller the pipeline goes to Waiting for you with **Take control** and **Copy controller
  prompt**; the agent keeps the seat until the person takes it. A revoked, paused, expired or read-only connection
  drops control.
- Gaffer does not review a controlled stage, so `handover_stage` on the stage in hand of a pipeline waiting on its
  controller adds `agent_reply`, the working agent's latest reply. A goal brought to the person because its controller
  went quiet stays with them until the controller acts or the person takes control; unjudged progress does not
  release it. `loop.md` also wakes on `gaffer-goal-held` and `gaffer-pipeline-waiting-delivery` for a connection that
  may answer and decide.
- **Take control** in the Factory page (**I'll decide** or **Gaffer decides**). YOLO is refused while an agent controls
  the outcome ("Take control first: your agent controls this outcome.").
- Builtin skill `factory-controller` (`SKILL.md`, `loop.md`), served at `/eyupio/factory-controller`.
- Factory page: the **With your agent** chip, a **Controlled by <name>** line, a **What <name> did** row, and the
  **Let your agent run it** route in New Factory outcome.
- Docs: `docs/factory.md` ("Let your own agent run it") and `docs/mcp.md` (the switch, `control`, `summary`, the read
  fields and the `confirm` exception).

Tests. Each task added its own: the store and MCP access API tests (switch, read-only reset, session-kind refusal), the
start and read tests in `internal/api`, the goal review tests in `internal/gaffer`, web unit tests and
`web/tests/factory-controller.e2e.mjs`. The whole Go suite and `npm run check` were run once at the end.

Not checked. No live agent or real machines drove an outcome end to end; one connection shared by the controller and a
working agent cannot be told apart, which the switch's wording warns about.
