# Start matrix: how each route resolves the same request

Stage 3A of [the roadmap](../roadmap.md). The same request was sent through every route that can start it, in
`internal/api/start_matrix_test.go`. Each test captures what the route resolved, what the Factory loop asked the starter for, and the
`terminalproto.Create` the machine received. Generated IDs, times and terminal size are left out of the comparison. The tests pass on
current behaviour. Each difference below is pinned in a `want*` list or an assertion marked "recorded". A slice that changes a route
updates its entry and the test in the same pull request.

The fixture is one account with one machine. The machine runs OpenCode chats, takes start options, makes worktrees and has fresh bases.
There is one git project, `billing`, at `/work/billing`, and a Gaffer provider. In the delivery and continuation runs the account has
starred `cheap/coder` at high effort as OpenCode's default and saved no crew.

## The three requests

| Request | Routes replayed | Test |
| --- | --- | --- |
| Direct session: OpenCode in `billing`, with a model, an effort and a prompt | Start an agent (`POST /api/v2/terminal/sessions`); Gaffer's own `reet_start_agent_session` | `TestStartMatrixDirectSession` |
| Two-stage delivery (code, review) with two criteria, and a crew line for the heavy tier | New Factory outcome (`/outcomes/check`, then `POST /outcomes`); MCP `reet_check_work_order` and `reet_start_outcome`, with the connection's crew switch off and on | `TestStartMatrixDelivery` |
| Continuation: one pipeline (code, review, one criterion) added to that outcome | New Factory outcome's add (`POST /outcomes/{id}/sessions`); MCP `reet_add_pipelines` with a `continues` work order | `TestStartMatrixContinuation` |

The HTTP Factory bodies are what `web/src/lib/GafferOutcome.svelte` (`planBody`) sends once it has read the work order. It applies the
crew suggestion in the browser (`workOrderCrew`) and sends the limits the person last used, which the dialog remembers in browser storage.
Desk, machine, project and backlog starts are all Start an agent's HTTP route with different bodies. Templates and pathways reach the
same create route as New Factory outcome. Neither was replayed separately.
`POST /api/v2/terminal/starts` takes Start an agent's body too and creates through the same function (`createFromLaunch`), once
the code is there ([Starts the server carries](../terminal-launch.md#starts-the-server-carries)). It was not replayed here.

## What matched

- The direct session's create was the same on both routes: agent, model, effort, folder, project, worktree, approvals, trust and
  prompt. Both routes recorded the session under the project (`isolateWorktree` links it by folder). What each route reserved is what
  the machine was sent.
- The delivery's first stage launched the same way on every route: `code` on OpenCode with the starred `cheap/coder` at high effort.
  The worktree was in `billing`, with ordinary approvals and no trust.
- The continuation added the same pipeline on both routes, launched it the same way and refused a second identical add. The added
  stages took the starred default.
- Retries: the same `requestId` on Start an agent, the same `requestId` on New Factory outcome and the same `request_id` on MCP each
  answered what they had already started. They made no second session or outcome.
- The MCP check said exactly what the MCP start then saved, stage by stage.

## Differences found

Each line gives the route, the difference, the evidence, and the slice that should resolve it. Nothing here was changed in 3A's
characterisation.

1. **Gaffer's tool launches twice on a retry.** `reet_start_agent_session` makes a fresh request ID on every call
   (`gaffer_start_session.go`), so a call whose answer was lost starts a second session. *Evidence:* `TestStartMatrixDirectSession`
   expects 3 creates for two retried starts. *Slice:* 3B, the Gaffer session route.
   *Resolved in RESOLVE-GAFFER-3B:* the tool keys its request on the Gaffer turn and its arguments, so a repeat in the same turn answers
   the session it started (`already_started`).
2. **Gaffer's tool applies no starred default.** With no model or effort named, it sends the agent's own default. Start an agent fills
   in the star in the browser, and a Factory stage gets it on the server (`presetStages`). *Evidence:* `TestStartMatrixDirectSession`.
   *Slice:* 3B (project and worker defaults first). *Resolved in RESOLVE-GAFFER-3B:* the tool fills a blank model and effort from the
   starred default and answers what it filled in (`applied`). Start an agent still leaves a blank as the browser sent it.
3. **MCP starts take fixed limits.** `reet_start_outcome` always saves 12 reviews and 24 hours (`mcpStartInput`). New Factory outcome
   sends the person's own limits, and those live only in browser storage, so the server has nothing to apply. *Evidence:*
   `wantDeliveryMCPDifferences` and `wantDeliveryCrewDifferences`. *Slice:* 3A-3 shows the effective limits; 3B decides where limits
   come from. *Shown in EFFECTIVE-PLAN-3A:* both checks now answer the limits the start takes; where they come from is still 3B. *Resolved in
   MCP-LIMITS-3B:* an MCP start takes the limits the person last started an outcome with in New Factory outcome, else 12 and 24; the
   check's `limits.from` says which.
4. **MCP ignores the work order's crew without the connection's switch.** New Factory outcome applies the suggestion. Over MCP the
   review then ran on the starred default instead of `deep/reviewer`. The check's note says so, but no field marks the stage as
   substituted. With the switch on, the crew matched. *Evidence:* `wantDeliveryMCPDifferences`. *Slice:* 3A-3 (flag ignored crew
   suggestions per stage). *Resolved in EFFECTIVE-PLAN-3A:* the MCP check marks such a stage with `requested` and `changed`.
5. **New Factory outcome's check shows only skills.** `POST /outcomes/check` answers each stage's skills. It resolves the agent, model,
   effort and backup (`DryRunOutcome`) but does not return them. The MCP check returns them. *Evidence:* the last assertion in
   `TestStartMatrixDelivery`. *Slice:* 3A-3. *Resolved in EFFECTIVE-PLAN-3A:* the check returns each stage's agent, model, effort and backups, and Confirm launch shows them.
6. **New Factory outcome's create does not check the machine can run the agent.** It saves an outcome for an agent the machine does not
   offer and leaves the refusal to the first launch. The MCP start refuses before saving. The dialog only offers the machine's agents,
   so this needs a client that is out of date or not the browser. *Evidence:* `TestStartMatrixUnavailableAgent`. *Slice:* 3B. *Resolved in FACTORY-AGENT-3B:* the check and the create
   answer `422 agent_unavailable` for the outcome's agent or a stage's, when the machine's report says it cannot run that chat. *Extended in CREW-CHECK-3B:* the agents a stage takes from the saved crew or a pathway are
   judged too, on every check, start and add (`TestStartMatrixCrewAgentUnavailable`).
7. **The MCP check passes work orders a start refuses.** It answers `ok: true` for a work order with `## Tell:` or `## Send back:`
   sections, and every MCP start or add refuses those (`mcpSteerRefusal`). `would_start` appears only with `agent` and `project_id`, and
   never for a `continues` order. *Evidence:* `mcpCheckWorkOrder`. *Slice:* 3A-2. *Resolved in MCP-START-DOC-3A:* the check now answers `would_start: false` with the start's own refusal.
8. **`factory-contract/mcp.md` omits `request_id`.** Its `reet_start_outcome` row leaves out `request_id`, which every start requires.
   *Slice:* 3A-2. *Resolved in MCP-START-DOC-3A.*
9. **Gaffer's tool and the Factory starter skip the destroyed-VM refusal.** Start an agent refuses a start on a destroyed VM with
   `vm_destroyed` (`goneVM`, `terminal.go`). Gaffer's tool and the Factory starter do not check: they fail later as an offline machine.
   *Evidence:* code reading. *Slice:* 3B.
   *Partly resolved in RESOLVE-GAFFER-3B:* Gaffer's tool already refused a destroyed VM, as a machine it could not find; it now says the
   VM was destroyed. The Factory starter is still to do. *Resolved in FACTORY-LAUNCH-3B:* the
   Factory starter refuses a destroyed VM with the reason, not as a machine that did not answer.
10. **MCP cannot ask for a microVM, and adding pipelines skips the VM check.** `reet_start_outcome` never sets `eachInVm`. No project
    setting requires a VM, so nothing is weakened today, but 3B must define it. `AddPipelines` runs no `vmRoom` check for an
    `eachInVm` outcome: VM capacity and the GitHub token are checked at the first launch, not before. The loop fails a pipeline whose VM
    cannot be made rather than starting it on the host (`prepareVM`). That relies on ordering in `runOutcomeSession`, not on an
    explicit guard. *Guard added in FACTORY-LAUNCH-3B:* `runOutcomeSession` fails a microVM pipeline with no ready VM before
    it launches anything. Without it, a pipeline with an unsure launch record and no VM started on the host. *Resolved in CONTINUE-VM-3B:* `AddPipelines` runs
    `vmRoom` for an each-in-a-VM outcome before saving. *Evidence:* code reading. *Slice:* 3B (never fall back to the host).
11. **A machine without session MCP drops it silently.** The broker removes a Factory stage's session MCP when the machine does not
    offer it (`CreateSessionReserved`). The stage starts without reet's tools and says nothing. *Evidence:* code reading. *Slice:* 3A-3
    (show it) or 3B. *Defined in checkpoint B:* this is the behaviour `sessionMCPFor` documents. The two
    skill-lookup tools need a machine that negotiated session MCP, MCP access on and an HTTPS origin; the stage's skills still reach the
    worker in its prompt, and its approvals and isolation are unchanged. See [checkpoint-b.md](checkpoint-b.md).

## Not covered

- No real agent, machine, provider or VM was used. Launches stop at the recording peer, which answers every create with Running.
- Browser-only resolution is described from the web client's code, not run. That covers starred defaults in Start an agent, the crew
  suggestion and remembered limits in New Factory outcome. Templates, pathways and Desk panes were not replayed.
- The failure cases are run in [checkpoint-b.md](checkpoint-b.md), after 3B.
