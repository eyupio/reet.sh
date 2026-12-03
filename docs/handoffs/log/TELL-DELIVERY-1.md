## TELL-DELIVERY-1: a Tell is delivered, not removed (3 December 2026)

Why. Live on dev.reet.sh, `reet_tell_pipeline_agent` answered `applied: true` and the message then read `removed` with
"Worker messaging permission no longer allows delivery". The agent never received the instruction. The Factory page's
"Tell the agent" makes the same call, and so does Gaffer's own decision to tell a stage something, so all three were
affected.

Cause. `TellPipelineAgentAsSeen` queues the message under the Gaffer conversation's worker grant with no model turn. The
delivery check for a Gaffer message (`workerDelivery`, `internal/store/store_worker_messages.go`) looked that turn up in
`gaffer_turns`, found no row (`sql: no rows`) and refused, so the queue removed the message.

What changed. `workerDelivery` skips the goal-turn check when the message carries no turn, because there is no model
turn to check. The grant check before it still applies. A message sent from a model turn is checked as before.

Checked.

- `TestAnInstructionWithNoModelTurnIsDelivered` failed with `sql: no rows` before the change and passes after it.
- The Go packages `gaffer`, `store`, `terminalbroker` and `api` pass.

Not checked.

- Not tried against dev.reet.sh, which runs the controller from before this change.
- `applied: true` is still worked out while the message is `queued`, and the browser notice ("Your instruction is with
  the agent") does not read the message again. A message removed later for another reason (a revoked grant, say) still
  shows as sent there.

Left for later. Showing the receipt state on the Factory page after a Tell.

Also. The earlier entry CREW-LIST-SIGN-IN-1 says the crew list fix was not tried live. It has since been: dev.reet.sh
lists five agents, with Claude Code and OpenCode marked `sign_in_not_found`, and a dry run naming `claude/high` passed.
