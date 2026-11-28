# Work orders and the crew: suggest what can run, report what ran

Date: 2026-11-28. Status: design, awaiting approval. Builds on `2026-11-28-factory-work-orders-design.md`.

## Intent

A work order can suggest who does the work (`crew:` per tier), but today the outside agent suggests blind, never
learns what ran, costs the person their backups, and cannot suggest at all over MCP. This makes the crew part of the
contract work in both directions, without taking the choice away from the person.

## Decided with the owner

All four parts are in scope: A, tell the agent what can run; B, report what ran; C, keep backups and allow a reason;
D, crew over MCP by permission, applied when the outcome starts, within limits.

## Goals

- A crew suggestion an outside agent writes is one the machine can run, because the agent was told what is there.
- The work report says, for each stage, what was chosen and what the machine applied.
- Taking a suggestion never silently removes a fallback the person had.
- Over MCP nothing changes for a connection the person has not switched on.

## Non-goals

- Per-stage agent choice in a work order. The crew stays per tier, as the plan review is.
- Telling an outside agent how much of a plan is left, or which account is signed in. Usage and identity stay in reet.
- Changing the saved crew from a work order, on any route.
- A waiting state for MCP-started outcomes (the owner chose apply within limits).

## Anti-goals

- A work order must not be able to start work on an agent the person is not signed in to or the machine cannot run by
  going over MCP where paste would have shown **Cannot start**.
- What is published about a machine goes only to the person (in a prompt they copy) or to their own connection. No
  public page gains anything about an account or machine.

## A. Tell the agent what can run

A **Crew you can suggest** block, built from what reet already holds for Launch readiness: for the project's machine,
each agent that can run a Factory chat there, the models its list holds (capped at 12 per agent, favourites first, with
`and N more` when cut), and the efforts it offers. Agents the machine reports as not signed in are left out; an agent
whose sign-in the machine does not report is listed as it is today in readiness, without comment.

- **Paste:** added to the Context block of **Copy prompt for an outside agent**, when a project is chosen and its
  machine has answered. When it has not, the block says so in one line and the agent is told to leave `crew` out.
- **MCP:** a new read, `reet_list_crew_options {project_id}`, answering the same list as data: `agents: [{tool, name,
  models: [], efforts: [], more_models}]`, plus `saved_tiers` (which tiers have a saved crew, names only). It needs the
  scope the other Factory reads need.
- The skill's `tiers-and-crew.md` tells the agent to suggest only from this list, and to leave `crew` out when it has
  none.

## B. Report what ran

Each stage line of the work report gains what was chosen and, once the machine has been asked, what was applied, from
fields the outcome already stores (`Tool`, `Model`, `Effort`, `ChoiceCheck`, `Applied*`, `ChoiceNote`, the balanced
fields):

```
- code / Streaming writer: done (heavy) · Claude Code · opus · high effort · applied
- review: in_progress (standard) · Codex · default model · not as chosen: the session is on low effort
- test: pending (light) · OpenCode
```

A stage that started on its backup adds `· on its backup: <why>` with the stored reason. Words are the ones the
Factory page uses. `work-report.md` in the skill is updated and stays tied to the golden file by its test.

## C. Keep backups, allow a reason, set tiers on follow-ups

- **Backups.** A suggested tier keeps the person's saved backups for that tier, except any that is the suggested first
  choice itself. A work order may name its own instead: `crew: heavy=claude/opus/high > codex > opencode` (up to the
  existing limit of backups, each `agent[/model[/effort]]`). Named backups replace the saved ones for that tier.
- **A reason.** `tiers: code=heavy (parses untrusted input), review=standard` and, for a part, `tier: heavy (…)`. The
  reason is one line of up to the existing limit for a tier's why, shown in the plan review where Gaffer's reason is
  shown, marked as the work order's.
- **Follow-ups.** `tiers:` and part tiers already work with `continues:`. `crew:` stays refused there: the added
  pipelines run on the crew the add flow resolves, as now. The refusal sentence says to use tiers.

The parser stays strict: an unknown agent, a tier twice, more backups than allowed, or an unclosed bracket is a
problem with its line.

## D. Crew over MCP, by permission

- A new per-connection switch under Account → MCP access, beside **May approve Factory merges**: **May choose the crew
  for Factory work**. Off by default. Stored as the merge switch is, set only by the account's owner in the browser.
- With it off, behaviour is exactly today's: `crew` is not applied and the answer's note says so, now adding that the
  owner can allow it for this connection.
- With it on, `reet_start_outcome` with a `work_order` that carries `crew` applies it to the stages of the tiers it
  names, for that outcome only. Before anything is saved, every suggested first choice and backup must be an agent the
  project's machine can run as a Factory chat and has not reported as signed out, and each model must be in the
  machine's list when the machine has one; otherwise the start is refused with the exact item and the list to choose
  from, and nothing is started. An effort the agent does not offer is refused the same way.
- `reet_check_work_order` gains optional `project_id`; with it, the check validates the crew against that machine and
  says whether this connection may apply it.
- The start is recorded in Activity with the connection's name and that it chose the crew. Every other MCP rule
  stands: `confirm: true`, never YOLO, never folder trust, every pipeline stops at Ready to merge, `request_id`.
- `reet_add_pipelines` never takes a crew (see C).

## Parts to build

1. Parser and types (`internal/gaffer/workorder.go`): crew backups, tier reasons; `WorkOrderMember` gains `Backups`;
   stages carry `TierWhy`.
2. Crew options (`internal/api`, new small file): one function building the list for a project's machine from stored
   capabilities, model lists and sign-ins; `GET /api/v2/gaffer/crew-options?project=` for the dialog and
   `reet_list_crew_options` for MCP.
3. Work report (`internal/gaffer/workreport.go`): the stage line.
4. MCP: the connection switch (store column, Account → MCP access UI, the existing pattern), crew validation and
   application on start, `project_id` on check.
5. Web: Context block; suggested backups and reasons in the plan review; keep saved backups; the MCP access switch.
6. Skill topics, `docs/factory.md`, `docs/mcp.md`, changelog fragment, handoff entry.

## Left to the builder

Exact report words per state (must be the Factory page's), the cap presentation for long model lists, where the reason
sits in the stage line of the plan review.

## Risks

- The grammar grows (`>` and brackets). Mitigation: strict parsing with lines, examples in the skill tied to tests.
- D widens what a connection can do. Mitigation: off by default, owner-only switch, refusals instead of fallbacks,
  Activity record, and no new power beyond what a pasted work order already shows the person.
