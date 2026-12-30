## CREW-CHECK-3B: a crew agent the machine does not have is refused before the start (29 December 2026)

A stage that names no agent takes its tier's from the saved crew when the plan is resolved (`outcomePieces`), after the only
check of the agents an outcome names (`outcomeAgentMissing`). So a start whose crew was not on the project's machine was
saved, and failed only when that stage launched.

- **The rule** is `agentsOnMachine` (`internal/gaffer/outcome_balance.go`). It judges the finished plan's first choices with
  the launch's own test (`Capabilities.ChatAgent`). `planOutcome` and `addPipelinesOnce` call it, so every check, start, add
  and template launch over HTTP and MCP gives this rule's sentence for a crew's or a pathway's agent and saves nothing.
  HTTP answers `422 agent_unavailable`, field `agent`.
- **The owner's choices** (29 December 2026): refuse, not fall back to the outcome's own agent; and leave a machine that is
  away alone, so its work waits as before.
- **Taken from the page's own rule**, not asked: a missing first choice is refused though its backup is there, and a missing
  backup holds nothing.
- `outcomeAgentMissing` (HTTP, field `tool`) and the MCP start's check of its own `agent` stay, so an agent the start names is
  still judged on an away machine's last report, as before.
- The reason comes from the machine's own description: for Claude Code and Codex it names the chat adapter that is missing
  or too old, which is not the agent itself.
- A machine that says it has no agent at all (`ACP` false with descriptors) is judged. One that never sent any is not.
- An agent whose chat the account has turned off is said to be that, with the switch to use.
- A pipeline in a microVM is not judged on the machine's agents.
- **Add pipelines** (`AddPipelines.svelte`) now names, counts and sends the Verify stage its criteria add, on the dialog's
  Heavy worker, as New Factory outcome does since [VERIFY-CREW-4C](VERIFY-CREW-4C.md). Without this a person could be
  refused for a stage the dialog never showed.
- Eight `internal/gaffer` tests planned stages on agents their fixture machine did not report. The fixture reports them now
  (`alsoRuns`); no assertion changed.

**MicroVM code touched:** none.

**Checked:** the seven new Go tests fail with the two calls taken out (`go test -overlay`). `gaffer-factory` covers Add
pipelines at 1440 px in both themes and at 390 px. The runs are listed in the pull request. All on fixtures.

**Not checked:** real agents and machines, a physical phone, a screen reader.

**Known gaps**
- Later changes can still put a stage on a missing agent, and are refused at that stage's launch: balancing and the switch
  after a usage limit onto a missing backup (`balanceStage`, `recoverPipelineWorker`), a send-back that raises a stage's
  tier (`raiseTier`), and an edit of a stage on the page (`outcome_stage_edit.go`).
- A connected machine does not report an agent installed by hand until reet's agent there restarts. The refusal says so.
- With a pathway, the Verify stage criteria add is not shown beforehand, so its refusal comes after Approve or Add.
- New Factory outcome's live check, used as Add pipelines' skills list, judges microVMs by its own switch and not by the
  outcome being added to, so it can disagree with the add.
- When a start over MCP would take microVMs but there is no room, the refusal does not mention the room.
