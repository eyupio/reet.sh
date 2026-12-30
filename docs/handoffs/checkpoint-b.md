# Foundation checkpoint B: the start matrix under failure

The checkpoint at the end of stage 3 in [the roadmap](../roadmap.md). It replays the start routes of
[start-matrix.md](start-matrix.md) with the seven failures a start meets, after the 3B slices moved every session start onto one
resolution (`resolveSessionStart`, `internal/api/start_resolution.go`).

Run on 19 December 2026, on fixtures: a recording machine that answers every create, and no real agent, provider, VM or person.

## Targets

| Target | Result |
| --- | --- |
| Zero unexplained differences | Met. Every route refuses or proceeds for a stated reason. The differences left are listed below with their reason. |
| Zero duplicate launches on retry | Met. Each route retried with the same request launches once (`TestCheckpointLostResponse`). |
| Zero silent weakening of isolation or approval | Met. No create in any case was sent with approvals off or folder trust given, and no microVM work started on the host. |

## The matrix

Routes: **SA** Start an agent (`POST /api/v2/terminal/sessions`), **G** Gaffer's `reet_start_agent_session`, **NF** New Factory
outcome (`/outcomes/check` and `POST /outcomes`, and the stage launches that follow), **MCP** `reet_check_work_order` and
`reet_start_outcome`.

| Failure | SA | G | NF | MCP | Test |
| --- | --- | --- | --- | --- | --- |
| Unavailable worker (an agent the machine does not offer) | Refused, nothing sent | Refused: "cannot start a claude chat" | 422 `agent_unavailable` before saving | Refused before saving | `TestCheckpointUnavailableWorker`, `TestStartMatrixUnavailableAgent`, `TestStartMatrixCrewAgentUnavailable` |
| Denied crew choice | n/a (no crew) | n/a | Applies the suggestion: the person chose it | Without the connection's switch: not applied, the check marks the stage `changed` and still says `would_start`. With the switch: a crew the machine cannot run is refused, "Nothing was started" | `TestCheckpointDeniedCrewChoice` |
| Missing VM (destroyed) | 409 `vm_destroyed` | Refused: the VM was destroyed | Stage refused with the reason | Same as NF | `TestNothingStartsOnADestroyedVM`, `TestGafferCannotStartOnADestroyedVM`, `TestAFactoryStageCannotStartOnADestroyedVM` |
| Missing VM (a microVM pipeline with none ready) | n/a | n/a | Pipeline fails "Not started", never on the host; an add is checked for VM room before saving | Same as NF | `TestAPipelineWithoutItsVMNeverStartsOnTheMachine`, `TestPipelinesAddedToAVMOutcomeNeedRoomFirst` |
| Untrusted folder | 409 `acp_trust_required` | Refused: "Only the user can trust it" | Outcome saved; its first stage is refused by the machine the same way | Same as NF | `TestCheckpointUntrustedFolder` |
| Changed project (removed after the check) | New start 404; a resend of a start already recorded answers its session | n/a (G takes a folder, not a project) | 422 "Choose a project on this account." | Refused, "Nothing was started" | `TestCheckpointChangedProject` |
| Expired permission | n/a (sign-in) | A tool switched off: "That tool is switched off for Gaffer."; a request left too long is not run on approval | n/a (sign-in) | A connection without management access is refused | `TestCheckpointExpiredPermission`, `TestAToolRequestLeftTooLongIsNotRunOnApproval` |
| Lost response | Retry answers the same session | Retry in the same turn answers it (`already_started`) | Retry answers the same outcome | Retry answers the same outcome | `TestCheckpointLostResponse` |

## Differences left, and why

- **Folder trust is refused at once for a session, at launch for an outcome.** Only the machine knows a folder has plugins that would
  run, so SA and G learn it from the create and refuse in the answer. A Factory outcome is saved first and its stage launch is refused
  the same way, with the reason on the pipeline. No route asks for trust itself: trust stays the person's to give.
- **A removed project reads differently on MCP.** It says the work order's project is not the project given, where NF says to choose a
  project on this account. Both refuse before saving. The MCP words could name the removal; that is wording, not behaviour.
- **A crew suggestion is applied by NF and not by MCP without the switch.** By design: the person picks the crew in New Factory outcome,
  and a connection may choose one only when they allow it (`Choose crew`). The MCP check now marks the stage it would have changed.
- **A machine without session MCP starts a Factory stage without reet's skill tools** (finding 11 of start-matrix.md). This is the
  defined behaviour, written in `sessionMCPFor`: the two skill-lookup tools are given only when the machine negotiated session MCP,
  MCP access is on and the controller's origin is HTTPS. The stage's skills still reach the worker in its prompt, so nothing the person
  chose is lost, and the stage's approvals and isolation are unchanged.

## Stage 2 browser suites

Re-run against a fresh build with every 3B slice, on a preview server: all passed, first try.

| Suite | Result |
| --- | --- |
| `first-session` | Passed (90 s) |
| `workbench` | Passed (19 s) |
| `work-order` | Passed (68 s) |
| `factory-controller` | Passed (10 s) |
| `home-results` | Passed (3 s) |
| `compact-work-items` | Passed (13 s) |
| `session-board` | Passed (26 s) |
| `home-waiting` | Passed (30 s) |

## Not covered

- No real agent, machine, provider or VM. The recording machine answers every create, so a refusal after a real launch is not seen.
- No person used these routes; the stage 2 observation and checkpoint A still wait for real people.
- Templates, pathways and Desk panes were not replayed; they end in the routes above.
- Unattended execution was not expanded.
