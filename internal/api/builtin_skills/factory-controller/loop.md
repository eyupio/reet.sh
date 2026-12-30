# The controller loop

Repeat until every pipeline of your outcome is finished or stopped, or the person takes control.

## Wait for an event

Call `reet_list_events` with `source=gaffer` and the `after` cursor from your last call (none on the first). Keep the
cursor it returns. Do not poll `reet_list_factory` or `reet_get_factory_outcome` to see what changed: read an outcome
only when an event names it.

The event you act on is `gaffer-goal-controller`. It arrives when a stage starts waiting on you. If the connection may
answer stage agents and decide deliveries, also act on `gaffer-goal-held` (a stage agent waits for an approval or an
answer) and `gaffer-pipeline-waiting-delivery` (a delivery waits for a decision) for your outcome. Other events are
news: note them, and carry on.

## Read the pipeline

1. `reet_get_factory_outcome` with `outcome_id` and `pipeline`. The pipeline's `needs_controller` says why it waits.
2. `reet_get_factory_outcome` with `pipeline` and `handover_stage`, the stage in hand. While the stage waits on you it
   has no handover yet: `agent_reply` is the working agent's latest reply (its end, if `start_omitted`). Earlier
   stages' handovers come whole, where a read of the outcome clips them.

Judge the agent's reply and the handovers against the pipeline's brief and criteria, not against how much the agent
wrote.

## Do exactly one thing

| The stage is | Call |
| --- | --- |
| Done, and the next can start from it | `reet_move_pipeline_on` with `summary`, `confirm: true` |
| Not good enough, and the work must be redone | `reet_send_pipeline_back` with the reason, `confirm: true` |
| Close, or the agent needs a nudge or a fact | `reet_tell_pipeline_agent` with `text`, a `request_id`, `confirm: true` |

- `summary` is up to 600 bytes and becomes the next stage's handover. Write what it needs to start: what was done,
  where it is, and what to watch. Do not write praise.
- A send back or a tell names what is wrong and what right looks like, so the agent can act without asking.
- Each call also needs `outcome_id` and `pipeline`, and these:
  - `reet_move_pipeline_on`: `stage`, the stage you read as in hand, and at one part of a split stage `part`, the
    `part_in_hand` you read.
  - `reet_send_pipeline_back`: `stage` (the one in hand, or an earlier one to redo), and `seen_updated_at`, the
    pipeline's `updated_at` from your read. If it has changed since, read it again.
  - `reet_tell_pipeline_agent`: a `request_id` of 32 lowercase hex characters. Keep it when you retry.
- A tell is refused while a pipeline waits at Ready to merge or in its delivery review. A pipeline in its delivery
  review is sent back with `reet_decide_delivery` (decision `send_back`), not `reet_send_pipeline_back`.
- A pipeline whose `needs` says its merge has waited over an hour is held by GitHub, and still merges by itself if that
  ends. Tell the person what it waits for. Send it back only if they ask. No event marks the hour: if a merge was
  approved and nothing has come for it since, read the outcome once after about an hour.
- `reet_retry_pipeline` also counts as acting. It is only for a pipeline that is stopped or failed, and needs no
  `confirm`. A pipeline whose `needs` says it is not sure it started is checked with `reet_check_pipeline_launch`
  first (no `confirm`, also acting): retry is refused until then. If the machine has not answered, leave it and check
  again later.
- A pipeline that is `unfollowed` while its `session_state` (in `reet_get_factory_outcome`) is `running` is not
  followed, and its worker still runs. Following it again is `reet_retry_pipeline`. Stopping its worker is
  `reet_stop_pipeline_worker`, with a `request_id`, `confirm: true` and the account's **May stop Factory workers**
  switch; use it only when the person asked to stop that worker.
- `reet_set_pipeline_stage` also counts as acting. It changes the agent, model and effort of a stage that has not
  started, and needs the account's **May choose the crew for Factory work** switch. Use it only when a stage should
  run on a different agent.
- Pass `confirm: true` for the others on your own outcome only.

If an agent waits for an answer, or a delivery waits for a decision, use `reet_answer_pipeline_agent` (with what the
pipeline's `waiting` shows) or `reet_decide_delivery` (with its `delivery_review`) only if the connection may. Otherwise leave it, and say in your reply that it waits for the
person.

## Time and the person

- After 30 quiet minutes with nothing from you, the stage goes to the person. Act on a `gaffer-goal-controller` event
  soon, and do not leave it while you wait for something else.
- A `gaffer-approval-answered` event is the person's answer to `reet_request_approval`; it does not hand you or take away control.
- The person can take control back at any time. When `decisions_by` is no longer `agent`, stop steering that outcome.
  Do not try to take it back.
- A pipeline the person stopped stays stopped. Moving it on does not restart it, so do not try.

## At the end

When every pipeline is finished or stopped, call `reet_get_work_report` with `outcome_id` and report to the person.
