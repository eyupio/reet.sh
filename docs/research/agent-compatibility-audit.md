# Agent compatibility audit (5 December 2026)

How completely reet supports each agent it starts, read from the code at `61002e2` and checked again at `e20c1d3`
(the lines cited in the files that changed between the two were found again). "Agent" here means the AI agents
inside the product (Claude Code, Codex, OpenCode, Cline, Google Antigravity, GitHub Copilot, and the disabled Pi and
Cursor presets). The coding-agent process around this repository is a different subject, covered by
[agent-usage-review.md](../agent-usage-review.md).

The questions asked:

1. Can a session move between the Gaffer chat and the agent's own TUI, and what survives the move?
2. Can a model and an effort be preset, and does every way of starting a session honour the preset?
3. Can a model and an effort be changed while a session runs?
4. Are usage figures complete and correct?
5. Where is one agent supported and another not, and where do two lists of the same thing disagree?
6. What has changed upstream since reet measured each agent?

The work that follows from this is planned in
[the agent compatibility plan](../superpowers/plans/2026-12-05-agent-compatibility.md). Finding ids below are the ids
that plan uses.

## Method and limits

- Six read-only passes over the code, one per area (terminal launch presets, chat controls, interface switching,
  usage, the periphery, upstream packages). Each finding names a file and line.
- **Confirmed** means the code was read at both ends of the path. Every S1 and S2 finding marked confirmed was read a
  second time at the cited lines before it was written here; S3 findings were read once and spot-checked.
- **Suspected** means reet's code is as described, but the outcome depends on what an agent does, and neither the
  repository's probes nor a run settles it.
- **Source** and **bundle** mark upstream findings. The published packages were fetched with `npm pack` and read as
  text. Source is readable JavaScript; bundle is a string found in a compiled binary, which shows an option exists and
  not how it behaves.
- Nothing was run. No agent binary was started, no signed-in session was used, and neither the Go nor the browser
  suite was run for this audit. No code was changed.
- Severity: **S1** shows or does something untrue or breaks a session; **S2** is a gap a person meets in ordinary use;
  **S3** is incomplete, inconsistent or stale.
- A limit the docs already state is marked **documented**. It is listed so the picture is whole, not as a defect.

## Summary

The three original agents (Claude Code, Codex, OpenCode) are close to complete. Cline, Antigravity and Copilot can be
started and have their accounts read, and are missing from setup, skills, instruction files, waiting detection and fleet
copy. Pi and Cursor are the reverse: known to setup, disabled for sessions.

The findings that matter most:

| Id | Severity | What |
| --- | --- | --- |
| SW-1 | S1 | After Gaffer, TUI, Gaffer, the shown agent mode is stale: a Cline chat shows "Plan only" while it runs in act |
| UP-1 | S1 (source) | The Claude adapter from 0.101.0 can start in `auto`; reet then refuses to open the chat |
| UP-2 | S1 (source) | The Codex adapter 2.x changed what `read-only` means; reet's comments, labels and choices describe 1.x |
| SW-2 | S2 | A failed switch to the TUI replays the whole conversation into the transcript again, once per try |
| SW-3 | S2 | A YOLO session switched while the machine's YOLO switch is off loses both interfaces and ends |
| SW-5 | S2 | Effort and Cline's source are dropped by every switch |
| PRE-5 | S2 | A default effort makes every Cline Gaffer start fail, because Cline's chat has no effort setting |
| PRE-2 | S2 | "That agent doesn't take that option." is shown when the real fix is to update reet or the agent |
| RUN-2 | S2 | Cline's chosen source is stored nowhere, so reconnect, restart, continue and switch all lose it |
| USE-1 | S2 (source) | The Codex adapter version reet's own install hint pins undercounts every turn with a tool call |
| USE-20 | S2 | Factory totals lose a stage's tokens when work is sent back, retried on a backup or failed over |

Usage totals are not double counted. That was the main worry going in (the ACP schema describes the usage fields as
running totals), and the adapters' own code settles it: Claude Code and Codex 2.x report per turn, with cached tokens
kept apart from input. The errors found are undercounts.

## Capability matrix

What the code does today. "No" with no note means nothing exists.

| | Claude Code | Codex | OpenCode | Cline | Antigravity | Copilot |
| --- | --- | --- | --- | --- | --- | --- |
| Terminal session (TUI) | yes | yes | yes | yes | yes | yes |
| Gaffer chat | yes, behind a per-account switch (off by default) | same | yes | yes | yes | no |
| Chat needs | `claude-agent-acp` 0.99.1 or newer | `codex-acp` 1.13.1 or newer | OpenCode 1.19.5 or newer | Cline 3.0.74 or newer | AGY 1.5.0 or newer | not applicable |
| Preset model, terminal | yes | yes | yes | yes | yes | yes |
| Preset effort, terminal | low to max | low, medium, high | none | low, medium, high | low, medium, high | low, medium, high |
| Preset model, chat | yes, read back | yes | yes | yes, with a source | yes | not applicable |
| Preset effort, chat | the levels its model reports | the levels its model reports | only for a model that reports levels | none (PRE-5) | yes | not applicable |
| Change model in a chat | yes | yes | yes | yes, and source | yes | not applicable |
| Change effort in a chat | yes | yes | only for a model that reports levels | no | yes | not applicable |
| Change model or effort in the TUI | the TUI's own commands; reet neither sees nor records the change (SW-6) | same | same | same | same | same |
| Agent mode in a chat | fixed (`default`) | `read-only` or `agent` | fixed (`build`) | `act` or `plan` | none | not applicable |
| Switch chat to TUI and back | yes, not measured (SW-9) | yes, measured | yes | yes, not measured | yes, not measured | no |
| Shared native view | no | no | exactly 1.19.5 (SW-16) | no | no | no |
| Reconnect a chat in place | yes | yes | yes | yes | no (RUN-8) | not applicable |
| Continue a closed terminal session | yes | yes | yes | no | no | no |
| Continue a closed chat with history | yes | yes | yes | yes | yes | not applicable |
| Tokens per chat | yes | yes, low at 1.13.1 (USE-1) | yes, may be low (USE-2) | none over ACP (USE-3) | not measured (USE-4) | none |
| Tokens per terminal session | no | no | controller host's own history only | controller host's own history only | no | no |
| Plan limits read | yes | yes | yes | yes | yes, with a matching gap (USE-16) | yes |
| Waiting detection in a terminal | yes | yes | yes | no | no | no |
| Question card in a terminal | yes | yes | no | no | no | no |
| Setup snapshot, skills, fleet copy | yes | yes | yes | no | no | no |
| Named in the MCP `agent` list | yes | yes | yes | yes | no | no |
| Factory worker | yes | yes | yes | yes | yes | no (needs a chat) |

Pi and Cursor: setup, snapshot and fleet copy know both; sessions are disabled for both (Pi has no approval step for
tool calls, which still holds at its current release). Gemini is retired.

## 1. Switching between Gaffer and the agent's TUI

Two mechanisms exist. The **mode swap** stops one process and starts the other under the same reet session id, handing
the agent's own conversation id to its resume argument (`claude --resume`, `codex resume`, `opencode --session`,
`cline --id`, `agy --conversation`). The **native view** is OpenCode only: `opencode attach` joins the running chat's
own service, so nothing restarts.

By design: a session that began in the TUI can never move to Gaffer (reet never learns the TUI's conversation id);
Copilot has neither mechanism; a busy chat (running turn, waiting approval or question) is refused at all three layers.

What a swap carries: folder, title, the row's model, YOLO, the conversation id. What it drops: effort, Cline's source,
agent mode, "allow for this chat" answers, terminal scrollback, held background work.

### SW-1 The agent mode shown after a round trip is stale (S1, confirmed; Codex, Cline)

A chat reached by a switch starts in its profile's start mode (`internal/acpagent/session.go:410-413`, Codex
`read-only`, Cline `act`), and the row keeps the mode from before the TUI. The reconnect path knows this and resets the
row (`internal/terminalbroker/chat_reattach.go:204-205`); `SwitchSessionMode`
(`internal/terminalbroker/session_mode.go:113-233`) has no such line. The browser shows the row
(`web/src/lib/terminal/ChatPane.svelte:160`) and will not re-send the mode it shows
(`web/src/lib/terminal/AgentModeControl.svelte:30`).

- Cline: a chat in **Plan only** is switched to the TUI and back. Gaffer still says Plan only; the chat runs in act and
  may change files. Choosing Plan again does nothing; the person has to choose Act, then Plan.
- Codex with YOLO: the row says `agent`, so the mode line says YOLO does not answer there
  (`web/src/lib/launch/yoloWording.ts:33`), while the chat is in `read-only`, where reet does answer for the person
  (`internal/terminalagent/chat.go:640-646`).

### SW-2 A failed switch to the TUI duplicates the transcript (S2, confirmed; all five)

When the TUI fails to start, the chat is reopened with its replay forwarded
(`internal/terminalagent/session_mode.go:131`, and `startChat` at `:287-291` ends `}, false)`, which is
`dropReplay=false`, `internal/terminalagent/chat.go:406-417`). On this path the controller still holds the transcript:
only a failed switch to chat closes the ring (`internal/terminalbroker/session_mode.go:200-205`). Every earlier message
is appended again, the replayed turn marks the chat finished with a fresh time, and each further try adds a copy. A
launch that is refused every time (an agent CLI under its floor, `internal/terminalhost/toolversion.go:60-78`) makes
this repeatable.

### SW-3 The machine's YOLO switch is not checked before a YOLO session is switched (S2, confirmed; all five)

The switch checks the account's setting only (`internal/terminalbroker/session_mode.go:259-261`). A create also checks
the machine (`internal/terminalbroker/broker.go:1132-1133`). The machine refuses a YOLO start when its switch is off
(`internal/terminalhost/manager.go:318-321`, `internal/terminalagent/chat.go:472-475`), after the old side has been
stopped, and the rollback carries the same flag and is refused the same way. The session ends. The restart registry
handles the same case by dropping YOLO (`internal/terminalagent/chat_registry.go:363-367`).

### SW-4 With the account's chat off, the switch says "Update reet on this machine" (S2, confirmed; Claude, Codex)

Capabilities are read through the mask that hides a gated chat (`internal/store/store_terminal.go:299-309`), so the
switch answers `ErrSessionModeUnsupported` (`internal/terminalbroker/session_mode.go:132-136`) and the browser gives the
same sentence (`web/src/lib/sessions.ts:232`). Updating fixes nothing. Reconnect names the real cause
(`internal/terminalbroker/chat_reattach.go:108-109`). The same sentence also blocks moving such a chat to the TUI, which
is the obvious way to keep working once the chat stops taking messages.

### SW-5 Effort and Cline's source are dropped in both directions (S2, confirmed)

The wire message has neither field (`internal/terminalproto/acp.go:450-461`), and neither start passes one
(`internal/terminalagent/session_mode.go:287-304`). The sibling reconnect message carries effort
(`internal/terminalproto/acp.go:488`). A Codex chat set to `high` reaches the TUI at Codex's default and comes back at
the adapter's default, while the row still says `high` until a chat pane reads the live controls.

### SW-6 A model chosen inside the TUI is replaced on the way back (S2, confirmed in code)

Every recorder of model, effort and agent mode is limited to a chat row (`internal/store/store_terminal.go:1379-1400`),
so nothing done in the TUI reaches the row. The switch back sends the row's model
(`internal/terminalbroker/session_mode.go:164-166`). The dialog does not say the model goes back.

### SW-7 A Claude chat's `default` token goes to `claude --model` (S2, suspected)

The row's model is what the adapter reads back (`internal/terminalbroker/chat_controls.go:67`), and the Claude adapter's
token for "no explicit model" is `default`. The switch sends it as is and the launch appends `--model default`
(`internal/terminalhost/launch.go:120-125`). The CLI's help names aliases or full names only. What it does with
`default` is not recorded.

### SW-8 A chat that never ran a prompt passes the "no saved conversation" gate (S2; gate confirmed, outcome suspected)

The only check is that an id exists (`internal/terminalbroker/session_mode.go:252-257`), and the id is recorded at
`session/new`, before any prompt. The repository's own comments say Claude, Codex and Cline store nothing until a turn
runs (`internal/acpagent/spec.go:44-45`, `claude.go:52-53`, `codex.go:61-63`). The TUI is started on an id nothing was
stored under; if that fails, the rollback loads the same id, which those comments say is refused, and the session ends.

### SW-9 The swap is open for Claude, Cline and Antigravity ahead of the evidence (S2, suspected)

Only Codex is measured (`docs/research/structured-adapters/probe-report.md:592`). The Cline probe says to record a
result before opening the gate (`docs/research/cline-acp-probe.md:117-133`); the gate is open. Whether the Claude CLI
opens the adapter's session id is listed as not measured (`docs/structured-sessions.md:133-135`). Antigravity's
argument comes from its help text alone. Every swap test uses an OpenCode session.

### Smaller switching findings (S3)

- **SW-10** A session that ends while it is in the TUI cannot be continued with history, though the message offers it
  (`internal/terminalbroker/session_mode.go:32`; `web/src/lib/sessions.ts:144`; `internal/store/store_terminal.go:1163`).
  Cline and Antigravity have no resume argument, so nothing else brings the conversation back.
- **SW-11** The server queue's worker is not restarted by a switch back to Gaffer; reconnect restarts it
  (`internal/terminalbroker/chat_reattach.go:207`), the switch does not.
- **SW-12** Held background work is stopped by a switch with only the dialog's general line; no layer counts an idle
  turn with work still running as busy.
- **SW-13** Switching a session the Factory is following stops the follow-up, and the dialog says nothing, though End
  and Archive warn (`web/src/lib/sessions/SessionActions.svelte:101`). The missing warning is confirmed; the Factory
  outcome was not traced.
- **SW-14** A chat switched to its TUI can be added to a desk; switched back, the pane lists it as running and cannot
  attach (`internal/terminalbroker/broker.go:1643-1645`).
- **SW-15** The header's Chat and Terminal control opens the process restart, while its copy and the docs call it a
  view change, and its reason names OpenCode for every agent (`web/src/lib/terminal/TerminalWorkspace.svelte:229`).
- **SW-16** The native view exists for OpenCode 1.19.5 exactly (`internal/acpagent/native_view.go:56-59`). An OpenCode
  chat on any other version gets no reason: the machine answers availability only and the controller passes that
  through (`internal/terminalbroker/native_view.go:31-33`). OpenCode 1.19.6 is published.
- **SW-17** No list (Home, Sessions, sidebar) shows which interface a session is in.
- **SW-18** There is no record of a swap in progress. A connector that stops between the two halves leaves neither a
  chat record nor a terminal. Not tested.

## 2. Presetting model and effort

Defaults resolve in the browser only (`resolveLaunchDefaults` in `web/src/lib/models.ts`): explicit choice, then the
favourite marked default for the agent, then the project, then the account, then the agent's own. Three tables must
agree for a terminal effort to reach the agent: `launchAgents` (`internal/terminalproto/agents.go`),
`Catalogue.EffortArgs` (`internal/terminalhost/catalogue.go`) and `CATALOGUE` (`web/src/lib/catalogue.ts`). A chat's
effort comes from the live session's own `thought_level` option.

What holds: no path sends an agent an effort argument it has no mapping for (the controller and the machine both refuse
first), and no start option is applied without being read back.

- **PRE-1** (S2, confirmed; Claude) Continue drops `xhigh` and `max`: `web/src/lib/sessions.ts:136` keeps the effort
  only when it is low, medium or high.
- **PRE-2** (S2, confirmed; all) The wrong refusal. The controller returns one error for "this machine's reet is too
  old for that option" and for "the agent has no such option" (`internal/terminalbroker/broker.go:1142-1160`); the
  machine returns the same error when the agent CLI is under its floor (`internal/terminalhost/toolversion.go:60-78`).
  The API turns all of them into "That agent doesn't take that option." on any machine with `agents-v2`
  (`internal/api/terminal.go:445-449`). Project runs and Factory stages repeat it (`internal/projectrun/run.go:665-671`,
  `internal/api/gaffer_outcomes.go:815-841`).
- **PRE-3** (S2, confirmed) The backlog composer ignores the favourite marked default
  (`web/src/lib/home/SessionComposer.svelte:86-89`; compare `web/src/lib/launchBar.ts:121-126`) and blanks model and
  effort when the agent changes (`:306`).
- **PRE-4** (S2, confirmed; Cline) The default source is sent only by the Start dialog
  (`web/src/lib/StartAgentDialog.svelte:634`). The launch bar, the backlog composer and the backlog API send none, while
  the model is prefilled, so the model can be asked of the wrong source.
- **PRE-5** (S2, confirmed; Cline, and OpenCode on a model with no levels) The Start dialog and launch bar offer low,
  medium and high for a chat whose agent reports no effort setting (`web/src/lib/terminal/launchOptions.ts:22` falls
  back to the terminal list). A chat start with an effort and no `thought_level` selector closes the session
  (`internal/acpagent/session.go:482-497`). A project or account default effort therefore makes every Cline Gaffer start
  fail.
- **PRE-6** (S2, documented) A default effort is checked against the terminal table
  (`internal/api/model_favourites.go:143`), so a chat-only level cannot be a default, and **Make default** saves nothing
  without saying so (`web/src/lib/terminal/ChatPane.svelte:169`).
- **PRE-7** (S3) Saved-prompt suggestions for agent, model and effort are applied only by the Start dialog.
- **PRE-8** (S3) A default effort dropped for a chat is not restored when the dialog is toggled back to the TUI.
- **PRE-9** (S3) Saved prompts take free-text agent and effort, and the retired Gemini is not cleared from
  `terminal_prompts`.
- **PRE-10** (S3, confirmed) The backlog API checks only that an effort is a known word
  (`internal/api/session_backlog.go:116-124`), not that the agent takes it.
- **PRE-11** (S3) The static effort lists are supersets of what a live chat offers (Antigravity `medium`, Codex
  `ultra`).
- **PRE-12** (S3) Model suggestions: Codex's `gpt-5-codex` is in no measured list, Claude's omit `fable`, and "showing
  suggestions" is worded three ways.
- **PRE-13** (S3) A Cline terminal session has no source, though the captured help has `-P/--provider`.
- **PRE-14** (S3) No test ties `web/src/lib/catalogue.ts` to `internal/terminalproto/agents.go`, and none pins the
  `xhigh` and `max` arguments.
- **PRE-15** (S3) The MCP `agent` list omits Antigravity (`mcp/src/server.ts:146,153`;
  `internal/api/mcp_tools.json:1012-1017`). Its effort list has `ultra`; the Factory's ladder
  (`internal/gaffer/outcome_effort.go:24`) does not.
- **PRE-16** (S3) Factory stages and MCP starts apply none of the browser's defaults.
- **PRE-17** (S2, bundle) Levels the agents accept and reet does not map: Codex `xhigh`, `max`, `ultra`; Cline `none`,
  `xhigh`; Copilot `none`, `minimal`, `xhigh`, `max`; Antigravity `xhigh`, `max`. reet sends low, medium or high.

## 3. Changing model and effort while a session runs

In a chat: model and effort change through `session/set_config_option`, and each change is read back before it is
shown. Categories admitted are model, thought level and Cline's source (`internal/acpagent/controls.go:85`). No surface
bypasses the Claude and Codex gate. In a terminal: reet offers nothing; the person uses the TUI's own commands and the
row keeps the launch values.

- **RUN-1** (S2, confirmed) **Continue in Gaffer with history** drops the effort
  (`web/src/lib/sessions.ts:143-151` adds trust, model, folder and project only).
- **RUN-2** (S2, confirmed; Cline) The chosen source is stored nowhere: not on the row, not in the connector's restart
  record, not in the reconnect or switch messages, not in a continue. It is skipped on load
  (`internal/acpagent/session.go:441`). After any of those the chat is on Cline's default source.
- **RUN-3** (S3, confirmed) A failed live set clears the stored model and effort for any call error
  (`internal/terminalbroker/chat_controls.go:45-49`), including one that failed before sending. The docs say only a
  lost acknowledgement clears the model (`docs/structured-sessions.md:214-215`).
- **RUN-4** (S3) The connector's restart record follows reet's own sets, not what the agent reports, so a change the
  agent makes itself is not there after a restart.
- **RUN-5** (S3) **Make default** saves an effort only when it is a terminal level (see PRE-6).
- **RUN-6** (S3) Claude rows store the adapter's tokens (`default`), which is what the header shows and what SW-7
  passes on.
- **RUN-7** (S3) Options declared and never controllable: Claude `fast` and `ultracode`, Codex `collaboration_mode`
  and `fast-mode`, and typed questions (`Options.Questions` is never set). Upstream has since moved both `fast` options
  to a category named `speed`, so the descriptor rows are stale too.
- **RUN-8** (S3) Antigravity has no in-place reconnect though its probe measured `session/load`.
- **RUN-9** (S3) A structured create for Copilot answers "Update reet on that machine to use Gaffer chats.", which no
  update can satisfy.

## 4. Usage

A chat's tokens come from the agent's own report at the end of each turn (`acp-usage-v1`): the controller adds turn
tokens to the session's total and to dated rows, and replaces context used and size. The Usage page adds Gaffer's own
calls, Factory stages, plan limits, and history readers for Cline, OpenCode and Ollama on the controller's host.

### Is adding up right?

Yes, where it was read. The ACP schema's wording ("total input tokens across all turns") suggested a running total,
which would make reet's sums grow quadratically. The adapters do not follow that wording:

| Adapter | The `usage` on a prompt result is | Input includes cached tokens | Cost |
| --- | --- | --- | --- |
| `claude-agent-acp` 0.99.1 and 0.115.0 (source) | that turn's, reset when a turn starts | no | running session total in USD, on `usage_update` |
| `codex-acp` 2.13.0 (source) | that prompt's (thread total minus the total at its start) | no | none |
| `codex-acp` 1.13.1 (source) | the turn's last model request only | no | none |
| OpenCode 1.19.5 and 1.19.6 (bundle) | one assistant message's | no, by inference | running session total in USD |
| Cline 3.0.74 and 3.0.76 (bundle) | absent | not applicable | none |

### Findings

- **USE-1** (S2, source; Codex) At 1.13.1, the floor and the version reet's install hint pins
  (`web/src/lib/chatAdapter.ts:10`), a turn's usage is its last model request only, so any turn with a tool call is
  undercounted. 2.x reports the whole prompt.
- **USE-2** (S2, suspected; OpenCode) Usage is built from the single message the prompt call returned. If OpenCode
  writes one assistant message per step, a multi-step turn is undercounted.
- **USE-3** (S2, bundle; Cline) `cline --acp` returns only a stop reason: no usage, no context report. `docs/usage.md:52`
  says a Cline chat reports tokens. Only the history reader on the controller's own host counts Cline.
- **USE-4** (S3; Antigravity) Whether an Antigravity chat reports usage was never measured; the docs say it does.
- **USE-5** (S2) One page, several meanings of "tokens": a Claude chat's input excludes cached tokens, the Cline and
  Ollama history readers include them, Gaffer's own Anthropic input includes them, and "cached" is read plus write
  with no label.
- **USE-6** (S2) Cost (Claude adapter, OpenCode) and reasoning tokens (Codex 2.x, OpenCode) are reported and dropped
  (`internal/acpagent/usage.go`). If cost is ever read it must replace the stored figure, never be added.
- **USE-7** (S2, documented) A report is sent once and never queued (`internal/terminalagent/chat.go:1105-1119`); one
  made while the machine is disconnected is lost, and the context figure stays stale.
- **USE-8** (S2, documented) Terminal sessions, a chat's time in the TUI after a switch, OpenCode native-view prompts
  and Copilot report nothing. Each agent leaves a local record that could be read (see section 6).
- **USE-9** (S3, confirmed) A usage report is accepted for any session of the account from any of its machines
  (`internal/terminalbroker/broker.go:695-702` checks the account, not the session's machine).
- **USE-10** (S3) Context size is never cleared when the model changes, and the Claude adapter's first report can say
  1,000,000 before the real window is known.
- **USE-11** (S3) A turn that ends in an error or a timeout has no result to read tokens from; what it used is in no
  total. A limit of the protocol, not stated in the docs.
- **USE-12** (S3) A session's Overview and hover card show no usage.
- **USE-13** (S3) The browser cannot tell a machine whose reet does not report usage from one with nothing to report,
  so it cannot say "update reet".
- **USE-14** (S2) No roll-up by model, machine, project or person, though the dated rows hold each. Sums are made in
  the browser. "Factory stages" counts sessions.
- **USE-15** (S2) The plan chip shows the tightest window of any model while the Factory judges per model; a chat's
  chip filters by agent only.
- **USE-16** (S2, confirmed; Antigravity) Windows labelled "Other models" never match a model name
  (`internal/agentaccounts/antigravity.go:183-192`; `internal/gaffer/outcome_balance.go:71`), so the Factory never sees
  those limits.
- **USE-17** (S2, confirmed) Plan balancing uses only readings a browser asked for (the two callers of
  `readMachineAccounts` are in `internal/api/accounts.go:181,224`), up to six hours old.
- **USE-18** (S3) Five account readers clamp percentages silently; one account per agent per machine is read;
  sign-ins held only in the environment are not read.
- **USE-19** (S3) The history readers read the controller's host only; Cline's "skipped" count ignores the period; an
  unknown OpenCode store layout reads as no usage.
- **USE-20** (S2, confirmed) A stage sent back is rebuilt without its token fields or session id
  (`internal/gaffer/outcome_manage.go:876-886`); backup retry and usage-limit failover do the same. The pipeline's
  total loses what the first attempt used.
- **USE-21** (S3, suspected) A followed session's first Factory stage is charged the session's whole history.
- **USE-22** (S3) The MCP tools return stage usage fields that are not documented, and no totals.

## 5. Where agents differ and lists disagree

- **PAR-1** (S2, confirmed) Setup discovery, snapshot, restore, fleet copy and skills folders know Claude Code, Codex,
  OpenCode, Pi and Cursor (`internal/terminalproto/setup.go:109-115`; `internal/setup/adapters.go`). Cline,
  Antigravity and Copilot are in none of them.
- **PAR-2** (S2, on the roadmap) Waiting detection in a terminal covers Claude Code, Codex and OpenCode
  (`internal/terminalhost/agent_prompt.go:63-83`); the question card covers Claude Code and Codex
  (`internal/terminalhost/agent_question.go:30`).
- **PAR-3** (S2, suspected) The model list request is skipped for Copilot by name
  (`internal/terminalbroker/models.go:61-67`). Antigravity has no list command either and is not skipped.
- **PAR-4** (S2, confirmed) Machine settings' "Installed agents" falls back to skills folders and maps `agents` to
  Codex (`web/src/lib/MachineSettings.svelte:100-104`), so it can show an agent that is not installed and miss three
  that are.
- **PAR-5** (S3) Copilot is missing from lookups: Gaffer's context calls its worker "unknown"
  (`internal/gaffer/context.go:339-345`), the desk pane's table has no entry (`web/src/lib/desks/paneState.ts:97`), and
  `chatToolName` falls back to "OpenCode" (`web/src/lib/terminal/api.ts:697`).
- **PAR-6** (S3) Six tables in the web client name the agents; `TOOLS` in `web/src/lib/agentLaunch.ts:11-15` is dead;
  the agent mark gives OpenCode and Ollama the same letter; one skill scope has three labels.
- **PAR-7** (S3) Only OpenCode's version is known before a chat is offered; `agentsoftware.Current` hard-codes the
  `opencode` binary; managed software is OpenCode on Linux amd64 only; the two adapters are installed by hand.
- **PAR-8** (S3) Cursor is named two ways; the library's agent definition for Antigravity uses the id `agy`.
- **PAR-9** (S2) Copilot has no chat, no continue, no switch and no usage. Its captured help already has `--acp`,
  `--continue`, `--resume`, `--session-id` and `--usage-output-file`.
- **PAR-10** (S3) Cline's and Copilot's telemetry and self-update opt-outs are not set, where the other agents' are.
  Copilot's loader can run a newer cached package than the one installed, so the version reet measured is not pinned.
- **PAR-11** (S3) Pi's captured help is from a package its registry now marks retired.

## 6. Upstream drift

Versions on 5 December 2026 against what reet measured:

| Package | Measured in reet | Current | What changed for reet |
| --- | --- | --- | --- |
| Claude Code CLI | 2.1.319 | 2.1.337 | every argument reet sends is unchanged |
| `claude-agent-acp` | floor 0.99.1 | 0.115.0 | start mode (UP-1); `fast` category |
| Codex CLI | 0.166.0 | 0.174.0 | arguments unchanged; more effort levels |
| `codex-acp` | floor 1.13.1 | 2.13.0 | `read-only` meaning (UP-2); usage; steering |
| OpenCode | 1.19.5 | 1.19.6 | nothing reet depends on; native view pin (SW-16) |
| Cline | 3.0.74 | 3.0.76 | help wording; a prompt with auto-approve on now resolves to yolo |
| Copilot CLI | 1.0.112 | 1.0.121 | arguments unchanged |
| Pi | 0.73.1 | retired; successor 1.8.0 | still no approval step |
| Antigravity | 1.5.0 | not on npm | not checked |

- **UP-1** (S1, source, not run; Claude) From 0.101.0 a session with no `permissions.defaultMode` starts in `auto` when
  the model offers it. reet requires `default` and names no start mode (`internal/acpagent/claude.go:20-23`), so it
  refuses: "Claude Code is not in default mode; the chat was not started". It fails closed. A person who follows reet's
  install hint gets 0.99.1 and is unaffected; anyone on a current adapter is exposed.
- **UP-2** (S1, source, fails safe; Codex) In 1.x `read-only` was "ask for approval" inside a workspace-write sandbox.
  In 2.x it is a real read-only sandbox, and the old behaviour is a new mode, `workspace-write`. reet starts in
  `read-only` and offers `read-only` or `agent` (`internal/acpagent/codex.go:38-43`), so on 2.x every file edit asks.
  The comment above the profile describes 1.x.
- **UP-3** (S2, not determined; Codex) Whether 2.x answers an unknown conversation on `session/load` in one of the two
  forms reet matches (`internal/acpagent/session.go:113-125`). If not, a reconnect shows an error where it should start
  afresh.
- **UP-4** (S2, source; Codex) The steering outcome reet codes for (`promptRequired`) exists only in 2.x. On 1.13.1 a
  steer that finds no running turn starts one.
- **UP-5** (S2, bundle; Claude) The Claude Code binary says auto mode is now its default permission mode, and has
  `--permission-mode`. reet's Claude preset names no mode for a launch without YOLO. Who gets that default was not
  determined. It is in the captured version too, so it is not new drift.
- **UP-6** (S2) Offered upstream and unused: options at `session/new` (Claude adapter), `INITIAL_AGENT_MODE` (Codex
  adapter), questions as forms (Codex adapter, Copilot), `cline --acp --thinking <level>`.
- **UP-7** (S3) Copilot reads `COPILOT_ALLOW_ALL` from the environment. Whether a reet terminal can inherit it was not
  checked.

## 7. Docs, copy and comments that no longer match the code

- `web/src/lib/sessions/SwitchModeDialog.svelte:59` and `docs/structured-sessions.md:630-631,705`: "A Gaffer session
  ends if reet on the machine restarts". The restart record reopens it.
- `docs/structured-sessions.md:83-84,703`: switching is described as OpenCode only; five agents have it.
- `docs/structured-sessions.md:598`: names a control, **Restart in another interface**, that is not in the web client.
- `internal/api/terminal_chat.go:351` and `internal/terminalbroker/session_mode.go:25`: the trust refusal says
  "OpenCode plugins" for every agent.
- `internal/terminalbroker/session_mode.go:108-112,248-250`, `internal/terminalagent/chat_registry.go:303`,
  `internal/terminalagent/chat.go:648-651`: comments that still say OpenCode only, or that Claude's id is not reported.
- `internal/acpagent/claude.go:7-10,24-25`, `spec.go:189`, `codex.go:44-45`: comments that say Claude and Codex chats
  are disabled or offer no controls.
- `docs/agent-models.md:16,42`: promises OpenCode makes no outbound call when listing models; that variable was dropped
  on 27 November.
- `docs/usage.md:52-53`: five agents report tokens in a chat (USE-3, USE-4).
- `docs/factory.md:419-420`: describes balancing Copilot, which cannot be a Factory worker.
- `docs/terminal-workspace.md:391-405`: a per-agent skill install that no longer exists.
- `internal/terminalproto/accounts.go:116-118`: "reet never renews it"; `internal/agentaccounts/renew.go` does.
- `web/src/lib/launchBar.ts:64-68` and `web/src/lib/StartAgentDialog.svelte:219-220`: comments say Cline's effort is
  dropped in Gaffer; the code sends it.
- `README.md:60,283`, `docs/quick-start.md:59`, `docs/index.md`, `docs/start-agent-session.md:13-14,418`,
  `docs/cloud.md:104`, `docs/roadmap.md:9`, `docs/gaffer-ai.md:364-366`, `docs/agent-accounts.md:143-145`: agent lists
  that omit or misstate one of the six.
- `internal/terminalhost/catalogue.go:108-109`: "four-tool contract".
- `docs/research/structured-adapters/probe-report.md:569` against `:590-592`: says the Codex resume is not measured,
  then measures it.

## Not checked

- Nothing was run against a real machine, tmux or any agent. Every finding is from reading.
- What each agent's TUI does with a conversation id it is handed, and what `claude --model default` does.
- The Factory's outcome after a worker is switched; worktree bookkeeping after a switch; attachments across a switch.
- Antigravity upstream (no public package), Cursor, and every macOS and Windows build.
- Accessibility and visual checks of any screen.
- Whether one OpenCode assistant message covers a whole turn; whether Codex's output tokens contain its reasoning
  tokens; whether the Claude adapter's cost restarts after a load.
- The 438 MB of fetched packages are still in this session's scratch folder; they were not deleted.

## Decisions for the owner

These change what reet offers, so the plan lists them and does not assume an answer:

1. **Codex adapter 2.x.** Raise the floor and keep starting in `read-only` (now stricter), with `workspace-write`
   offered as a choice; or start in `workspace-write`, which is what `read-only` meant when reet measured it.
2. **Terminal usage.** Read each agent's local record for terminal sessions on the machine, or keep "only chats
   report".
3. **Copilot in Gaffer.** Probe and adopt `copilot --acp`, or leave Copilot terminal only.
4. **Setup and skills for Cline, Antigravity and Copilot.** Add them, or state that they are not covered.
5. **Cost.** Show the figure an agent reports, or keep "reet attaches no price".
