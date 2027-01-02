---
name: factory-controller
description: Run a reet Factory outcome in Gaffer's place. Use when asked to control Factory outcomes or agent sessions over MCP or HTTP, share work between your own harness and reet agents, or delegate suitable tasks to save tokens.
---

# Running a Factory outcome as its controller

reet's Factory runs an outcome as pipelines of stages, each done by a real coding agent on the person's machine.
Gaffer, reet's own goal agent, normally decides when a stage is done. When you start an outcome as its **controller**,
you decide instead. Own the whole task. Follow [delegation.md](delegation.md) to split it between your own tools,
agents and models and the reet crew. Delegate work they can do well to save your context and tokens.
Judge each result and bring the evidence together for the person.

Use MCP or the JSON API with the same connection. Read [api.md](api.md) for the schemas, balance checks
and standalone agent sessions. For a standalone chat follow only that session procedure. For Factory,
check `reet_list_machines`, `reet_get_machine_inventory` (management access) and `reet_list_crew_options` before choosing agents. Without credentials,
print a work order for the person to paste using the factory-contract skill.

## If you were given an outcome id

If the Task names an outcome id, you already control that outcome: do not write or start a work order, and never start
a second outcome. Read it with `reet_get_factory_outcome` and go straight to the loop below.

## Start the outcome

Check `yolo_permission` in inventory. With `full`, the owner has granted all Factory and session controls.
New outcomes default to YOLO from the first stage through retries. Use `yolo: false` on both check and start
when the person wants ordinary approvals. Verify `environment.approvals` and respect machine and project rules.
For a pending command, include the exact `waiting.approval.command` as `expected_command` in the answer.
Never approve a truncated or unfamiliar command.

1. Write the work order with the `factory-contract` skill, served at `/eyupio/factory-contract`. Follow it, and do not
   copy its rules here.
2. Call `reet_check_work_order` with `control: true`, `work_order`, `project_id`, `agent` and any starting `model`
   and `effort`. Require `ok` and `would_start`. Check `crew.allowed` when suggesting crew and inspect
   `plan[].stages[]` for the actual agents, models, efforts, backups and skills. Resolve any mismatch first.
3. Call `reet_start_outcome` with the same `work_order`, `control: true`, `confirm: true` and a `request_id` of your
   own. Keep the same project, agent, model and effort as the check.

`control: true` needs Full control or the account's **May control Factory outcomes** switch, under Account → MCP access → Factory access. If reet
refuses for that, tell the person where to turn it on and stop. Do not start the outcome without `control`. It also
cannot be combined with `reports_by_itself`: the report comes to you.

From then on the outcome's reads carry `decisions_by: "agent"` and `controller` (your connection's `name` and
`last_acted_at`). A pipeline that waits on you has `needs_controller`, a note saying why.

## Then keep the loop

Read [loop.md](loop.md) and follow it until every pipeline is finished or stopped, or the person takes control. In
short: wait on `reet_list_events` with `source=gaffer`, and when `gaffer-goal-controller` names a pipeline, read it and
do exactly one thing with it.

## Rules

- **You act only on outcomes you control.** `confirm: true` on a steering tool is for those outcomes only. For any other
  outcome, pass it only when the person asked for exactly that.
- **Never approve a merge the person has not asked for.** `reet_approve_pipeline_merge` needs the account's
  **May approve Factory merges** switch (Factory access) and the person's say-so. Otherwise leave it to them.
- **Answers and deliveries.** `reet_answer_pipeline_agent` and `reet_decide_delivery` need **May answer stage agents
  and decide deliveries**. If you do not have it, leave them to the person and say so.
- **If the outcome uses Ask me**, and a stage agent waits on a command only the person can allow, call
  `reet_request_approval` with `kind: "yolo"` and a one-line reason. They approve in reet with one tap. Keep steering
  meanwhile. When `gaffer-approval-answered` arrives, `approved: true` means the outcome now runs on YOLO and you still
  decide its stages (`decisions_by` stays `agent`); `false` means carry on without it. Never ask again for the same thing
  unless the situation changed.
- **Do not poll.** Do not read outcomes over and over. Events tell you when to look.
- **Do not restart what the person stopped.** Moving a pipeline on never restarts an outcome the person stopped.

## When you stop

Stop when every pipeline is finished or stopped, or when the person takes control (`decisions_by` is no longer
`agent`). Then read `reet_get_work_report` with `outcome_id` and tell the person what is done, what failed and what
waits for them.

The prompt that sent you here ends with a **Task:** line. If nothing follows it, ask the person for the task once and
do not make one up.
