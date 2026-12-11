# The controller loop

Repeat until every pipeline of your outcome is finished or stopped, or the person takes control.

## Wait for an event

Call `reet_list_events` with `source=gaffer` and the `after` cursor from your last call (none on the first). Keep the
cursor it returns. Do not poll `reet_list_factory` or `reet_get_factory_outcome` to see what changed: read an outcome
only when an event names it.

The event you act on is `gaffer-goal-controller`. It arrives when a stage starts waiting on you. Other events are
news: note them, and carry on.

## Read the pipeline

1. `reet_get_factory_outcome` with `outcome_id` and `pipeline`. The pipeline's `needs_controller` says why it waits.
2. `reet_get_factory_outcome` with `pipeline` and `handover_stage`, the stage in hand: its whole handover, which a read
   of the outcome clips.

Judge the handover against the pipeline's brief and criteria, not against how much the agent wrote.

## Do exactly one thing

| The stage is | Call |
| --- | --- |
| Done, and the next can start from it | `reet_move_pipeline_on` with `summary`, `confirm: true` |
| Not good enough, and the work must be redone | `reet_send_pipeline_back` with the reason, `confirm: true` |
| Close, or the agent needs a nudge or a fact | `reet_tell_pipeline_agent` with `text`, a `request_id`, `confirm: true` |

- `summary` is up to 600 bytes and becomes the next stage's handover. Write what it needs to start: what was done,
  where it is, and what to watch. Do not write praise.
- A send back or a tell names what is wrong and what right looks like, so the agent can act without asking.
- `reet_retry_pipeline` and `reet_set_pipeline_stage` also count as acting, for a failed pipeline or a stage you choose
  yourself. Use them only when a stage failed or is in the wrong place.
- Pass `confirm: true` for these on your own outcome only.

If an agent waits for an answer, or a delivery waits for a decision, use `reet_answer_pipeline_agent` or
`reet_decide_delivery` only if the connection may. Otherwise leave it, and say in your reply that it waits for the
person.

## Time and the person

- After 30 quiet minutes with nothing from you, the stage goes to the person. Act on a `gaffer-goal-controller` event
  soon, and do not leave it while you wait for something else.
- The person can take control back at any time. When `decisions_by` is no longer `agent`, stop steering that outcome.
  Do not try to take it back.
- A pipeline the person stopped stays stopped. Moving it on does not restart it, so do not try.

## At the end

When every pipeline is finished or stopped, call `reet_get_work_report` with `outcome_id` and report to the person.
