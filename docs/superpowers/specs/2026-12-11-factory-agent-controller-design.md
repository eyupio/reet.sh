# Factory outcomes controlled by your own agent

Date: 2026-12-11. Status: draft for approval.

## Intent

Today an outside agent can hand reet a plan (a work order, through the `factory-contract` skill) and nudge a running
outcome over MCP, but Gaffer stays in charge: Gaffer's model reviews every stage, writes every handover and takes the
decisions when the person gives them away. The person wants their own agent (Claude Code, Codex, any MCP client) to
take Gaffer's seat for an outcome: it decides when a stage is done, sends work back, tells the working agent things and
decides deliveries. It has "more skin in the game" than a work order's author.

It does **none of the work**. Every stage still runs as an ordinary agent session on one of the person's machines, with
the crew, models and effort reet chooses. The controller only steers. In reet the person sees that the outcome is
driven from outside, by which connection, what it has done and when it last acted, and can take the seat back.

## Goals

- An MCP connection the person allowed can start an outcome **as its controller**. For that outcome Gaffer's model is
  never called.
- When a stage's working agent stops (its turn ended with new progress), reet tells the controller through the event
  feed it already offers, and waits for the controller.
- The controller drives with the tools that already exist, plus a handover summary on move-on.
- The Factory page shows the controller, its last action and what waits on it; the person can take control back.
- If the controller goes quiet for 30 minutes while a stage waits on it, the pipeline moves into **Waiting for you**.
- A new hosted skill, `factory-controller`, briefs the agent on the role, and New Factory outcome offers a prompt
  that kicks it off.

## Non-goals

- No new way to run work: no stage runs on the controller's machine, and the controller never gets a shell or session
  on a reet machine.
- No Gaffer review "as well". An agent-controlled outcome spends nothing on Gaffer's provider.
- Working with no Gaffer provider (declined for now: a wide change).
- Handing an outcome you started in reet over to an agent. The agent starts what it controls. (Possible later.)
- Changing who may approve a merge, answer stage agents or decide deliveries: those keep their own switches.

## Anti-goals (a failure even if it works)

- The controller can make reet do something the person did not allow: YOLO, folder trust, merging by itself,
  unapproved merges. An agent-controlled outcome starts exactly as an MCP start does now: ordinary approvals, no YOLO,
  no folder trust, stops at Ready to merge.
- An outcome silently stalls because the controller's chat ended. The quiet flag exists for this.
- The person cannot tell, from the page, that Gaffer is not the one in charge.

## Constraints

- House rules in `AGENTS.md`: British spelling, plain words, design tokens only, the product's own marks, 44 px touch
  targets, light and dark, 390 px and desktop; a handoff entry and a changelog fragment.
- A new column on MCP connections follows the existing `ApproveMerges` / `ChooseCrew` / `FactoryDecisions` pattern
  (`internal/store/store_mcp.go`, `internal/api/mcp_access.go`); making a connection read-only turns it off.
- Every Factory MCP tool is the Factory page's own call under the same rules, recorded in Activity with the
  connection's name. That holds for the new pieces.

## Approaches

- **A. An "agent" decider on the outcome (chosen).** The outcome records the controlling connection. Stages keep their
  Gaffer goals (budgets, Waiting for you, handovers and stage states all hang off them) but the goal never starts a
  Gaffer turn; where it would, it waits on the controller and posts an event. Smallest change; the page and the
  existing tools keep working.
- **B. No goals for these stages.** Handover, budgets, needs-you and stage dots all read the goal, so they would be
  rebuilt around MCP calls. Wide blast radius on the Factory page.
- **C. An "outside" Gaffer provider.** Gaffer's review loop sends its review request to the agent and waits for an
  answer. Reuses the loop whole, but the agent must answer on reet's clock in Gaffer's format: fragile for a chat that
  comes and goes, and it makes the agent Gaffer's servant, not its replacement.

The person chose A, and chose that the agent replaces Gaffer entirely (B and C's "Gaffer still reviews" variant was
declined), that the agent starts and owns the outcome behind a new per-connection switch, and that a quiet controller
is flagged to the person rather than replaced.

## Design

### Who controls an outcome

- `store.GafferOutcome` gains `ControllerID int64` (the MCP connection id; 0 means none) and, for display,
  `ControllerName` is read from the connection, not copied. `decisions_by` in MCP reads becomes `agent` when
  `ControllerID != 0`, alongside the existing `you` and `gaffer`. `Automation` (Gaffer decides) is false on such an
  outcome; the two cannot both be set.
- A new connection switch **May control Factory outcomes** (`ControlFactory bool`), off until the person turns it on,
  beside the other three under Account → MCP access. Wording on the page says plainly: "Lets this agent start Factory
  outcomes it then runs in Gaffer's place: it decides when each stage is done, sends work back and tells the working
  agent. Work still runs on your machines with your crew. Merges and delivery decisions keep their own switches.
  Give it a connection of its own: an agent on your machines that shares this connection could steer its own stage."
- The controller is identified by its connection id, as **May approve Factory merges** already is (the person chose
  this over a per-outcome token). A stage agent sharing that connection cannot be told apart; the warning above is the
  mitigation.
- Turning the switch on and starting with `control: true` is the person's consent to that outcome's steering. The
  `confirm: true` rule stays in the tools; its wording ("only when the user has asked for exactly this") gains one
  exception, the outcome a connection controls, and the skill tells the controller to pass `confirm: true` there.
  Merge approval is never covered by this.
- A controlled outcome still needs an enabled default Gaffer provider, and its stages stay pinned to it exactly as now
  (the person chose this). The provider is simply never called while the agent controls the outcome; it is what
  **Gaffer decides** falls back on.
- `reet_start_outcome` and its work-order path take `control: true`. With it, the connection must have
  `ControlFactory`, or the start is refused and nothing starts. Without the switch the refusal names it.
- Other Gaffer model calls on a controlled outcome: `reports_by_itself` (AutoReport) is refused on a control start;
  **Ask Gaffer for a report** stays, as an explicit ask by the person or any connection that uses credits as today;
  setting a stage to Gaffer decides (`stageAutomation`, YOLO mode) on the page is refused while the agent controls the
  outcome, with "Take control first". (My calls.)
- Only the controlling connection gets the controller's extra behaviour (see below); other connections keep their
  usual rights on the outcome. If the controlling connection is revoked, paused, expired or made read-only (expiry is checked lazily in `reviewGoal` when
  a stage would wait on the controller, so no sweep is needed; my call), the outcome falls
  back to **you** decide (`ControllerID` cleared), recorded in History, and a pipeline waiting on the controller moves
  into Waiting for you.

### What a stage does when nobody reviews it

In `reviewGoal` (`internal/gaffer/goals.go`), every early exit stays as it is (worker waiting for an approval,
usage limit, session ended, budget used, worker busy, background work). At the one point where it would call
`s.startTurn` to have Gaffer's model review new progress, an outcome with a controller instead:

1. Records the goal as waiting on the controller: state stays `active`, note "Waiting for <connection name>: the
   working agent has stopped with new progress.", `LastSeq` advanced to the progress seen so the same progress is not
   announced twice, and a new audit action `gaffer-goal-controller` so `reet_list_events source=gaffer` carries it.
2. Is looked at again on the usual slow cadence (no model request is made).

The review budget (`UsedReviews`) does not count these; the stage's hours limit still applies. A controller action on
the pipeline (move on, send back, tell, answer, decide delivery) clears the wait.

`Decisions` that Gaffer would take when a stage stops (`outcome_decide.go`) are not taken: with a controller the
stopped-stage case is the controller's, announced the same way.

### The quiet controller

If a stage has waited on the controller for 30 minutes with no tool call from that connection on that outcome, the
goal moves to `needs_user` with the note "<connection name> has not acted for 30 minutes. Take control, or wake your
agent with the controller prompt." The pipeline then shows in Waiting for you like any `needs_user` goal. The
controller keeps the seat; its next action on the pipeline puts the goal back to waiting on it. "Last acted" is a
`ControllerSeenAt` on the outcome, touched by any Factory tool call from the controlling connection that names the
outcome (reads included, so an agent that is watching is not flagged).

### Tool changes

- `reet_move_pipeline_on` takes optional `summary` (up to 600 bytes, as the person's note is clipped now). For the
  controller it becomes the handover the next stage starts from: "<connection name>, controlling this outcome, moved
  it on. Its handover: …". `movePipelineOn` gains a `by` value `controller` for this wording.
- `reet_take_outcome_control` is **not** added: control is taken back only by the person in reet.
- `reet_get_factory_outcome` and `reet_list_factory` carry `decisions_by: agent`, `controller` (`name`,
  `last_acted_at`) and, on a pipeline waiting on it, `needs_controller` with the goal's note. A controller reading its
  own outcome sees `needs_controller` as the thing to act on; the person's `needs` is unchanged.

### Taking control back (in reet)

The outcome's **⋯** menu and the controller row (below) offer **Take control**, with a choice of **I'll decide** or
**Gaffer decides** (its pinned provider must still be enabled; if not, that choice says why and is not offered). It clears `ControllerID`, sets
`Automation` accordingly, records it in History and wakes the goals so Gaffer reviews (or the person is asked) from
where the stage is. One REST call, `POST /api/v2/gaffer/outcomes/{id}/control`.

### The Factory page (designed with the impeccable skill during implementation)

- List item: the status chip for a pipeline waiting on the controller reads **With your agent** (not a "waiting for
  you" colour); its caption names the connection: "Code · waiting on Claude Code".
- Detail: a **Controlled by <connection>** line under the outcome title, with "last acted 4 min ago" and **Take
  control**. The **What Gaffer decided** row becomes **What <connection> did**: the connection's actions on this
  outcome from History, newest first.
- Quiet flag: an ordinary Waiting for you item, reason "<connection> has not acted for 30 minutes", filled button
  **Take control**, link **Copy controller prompt**.
- Account → MCP access: the new switch, in the same row style as the other three.

### The skill and the kick-off

- `internal/api/builtin_skills/factory-controller/` with `SKILL.md` and topic files, served automatically at
  `/eyupio/factory-controller` like `factory-contract`. It tells the agent: you are the controller, you do no work
  yourself; start with `reet_check_work_order` then `reet_start_outcome` with `control: true`; watch
  `reet_list_events source=gaffer` with its cursor instead of polling; on each `gaffer-goal-controller` event read the
  pipeline (`reet_get_factory_outcome`, `handover_stage`), then move on with a summary, send back with a reason, or
  tell the working agent; answer or decide deliveries only if allowed; never approve a merge you were not asked to;
  stay until every pipeline is finished or the person takes control. It reuses `factory-contract`'s work-order format
  by linking to it rather than copying it.
- New Factory outcome gets a third route beside **Ask Gaffer for a plan** and **Bring a plan from your agent**:
  **Let your agent run it**. It shows the controller prompt to copy (the `npx skills use` line for
  `factory-controller`, the same Context and Crew blocks as the work-order prompt, an empty **Task:** line) and, when
  no connection has the switch on, a line linking to Account → MCP access to turn it on. It reuses the work-order
  prompt builder in `web/src/lib/gafferOutcome.ts`.

## Tests (the builder chooses where; each is one small case)

- A start with `control: true` without the switch is refused and starts nothing; with it, the outcome has the
  controller and `decisions_by: agent`.
- A stage with new progress on a controlled outcome makes no Gaffer turn and emits `gaffer-goal-controller` once.
- 30 minutes quiet moves the goal to `needs_user`; a controller read clears the clock; a controller move-on puts it
  back.
- Move-on `summary` reaches the next stage's handover.
- Revoking or making the connection read-only clears the controller and flags waiting pipelines.
- Take control (you / Gaffer) clears the controller and wakes the goals.
- The `factory-controller` skill is served at its address (extend `builtin_skills_test.go`).

## Left to the builder

- Exact column migration, event payload shape and where `ControllerSeenAt` is touched in `gaffer_factory_mcp.go`.
- Copy for the new UI strings, within the voice guide (`docs/voice-and-copy.md`).
- Whether the quiet threshold is a constant (my call: a constant, 30 minutes).
- Docs: a section in `docs/factory.md` and the tool changes in `docs/mcp.md`.
