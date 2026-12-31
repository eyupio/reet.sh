# Agents in Gaffer

**Gaffer** is reet's native agent control interface. The start dialogs, the session screen and session lists label it **Chat**. **Eli AI Chat** is the underlying technology intended for reuse from Zoomies; **OpenCode TUI** is the agent's original terminal interface. The reet CLI TUI is separate. A bounded Eli provider compatibility probe is documented in [the reuse review](research/eli-reuse.md); the coordinator is not enabled and live worker chat still uses ACP. Existing ACP, session ownership, permissions, streaming and lifecycle paths stay in place.

A structured session is an agent in **Gaffer**, a conversation over the Agent Client Protocol (ACP). It is not a
terminal: the agent streams messages and tool calls, and reet displays its approval requests.
OpenCode was the first integration and is described in most detail below; Claude Code, Codex, Cline and Google Antigravity share the same
client and its contracts. Terminal sessions are unchanged.

Slice 1 was deliberately narrow: OpenCode only, trusted folders only, and **Allow once** or **Deny** only. Always allow is
not offered; later slices add a per-session command/file allowance and a live Ask me ↔ YOLO switch, both described below. The probe is [OpenCode `opencode acp` hands-on probe](research/probe-report.md); the plan is
[Program 2, slice 1](superpowers/plans/2026-10-29-program-2-slice-1.md).

## Per-agent availability

A connector that negotiates `acp-agents-v1` reports an `acpAgents` list alongside
its older `acp` flags. Each entry names the tool, adapter command, minimum
version, installation version when readable, state and supported chat features
(history, embedded images, live model and approval changes). It refreshes with
the connection's capabilities rather than querying a package registry.

- `available`: reet has a reviewed integration and resolves its executable.
  An unknown installation version can still be available: starting the chat
  checks `--version` and ACP's reported identity/version before sending a prompt.
- `missing`: the executable needed for that integration is absent.
- `unverified`: an adapter is present but reet has not verified its integration.
- `incompatible`: readable installation evidence does not meet the reviewed floor.

OpenCode, Claude Code (off until an account turns it on), Codex (the same), Cline and Google Antigravity
have reviewed integrations;
installing an adapter alone does not enable its chat. No CLI is executed to build
these descriptors, and availability does not establish a successful model turn or
authentication.

### Cline in Gaffer

Cline CLI 3.0.74 and newer runs its ACP server with `cline --acp`. A machine that
reports Cline as available offers **Chat** in both start dialogs, and the chat
lists its models, modes and approvals:

- Every launch passes `--auto-approve false`, and the session must report
  `auto_approve=false` before its first prompt. Without that flag Cline approves
  every tool itself, so a session that does not confirm the setting is refused.
- A chat starts in **act** mode, and the approvals control also offers **plan**,
  "Plan only", which explores without changing files. Both say what they mean.
- Cline asks before it reads a file, edits one or runs a command. A read card
  names the file, an edit is shown as the text it will write (with removed lines
  when it replaces text), and a command list is shown as the command. Only
  **Allow once** and **Deny** are offered, as for every chat.
- Sign-in, settings, hooks and stored sessions come from the person's own
  `~/.cline`, reached through `CLINE_DIR`; the private chat home is unchanged and
  provider redirects such as `CLINE_MODEL` are not inherited. A machine that is
  not signed in is told to sign in to Cline before the first prompt.
- A lost or crashed Cline chat reconnects in place under the same reet session id:
  the connector runs `session/load`, and the replay is dropped because the
  controller keeps its own transcript. OpenCode has done this since
  `chat-reattach-v1`; Cline joins it on a connection that negotiated
  `acp-agent-reattach-v1`. A closed Cline chat can also be continued with its
  stored history as a new row. A chat Cline never stored (no prompt ran) cannot
  be loaded, and its refusal says exactly that.
- Cline keeps provider failures in its own message store and may end a turn with
  no reply; it also writes the reason to its own log, which the connector reads
  for that chat and turn, so a failed turn ends with the error instead of
  nothing.

The measured behaviour, the exact frames and the two refused tool calls are in
[Cline ACP probe](research/cline-acp-probe.md).

### Google Antigravity (AGY) in Gaffer

AGY 1.5.0 and newer uses the native `agy acp` server. Updated controllers and
connectors negotiate `antigravity-acp-v1` before advertising it; a connector
that only supports AGY terminals continues to offer the terminal UI.

- Choose **Google Antigravity (AGY)** and **Chat**. Start only in a folder you
  trust: AGY workspace hooks and customizations may run.
- The adapter verifies the executable's version and ACP identity, then requires
  Default mode. AGY's configured permission rules apply, including its rules
  for temporary files; approval requests appear as **Allow once** / **Deny** cards.
- A chosen model is applied and confirmed through ACP before the opening
  prompt. Effort choices depend on the model; the agent must confirm the choice.
- Image attachments and continuing a closed chat with its stored history are
  supported. A live chat can be switched to its terminal UI, as for the other agents. Reconnecting a lost chat in place is not offered for AGY.
- Sign in with `agy` on the machine first. Reet uses that login and does not
  start OAuth or change accounts. A missing login is reported with that step.
- Stop during a running tool ends the AGY chat and retires its process group,
  so a command cannot continue behind a stopped conversation.

The real executable was checked against a local provider stub, without a real
Google model call. See the [AGY ACP probe](research/antigravity-acp-probe.md).

### Claude Code in Gaffer

Claude Code chats run through a separate adapter, `@agentclientprotocol/claude-agent-acp`, version 0.99.1 or newer (reet was
checked against 0.99.1; the `claude` command itself does not speak ACP). A machine needs `claude-agent-acp` on its `PATH` besides Claude Code, and an account sees the
chat only after it turns it on in **Settings > Agents** (see [the gate](#gaffer-chats-still-being-verified-claude-code-and-codex)
below); it is off for every account until then.

- **Approvals.** A chat starts only in the adapter's `default` mode, which asks before it edits a file or runs a command; a
  session that starts in any other mode (`acceptEdits`, `plan`, `auto`) is refused rather than switched. Only the person's own
  Claude settings apply (`settingSources` is `user`): the folder's repository settings and hooks are ignored. Provider redirects
  and a changed configuration directory are never inherited from the environment. The credentials passed on are
  `ANTHROPIC_API_KEY` and `CLAUDE_CODE_OAUTH_TOKEN`, plus the two Claude Code variables a machine may set:
  `ANTHROPIC_CUSTOM_HEADERS`, which carries the `anthropic-workspace-id` header an organisation-scoped key requires, and
  `CLAUDE_CODE_ENTRYPOINT`, which sets how Claude Code classifies the client.
- **Model.** A chosen model is applied by switching to it and reading the switch back. The adapter resets a model it does not
  know to `default` and says so, so a start on such a model is refused instead of claiming it.
- **Thinking level.** The live control reads the levels from the session's own list. The Start dialog, which has no session yet,
  offers the levels the machine's descriptor lists; a start applies the chosen one and reads it back before any prompt, and is
  refused if the adapter does not confirm it. Which options exist depends
  on the model. The adapter's `fast` and `ultracode` options have no control, so the descriptor does not list them.
- **History and reconnect.** The chat's transcript is kept by reet. A lost chat reconnects under the same session id by loading
  the adapter's stored conversation (the replay is dropped), and a closed one can continue with its history, in the same folder,
  machine and account only. A conversation the adapter never stored is refused with its own sentence.
- **Images.** The adapter advertises image prompts and an attachment reaches it as an image block.
- **YOLO.** A chat takes YOLO through the same gates as every other agent: the account setting, its project's (`noYolo`), the machine
  switch and the confirmation.
- **Sign-in.** reet never starts a login. Without one on the machine the first prompt comes back as "Sign in to Claude on that
  machine first.", with `code: "login"` on its status event.
- **A machine with Claude Code but no adapter** says so: the Start dialog and the machine's Agents settings say reet on that
  machine cannot find the adapter on its `PATH` and show the install command,
  `npm install --global @agentclientprotocol/claude-agent-acp@0.99.1`, but only when the machine itself reports the adapter
  missing. An adapter installed where reet's `PATH` does not reach it reads as missing too, in which case the command installs
  nothing new. An older connector that reports nothing, and an account whose chat is off, get no hint.
- **A machine with an older adapter** (below 0.99.1) says it needs an update and is offered no chat, when the machine can read the
  version from the npm package that owns `claude-agent-acp` (it runs nothing to do so). Where it cannot, the adapter is listed as
  available and the start is refused with the version it found, the version needed and the same install command.
- **The terminal launch** is a separate path with its own options (resume, YOLO, thinking level); see
  [launch requests](terminal-launch.md).

What was measured, and where: the adapter's identity, version floor and required mode, `session/load` replay and its refusal of an
unstored conversation, image prompts, a thinking level at `session/new`, and a launch naming a model, in the
[probe report](research/structured-adapters/probe-report.md).

**Not measured:** a signed-in Claude turn (none has been run, so the chat is not on by default); whether a real model accepts or
understands an image; the thinking levels a real account is offered for each model; whether a Claude Code chat's id opens in
the CLI's own `--resume`; typed questions and modes (the descriptor reports none). The first-run [device checks](device-checks.md)
say what to record to close the signed-in gap.

### Codex in Gaffer

Codex chats use the `codex-acp` adapter (version 2.6.0 or newer, the first 2.x release probed here; the install hint names 2.13.0). Its package brings the `codex` it depends on, which is the copy a chat runs. An
account sees the chat only after it turns it on in **Settings > Agents** (see [the gate](#gaffer-chats-still-being-verified-claude-code-and-codex)
below). The 1.13.1 and 2.6.0 adapters were measured signed out, with no account, network or model call: the mode ids, the option lists and the error for an
unstored conversation. The lifecycle probes then ran turns against a loopback stand-in for the provider (on 2.6.0 as well): a stored conversation after one turn, an image
turn, the chosen model and effort reaching the provider, and a follow-up prompt on a loaded session. All of it is in the probe report below. Codex 2.13.0, the
version the install hint names, has not been run. No turn with tool calls, an approval, usage or a steer has been run on any 2.x adapter, and no signed-in or
real-model turn has been run on any adapter: what each 2.x mode asks for, usage and steering below were read from the source of codex-acp 2.13.0.

- **Approvals.** A chat starts in `read-only` ("Read only: asks before every change"), the mode that asks the most: in 2.x it is a read-only
  sandbox, and Codex asks before it edits a file or uses the network. A person may move a live chat to `workspace-write` ("Ask before
  leaving the folder": Codex changes files in the folder without asking, and asks before it writes outside it or uses the network, which is
  what `read-only` meant in 1.x) or to `agent` ("Let Codex decide": an automatic reviewer decides, so the person may not be asked). Each is
  chosen per chat, never by default, and `agent-full-access` is never offered. A chat reopened after reet restarts on the machine comes back in
  the mode the person last chose. A machine whose reet predates these modes lists no `workspace-write`, and its adapter may be 1.x, where
  `read-only` edits the workspace without asking; the browser words that machine's `read-only` only as "Ask before leaving the sandbox". A
  descriptor that lists no modes at all (the machine is offline, or its capabilities are not loaded) gets neither wording: the Start dialog and the empty chat say only
  that Codex asks according to its approvals mode.
- **Model.** A chosen model is applied by switching to it and reading the switch back, and the provider's request carries that model.
- **Reasoning effort.** The values depend on the model (`ultra` is not offered on every model). A start that names a model and an effort
  (a structured create can carry one; the Start dialog's effort control for Codex comes with the terminal and web slice) applies the model
  first, then the effort, reads both back before any prompt, and is refused if the model does not offer the effort. After a
  model switch the chosen effort is kept where the new model offers it, and otherwise the adapter falls back to `medium`. The chosen effort
  reaches the provider's request.
- **History and reconnect.** A lost chat reconnects under the same session id by loading the adapter's stored conversation (the replay is
  dropped), and a closed one can continue with its history, in the same folder, machine and account only. A conversation the adapter never
  stored is refused with its own sentence. reet reads it from `-32002` with a message that starts "Resource not found" or "Session not found",
  or from a `-32603` that names the missing thread. 1.13.1 and 2.6.0 were measured sending the `-32603`; the `-32002` "Session not found" is in the
  2.13.0 source (for other session calls), and which one its `session/load` sends was not run.
- **Usage.** A turn's tokens come from the usage the adapter puts on the prompt's result. In 2.x that is the whole prompt (every model
  request in it, so a turn with two tool calls counts once, in full), with the input leaving out cached tokens; in 1.x it was the last
  request only. This is read from the source and not checked against a running adapter. Reasoning tokens are reported and not read.
- **Steering.** A message sent to a running Codex turn is injected into it. If no turn is running, 2.x answers `promptRequired` and reet
  submits the message once as a new prompt; 1.x started a turn itself (`startedNewTurn`), which reet could only report as unconfirmed.
- **Images.** The adapter advertises image prompts and an attachment reaches the provider's request as an image input.
- **YOLO.** A chat takes YOLO through the same gates as every other agent, and answers permission cards for you only in `read-only` and
  `workspace-write`, the two modes that ask the person. In `agent` mode Codex's own reviewer decides, so a card that still arrives is left to you, whether it arrives after YOLO is on or was already
  waiting when you turned it on.
- **Sign-in.** reet never starts a login. A machine with no Codex folder at all (someone who has never used Codex), or a folder with no login
  in it, is told "Sign in to Codex on that machine first."
- **A machine with Codex but no adapter** says so, the same way Claude Code's does: the Start dialog and the machine's Agents settings say reet there
  cannot find `codex-acp` on its `PATH` and show `npm install --global @agentclientprotocol/codex-acp@2.13.0`, only when the machine itself reports the
  adapter missing. The package brings the Codex CLI it depends on, and a Gaffer chat runs that copy; the machine's own `codex` shows that Codex is there and runs terminal sessions. An older connector that reports nothing,
  and an account whose chat is off, get no hint.
- **A machine with an older adapter** (1.x, below 2.6.0) says it needs an update and is offered no chat, when the machine can read the version
  from the npm package that owns `codex-acp` (it runs nothing to do so). Where it cannot, the start is refused with the version it found, the version needed, and the same install command. A chat that was already
  running keeps running on the adapter it started with. The version is checked again whenever the chat is reopened. After reet restarts on an
  updated machine it comes back in the mode the person last chose, now under 2.x's meaning of that mode; Continue with history opens it in
  `read-only`. On a machine still on 1.x either is refused.
- **The terminal launch** is a separate path; see [launch requests](terminal-launch.md).

What was measured, and where: the descriptor claims, the effort and model sweeps, the stored-conversation replay and the image block, in the
[probe report](research/structured-adapters/probe-report.md).

**Not measured:** a signed-in Codex turn (none has been run, so the chat is not on by default); whether a real model accepts or understands an
image; the models and efforts a real account is offered (the lists above come from the adapter signed out and can differ); whether a Codex
chat's id opens in `codex resume`; a turn with tool calls, an approval, usage or a steer on any 2.x adapter, and 2.13.0 at all (what each 2.x mode asks for, usage on a turn with tool calls and `promptRequired` are read from its source; 2.6.0's mode ids and unstored-session error were measured signed out, and its stored-conversation, image and model turns against a stand-in); typed questions (`request_user_input` is not mapped, so the descriptor reports none). The first-run
[device checks](device-checks.md) say what to record to close the signed-in gap.

### Gaffer chats still being verified: Claude Code and Codex

Claude Code and Codex chats are built end to end but not yet checked with a signed-in account, so each account turns them on
for itself. In **Settings > Agents**, the group *Chats still being verified* has a box for each. The choice is stored
with the account in reet's database, takes effect at once, and is read by every signed-in account but changed only by a
writer. Until an account turns a chat on, its machines' descriptors show that agent as unverified, whatever is installed
there, and a request to start one is refused as not advertised. No environment variable decides this.

A machine needs the agent's chat adapter installed (`claude-agent-acp` or `codex-acp`) and a controller that advertises
`chat-gate-v1`, the feature that says the controller applies the setting. A connector reports these two agents as available
only to such a controller; toward an older one they stay unverified, because it could not hide them from an account that has
not turned them on.

With a chat on, the descriptor reports that agent as available and the browser offers its chat beside OpenCode. A Codex chat
starts in `read-only` and carries the approvals control; `workspace-write` and `agent` are chosen per chat and `agent-full-access` is never
offered. What Claude Code reports, and what was and was not measured, is in [Claude Code in Gaffer](#claude-code-in-gaffer).
Without a login on that machine, the first prompt comes back naming the sign-in step — "Sign in to Claude on
that machine first." or "Sign in to Codex on that machine first." — and the turn ends without an edit or command. That refusal
carries `code: "login"` on its status event, so the chat heads it *"{agent} needs a sign-in"* instead of *"could not
continue"*: it is a step a person takes, not a fault to diagnose.

The switches are not a support statement. The device and login checks that would make these chats on by default, and the
ledger that records them, are in [Device checks](device-checks.md).

An explicit list is authoritative: a missing tool or an empty list does not fall
back to machine-wide flags. Older peers omit the list and retain the OpenCode-only
behaviour. New descriptors are never sent to an older controller. Launches and
history continuation both enforce the per-agent result; stored history must also
belong to the same account, machine, tool and folder, from a closed reet session.
No transcript, database migration or new execution control is introduced.

A live Cline chat also shows a **Source** control beside **Chat model** when the session reports more than one billing source (Usage-Billing, ClinePass, or another id Cline reports). Choosing one is a confirmed switch: the connector reads the value back, and a switch that Cline refuses leaves the chat on its previous source with a plain sentence, and one it does not confirm leaves the source shown as Unconfirmed, because the change may already have happened. The model list then follows the new source. The control is disabled while a turn runs, and its star saves or clears the default source. When a chat stops for lack of credit, the error names the other sources the session offers. A source switch may be remembered by Cline for the whole machine rather than for this chat alone; that is not yet checked.

The live chat's **Model** dropdown and **Make default** control appear only when that agent's available descriptor offers model switching. The dropdown lists the machine's models, any live selector values, favourites and suggestions, and choosing one applies it at once; **Other…** accepts a model the machine did not list.
An explicit descriptor overrides machine-wide flags; an older OpenCode peer must report `acpModel`. Without that capability, the pane does not request
model options or favourites, and provider-error guidance does not direct the person to a missing model control. A capability update applies to an open
pane: removing support hides the control, clears its option list and retires pending lookups. A delayed reply cannot repopulate a later control.
A live model change is reported as applied only after the adapter confirms it. OpenCode keeps its legacy acknowledgement when the option list is
omitted; an explicit list must contain one valid model value. Claude requires that read-back. Incomplete or ambiguous replies clear the confirmed
model and retained status detail, and show a notice. The controller also clears its stored model if an acknowledgement is lost after sending; busy or pre-send failures leave it
unchanged. The person can choose a model again; the conversation and approvals are preserved.
On connectors that negotiate `acp-live-controls-v1`, Gaffer reads the active session's configuration selectors.
**Model** can change during a turn when the agent advertises a model selector, and **Effort** appears only for the
session's advertised `thought_level` choices. Changes use `session/set_config_option` and show success only after a matching
read-back. A model can change the available effort values, so the whole selector snapshot is refreshed. An ambiguous reply
shows the value as unconfirmed. Permission and approval modes remain separate controls. Confirmed model and effort values
are saved for connector restart and in-place reconnect; a saved effort must be accepted before a reopened chat is ready.
Older connectors keep the existing idle-only model control and do not show an effort selector.
A connector that also negotiated `acp-model-catalogue-v1` sends the agent's whole catalogue in the model selector (Cline
reports 307 ids); one that did not keeps the 16 values a live control reply was sized for, so an older controller never
receives a larger frame. Effort keeps its short bound either way, the session keeps every value across a reconnect, and the
picker filters as the person types.

The runtime controls endpoint is `GET /api/v2/terminal/sessions/{id}/chat/controls`; `POST` accepts
`{"action":"set","configId":"effort","value":"high"}` using an ID and value reported by that exact session.
Only model and thought-level selectors are accepted. Static installation descriptors do not authorise a runtime switch.

`GET /api/v2/terminal/sessions/{id}/chat/commands` reads the slash commands the chat's agent last announced
(`available_commands_update`), as `{"commands":[{"name":"review","description":"…","hint":"…"}]}`. Each announcement replaces
the list and an empty one clears it; the machine keeps it in memory only. The agent's text is untrusted and bounded: at most 64
commands, a name of 1 to 64 letters, digits, `:`, `_` or `-` (no leading slash; the first of two equal names wins), a
description of at most 300 bytes and a hint of at most 120. An entry outside those bounds is dropped, not the whole list. The
machine and the controller both need `acp-commands-v1`; for an older machine the read answers an empty list with
`"code":"chat_commands_unsupported"` and a sentence to show.


## Images returned by an agent

Gaffer displays PNG, JPEG, GIF and WebP images returned by the agent, including screenshots and image resources from tools.
It also captures a file preview when a completed read or write names an image, or an agent message contains a local Markdown
image reference. A file fallback captures the current file when that update arrives; it is not a claim about an earlier file
version. The agent must explicitly return or reference the image: reet does not scan folders for new files.

Select a thumbnail to open it at full size; Escape closes it and restores focus. Images load as they approach the viewport.
Offline loads offer Retry. Unavailable or expired previews keep their filename; ask the agent to read or recreate the image.
A chosen unsupported format or oversized image is labelled instead of silently disappearing.

This requires `acp-previews-v1` on an upgraded connector. Only opaque IDs scoped to the account/session reach the image API;
browsers cannot request arbitrary machine paths. Local file captures must be regular files owned by the connector user,
inside that user's home or temporary folder. Links cannot escape those roots. Remote URLs and SVG are not fetched.
The controller validates chunks and the completed content hash before serving bytes with the image type and no caching.

Each image is at most 5 MB, 16,384 pixels on either edge and 32 million pixels total. The connector's private cache holds at
most 64 MB and 1,024 files, evicting oldest snapshots first. Reads refuse images older than 24 hours; expired files and empty
session directories are removed on the next capture. The cache survives connector restarts. Image bytes are fetched separately
from bounded conversation history, whose existing retention limits remain in place.

## Starting one

Both **Start an agent** dialogs and the backlog composer include **Model** and **Effort**. Models use the machine catalogue,
your favourites or a configured model ID. In Gaffer, effort suggestions come from the selected agent's advertised
thought-level options on a connector that negotiated `acp-start-options-v1` (`acpStartOptions`). When the descriptor
names no thought levels but the connector did negotiate start options, the dialog offers low, medium and high, because
the live session may still report them. Older live-controls connectors that did not negotiate start options must be
upgraded before they can accept effort in a new chat, and their selector shows **Agent default** with an explanation. A
chosen effort is confirmed against the actual selected model before the chat becomes ready or receives the opening
prompt; an unsupported choice refuses startup rather than silently falling back. The terminal
interface keeps its existing effort mappings. Backlog save, edit, reload and Start retain both selected values.


In **Start an agent**, choose OpenCode on a machine that advertises `acp`. The **Session** choice is **Chat** by
default; choose **OpenCode TUI** for the terminal UI. The **Model** control chooses the model for the chat; leave it at
**Agent default** to use the model configured in OpenCode. Effort stays at Agent default unless this connector advertises a choice and you select one. A chosen model also turns on OpenCode's prompt cache key for its provider, so the repeated part of a chat is billed at the cached rate; the other agents cache by their own default, and reet removes no environment variable that would disable theirs. The opening prompt becomes the
first message. The dialog states that the folder's `.opencode` plugins run when it starts, and that a chat can be
restored after reet restarts on the machine.

The session appears in the usual list with its title and state. Its screen opens on **Chat**. The header's **Chat / Terminal** control preserves the running agent where the connector and session support shared native views (currently the pinned OpenCode 1.19.5 path). Unsupported sessions explain why Terminal is unavailable. Details honours saved layout; infrequent controls live in **Session actions**.

Closing the tab or **End session** ends the reet session and its process. Losing the
control connection detaches it without killing the agent; the next connection adopts the running session. If the agent
closes its protocol output, sends an oversized frame or does not take a message reet sends it within 15 seconds, reet
ends that process
so the chat can be recovered instead of waiting on an unusable connection. When an agent exits, reet retires its descendants
and allows up to two seconds for final protocol messages to reach the event sender. A sender blocked beyond that bound can
still lose those messages; it cannot keep the exited process appearing live indefinitely. A provider failure found in the agent's local
log also ends the process if it ignores cancellation, while keeping the provider error visible. The next connection drains events
queued while it was away. Recovery puts the retained pending approvals and current status after that buffered output, so a full queue
cannot immediately evict the recovered card during replay preparation. If output continues during a stalled replay, the queue discards old output
before current pending approvals and the latest status. It retains the original approval token and command, keeps resolved approvals
resolved, and uses the existing 1,000-event / 256 KiB queue limits, including after a failed send. Where typed questions are negotiated,
recovery also restores already delivered pending questions with their original tokens and complete schemas. Their schemas count against the same
queue limit. Resolutions while detached settle the retained waiting state; a replacement controller without question support receives no question
frames and the connector cancels pending questions. Questions first asked without a live recipient are still cancelled. This recovery does not enable
typed questions: form capability remains off pending the device checks. Restarting the agent process, or rebooting the
machine, is followed by the connector reopening the chats it was running from OpenCode's own store
([below](#recovery-after-a-connector-restart-or-reboot)).

## The transcript

Every tool call is one row: a state dot, its kind (**Bash**, **Read**, **Edit**, **Search**…), the command or the file path
relative to the session's folder, and the line count, duration and status. Where the connector can read them it also shows
the added and removed line counts; opening the row reveals the full command, output or unified diff and any reported paths.
A failed row opens on its error; the rest stay folded so a long turn reads as a list rather than a wall of output.

The connector sends those tool details only to a controller that negotiated **`acp-tool-details-v1`**; an older controller
receives the plain tool event and the row falls back to its title and location. Thinking is a quiet, foldable aside that
stops running when the turn waits, finishes or stops. An agent message keeps its headings, lists and quotes, and its fenced code is rendered in its own block; an approval
remains the one card that asks for an answer. Once answered, it folds into its tool's row as an **Allowed**, **Denied**,
**Timed out** or **Closed** pill; expanding the row shows the agent's reason and your answer above the command and output.
An answered approval with no matching tool row stays a card of its own.

## Gaffer’s work update

Above the message box, Gaffer is a compact block portrait with a front-facing tweed flat cap, blue eyes and short stubble.
Brief, smooth gestures follow the agent’s activity: a thoughtful pause while planning, a glance and glasses for reading,
a magnifying glass for searches, a pencil for edits and a stopwatch for commands. Gestures take one to three and a half seconds and then settle,
with irregular 18–32 second rests during active work. Only an occasional blink loops. Contextual Yorkshire quips rotate
every 30 seconds during active work without immediately repeating; status changes get a relevant quip immediately.
They are presentation copy, not extra instructions sent to the agent or evidence of work completing.

Gaffer moves like a person: nods, leans, glances and startles, never tilting his whole body, which the sprite would
turn into a rocking shoulder line. Click Gaffer (or focus him and press Enter or Space) for a contextual quip and a short
flinch, double nod or glance in whatever he is already doing. A click never swaps the scene, so a half-finished cup of tea
stays a cup of tea. Clicks closer together than about two thirds of a second are ignored, so they cannot continually
restart him. After at least 15 seconds away from a session,
returning catches him with a brew during active work or asleep after a finished turn or session, before he startles or
stretches awake. This works when switching sessions as well as leaving the tab; short focus changes do not trigger it.
An error, failed session, lost connection or pending decision always takes priority over a tea break or nap.

The update uses the chat stream to show the current tool and target. A disclosure lists the five latest tool calls
in this turn with their reported states, alongside counts of completed, active (pending or running) and failed tools.
Thinking is excluded from those counts. Truncated history is labelled as recent activity. There is no estimated
completion percentage. The timer is labelled **in view**: it starts when this view first sees the agent active,
includes waits and reconnects, and freezes when the turn finishes or stops. It is not the full duration of a turn
that began before the chat opened.

Approvals, questions, errors, stopped turns and reconnects override working messages. Reconnecting labels the tool
counts as last seen, and finishes as a compact handover without claiming checks passed. Working, waiting and finished
states have distinct decorative expressions. **Pause Gaffer animation** keeps him still for this view while quotes and
factual updates keep arriving. **Minimise** folds the card into one line: the portrait, the status, Gaffer's own quip (or
the handover once a turn finishes) and the done, failed and unfinished tally. The chips, job sheet and byline return when you
expand it. A waiting approval or question keeps that one line with an amber edge, and a snag with a red one. Cards start
minimised; **Account → Profile → Appearance → Gaffer progress card** chooses **One line** or **Full card** as the starting
view across browsers, and a card's own button overrides it for that card until it closes. In light mode the portrait is
drawn as dark line-work around a light face, so it reads the same as in dark mode.
**Account → Profile → Appearance → Gaffer animation** saves the animation preference
with your account across browsers. Turning it off never hides Gaffer, quirky quotes, live updates, activity or the
handover and job sheet. The device’s reduced-motion preference also disables all Gaffer motion without silencing quotes.
The avatar is decorative, changing facts are announced politely, and timers and quips do not repeatedly interrupt
screen readers. Hidden tabs pause the decorative work.

When a turn finishes, stops or reports an error, Gaffer gives the handover himself, in his own card: his speech line
quotes a bounded plain-text excerpt of the agent’s final handover (three lines, with **Read more**), and a row of chips
shows completed, failed and unfinished tool calls and files changed. **Job sheet** in the footer opens the rest: snags,
a next step, reported file operations and recorded command statuses. It is closed by default so the conversation keeps
its height. A completed tool call alone does not establish that tests passed. An opening plan or an earlier turn’s
answer is never presented as the handover for unfinished work. Missing handovers and truncated history are called out.

The live summary covers the latest prompt. When the session ends, **Whole session** covers all activity still held in
the conversation, with the latest handover and a reminder to start a new session to continue. Earlier activity beyond
the bounded history is unavailable. The summary waits for replay to settle, disappears when new work starts, and
can be hidden to give the conversation more room. It uses the existing stream without a model call or stored report.

Approved appearance and placement, with illustrative session content. All poses use the same front-facing cap with its peak centred above the brow:

![Gaffer working](images/ui/gaffer-working-desktop.png)
![Gaffer session summary](images/ui/gaffer-summary-desktop.png)

The activity, tea-break, sleeping, error, approval and click mocks share the same avatar:

![Gaffer activity and return mocks](images/ui/gaffer-personality-mocks.png)

For the interactive scripted preview, run `node tests/serve-fixture.mjs gaffer-review` from `web/`.

The review fixture at `web/tests/fixtures/gaffer-progress.html` uses the real chat pane with a scripted stream. It has
controls for work, approval, question, reconnect, failure, finished and ended states and both themes. It never contacts a
provider or changes a project. Run it with `node tests/serve-fixture.mjs gaffer-progress` from `web/`.

## What the agent has used

The status line above the message box ends with what the chat's agent reports using. When the agent says how large its
context window is, the line reads **Context 55% left** with a small meter, and turns to the warning colour at 15% or
less. When it reports tokens but never its window, the line shows the chat's tokens instead (**85k tokens**). Hover, or
read it with a screen reader, for the detail: how many tokens of the window are free, and the input and output tokens
of the chat's finished turns added up, with cached tokens counted apart.

- The figures are the agent's own, passed on as numbers. reet attaches no price, and they are not a plan or
  rate-limit allowance.
- An agent that has reported nothing shows nothing: never a zero.
- The line is read when the chat opens, whenever its status settles (an agent reports a turn's tokens as the turn
  finishes) and every half minute while it works. A read that fails keeps the last figures.
- It is the controller's own record (`GET /api/v2/terminal/sessions/{id}/chat/usage`), so an ended chat, or one whose
  machine is away, still shows its last figures. No machine is asked.
- The machine and the controller both need `acp-usage-v1`; an older machine reports nothing and the line stays empty.
- Reasoning tokens and the agent's own cost ride on the same report with `acp-usage-v2`, which both need as well. A
  machine sends them only to a controller that advertises it. The controller adds reasoning tokens up like the others
  and replaces the cost with each new figure, because agents report it as a running total for the session. They are
  kept for the [Usage page](usage.md); this line shows no price.
- Every report that carries tokens is also dated, so the [Usage page](usage.md) (More → **Usage**) can add them up
  per agent for today, 7 days or 30 days, with the sessions behind them, even after a chat is removed from the history.

The field names reet reads (`used` and `size` on a `usage_update`; `inputTokens`, `outputTokens`, `cachedReadTokens`
and `cachedWriteTokens` on a finished turn) were checked against the published Agent Client Protocol schema
(`@agentclientprotocol/sdk` 2.6.0) and against the Claude adapter's published source (`claude-agent-acp` 0.107.0),
which uses the same names. Which other agents send them has not been observed on a signed-in run. `thoughtTokens` on a
finished turn and `cost` (`amount` and `currency`) on a `usage_update` are read as the adapters' published source
describes them (see the [agent compatibility audit](research/agent-compatibility-audit.md)); none was measured on a
signed-in run.

## The seven conditions

The controller never runs OpenCode. The connector starts `opencode acp` as its own process, one per reet session, in the session's
folder, as the connector's user. All seven conditions are mandatory:

1. **reet owns the permission config.** `OPENCODE_CONFIG_CONTENT` asks for edit, bash and external-directory permission at
   top level and for `build`, `plan`, `general` and `explore`; `task` and `webfetch` are denied; `default_agent` is `build`.
   `OPENCODE_DISABLE_PROJECT_CONFIG=1` ignores the repository's config. The inherited environment is scrubbed of every
   `OPENCODE_*`, so `OPENCODE_PERMISSION`, `OPENCODE_CONFIG` and `OPENCODE_CONFIG_DIR` cannot override it. After
   `session/new`, the connector refuses to continue unless the mode is `build`. OpenCode's own agent-mode switching is not
   offered; approval mode (Ask me or YOLO) is separate and can switch while a chat runs.
2. **A random server password.** Each process gets a fresh `OPENCODE_SERVER_PASSWORD`, so another local process cannot
   approve permissions through OpenCode's local HTTP API. A tool the person approves runs as the same user and can read its
   own environment, including that password; this is accepted for slice 1.
3. **No subagents.** `task: deny` removes the `task` tool. OpenCode does not forward a subagent's permission request over
   ACP, so allowing subagents would hang the turn and hide an approval.
4. **Deadlines.** One card waits at most five minutes, and says how long it has left. A turn with no outstanding tool or
   approval is cancelled after ten minutes without an agent event and says "still working" after twenty seconds of silence. A running tool can be quiet
   without being stopped; once it finishes, the silence deadline applies again. Every turn still has a two-hour hard cap.
   Leaving and returning to the chat does not change those deadlines. If OpenCode logged a provider error during that
   silence but did not send it over ACP, reet shows the error and stops the turn instead of waiting for the ten-minute
   deadline. On cancel or timeout reet closes its own cards and sends `session/cancel`, because OpenCode never withdraws
   an outstanding `request_permission`.
5. **An allowlist environment and opt-outs.** Only PATH, HOME, XDG directories, TMPDIR/TEMP/TMP, locale, timezone and the
   connector's own OpenCode settings reach the process. `SSH_AUTH_SOCK`, `DISPLAY`, DBus, GitHub/cloud tokens and shell
   settings do not. The model fetch, autoupdate, default plugins, LSP download, Claude Code compatibility and external
   skills are off. In a chat OpenCode therefore loads only its own skills folder, and the Skills picker marks only
   those skills for insertion; skills in the shared or Claude Code folders work in its terminal session instead. OpenCode may still install `@opencode-ai/plugin` from npm in the background; the probe saw that with the
   opt-outs set. OpenCode reads credentials from its own auth store or from the verified provider keys reet forwards
   (`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, the Google/Gemini keys, `OPENROUTER_API_KEY`, `OPENCODE_API_KEY`); no other
   inherited variable reaches it.
6. **Trusted folders.** If `.opencode/plugin*` or `.opencode/package.json` exists, the machine refuses Gaffer unless the
   start carries the person's trust confirmation. The Start dialog always shows the warning and sends the confirmation
   when Gaffer is chosen. An unreadable `.opencode` refuses Gaffer rather than hiding a plugin.
7. **The version floor.** The connector runs `opencode --version` and requires at least `1.19.5` before it starts a process.
   ACP's `initialize` must also report protocol 1, the agent name `OpenCode`, and a version at or above the floor; a newer
   release is accepted, but lowering the floor needs a fresh probe.

## Reopening a reet session and history

A structured session row keeps OpenCode's own session id (`ses_…`) once the machine reports it. The controller also keeps a
bounded transcript of the conversation it has shown, restored with the session after a controller restart. What happens when
a chat closes depends on how it closed and on what the machine supports.

**A lost or crashed chat reconnects in place.** On a machine that negotiated `chat-reattach-v1` (it requires `acp-v1` and
`acp-history-v1`; the capability is `chatReattach`), a chat that is `lost`, or `exited` without a person ending it (its agent
process died), with a saved id comes back by itself,
in the same reet session: same row, same URL, same transcript. OpenCode has reattached under this rule from the start;
another agent is asked only when its own descriptor claims reattach on a connection that negotiated
`acp-agent-reattach-v1`, so a connector that can only reopen OpenCode is never asked to reopen another agent's chat.
The browser makes one automatic attempt per session per page
load. The pane shows **Reconnecting to your conversation…** with the composer disabled and the Gaffer card reconnecting,
and the conversation stays visible. The controller sends the machine a `chat_reattach` message that carries the row's launch
data (folder, model, YOLO, saved id, trust), and the machine runs `session/load` on the saved conversation. The
replayed conversation is dropped because the controller already holds the transcript; the chat's idle status and any tool
that was left running (shown as interrupted) are forwarded. A reply that was running is stopped, so the chat needs a new
prompt. If the machine still has a live process for the conversation, it adopts that process instead of restarting it.
A different reet session that already owns the same conversation is refused: "This conversation is open in another session."

A project's variables are looked up again, so a chat that is started again gets them as they are now. If the machine cannot
give it one of them, or its reet is too old to, the chat is not reconnected and the reason says so (409
`project_variables`). A chat that was still running keeps those it has.

The controller stores what a chat says, so the machine replaces each value of the project's variables in it with
`[hidden: NAME]` before it is sent: in replies, thoughts, tool calls, approvals and errors. It also hides the values that
the chat, or the conversation it continues, was given before, until reet restarts on the machine. After that, an agent can
still repeat a replaced value from its own history. `[hidden: start of NAME]` is where a text broke off in the middle of
a value. A value of under 8 characters is not hidden, nor is a copy that was encoded, shortened or spread over lines,
nor one that a person types into the chat after it starts. A value split across two messages is only partly hidden. What
an agent sends to reet itself, with a connection or token you gave it, is not hidden.

**Continue with history** and a switch from a terminal bring the earlier conversation into the chat. If reet cannot tell
which values the conversation holds, because reet has restarted since or the conversation began elsewhere, it leaves the
conversation out and says so in the chat. The agent still has it. This does not happen to conversations that reet has only
started as chats without variables, nor on a machine that has never kept any.

A project cannot set a name that an agent reads to choose its account, provider or settings, such as `CODEX_API_KEY` or
any that starts `OPENCODE_`, `CLAUDE_`, `AGY_` or `XDG_`, nor one that changes how programs start or which sign-in they
use, such as `BUN_OPTIONS` or `GH_CONFIG_DIR`. Saving one is refused with the reason. One saved before its name was
refused stops every start, in a terminal and a chat alike, until it is removed from the project.

If the attempt fails, the pane shows the reason (announced as an alert) with **Start a new chat**, and **Try again** where a
retry can help. Nothing is created or changed by a failed attempt: the row stays as it was. The ended-chat notice also offers a manual **Reconnect** button, and the
session header menu no longer offers the new-row **Continue in Gaffer with history…** for a chat that can reconnect.

The controller runs one reattach per session and trust at a time (concurrent callers with the same trust, such as two
tabs or a double click, join the same machine call). Two calls with different trust can be in flight at once (an
automatic attempt and the click in another tab, say); the machine serialises them: the second adopts the chat if the
first already has it running, or is refused as still starting. The controller bounds it at 75 seconds ("Reconnecting took too long. Try again."), never creates a row, and allows the
`lost`/`exited` to `running` change for structured chats only (the exit code is cleared). The route
`POST /api/v2/terminal/sessions/{id}/reattach` takes an optional JSON body: none, `null` or `{}` reconnect without folder
trust, and `{"trust": true}` confirms the person trusts the chat's folder for this request (the audit event
`chat-reattach` records `trust`). Any other body (malformed, an unknown field, a non-boolean `trust`) is
refused with 400 before the machine is asked. A trusting and a non-trusting call never join each other's machine call.
The controller never stores the confirmation: each click is one request. The machine keeps the folder trust a chat
was started with in its restart record, as it does for any chat started with trust (a new chat in a trusted folder, or
Continue with history), so after its own restart it reopens that chat with that trust, with no click, and puts it back in
the agent mode you last chose; the record is kept
up to 7 days or 3 failed reopens. A later in-place reconnect from the controller asks again.
The route answers 204, or an error with one of these codes:

| Code | Status | Sentence | Try again |
| --- | --- | --- | --- |
| `chat_reattach_unsupported` | 409 | "Update reet on this machine to reconnect this chat." (machine without the feature or history), or "This chat cannot be reconnected in place." (the agent cannot reconnect a chat here) | no |
| `chat_reattach_ended` | 409 | "This chat was ended. Continue it with history as a new session." | no (quiet when automatic, see below) |
| `chat_reattach_not_closed` | 409 | "This chat is still running." | yes (quiet when automatic) |
| `chat_reattach_no_conversation` | 409 | "This chat has no saved conversation to reconnect." | no |
| `chat_reattach_folder_unknown` | 409 | "The machine has not said which folder this session works in. Update reet on it, or reconnect it, and try again." (its worktree is not on record, and it is never started in the project's own folder instead) | yes |
| `chat_reattach_archived` | 409 | "This chat was archived, so its history is gone." | no; nothing to continue |
| `chat_reattach_starting` | 409 | "Still reconnecting. Try again in a moment." (the machine is still starting this chat) | yes |
| `chat_reattach_conflict` | 409 | "This conversation is open in another session." | yes |
| `chat_reattach_yolo_not_allowed` | 409 | "An owner or admin can allow YOLO for this account in Settings." | no |
| `chat_reattach_yolo_refused` | 409 | "YOLO is turned off on this machine, so this YOLO chat cannot be reconnected." | no |
| `project_no_yolo` | 409 | "Site does not allow YOLO, and this chat was on it. Continue it on Ask me as a new session." (with the project's name) | no; **Continue on Ask me** is offered |
| `project_no_yolo_unread` | 409 | "reet could not read whether this project allows YOLO, so nothing was changed. Try again." (or "whether Settings allows YOLO") | yes |
| `chat_reattach_capacity` | 409 | "This machine has reached its session limit." | no |
| `chat_reattach_trust` | 409 | "This folder has agent plugins, which run as code on this machine, so reet did not reconnect automatically. Reconnect only if you trust it." with a `detail` naming the plugin files | no; **Trust this folder and reconnect** and Continue with history are offered |
| `chat_reattach_failed` | 502 | "The machine did not bring this chat back. Try again, or start a new chat." | yes |

A wait that times out or finds the machine offline answers 503 "Reconnecting took too long. Try again.". A YOLO chat is a
YOLO launch: the controller checks the account's **Allow YOLO** setting, then the project's `noYolo`, before it asks the machine. The machine marks a
"still starting" conflict with the result detail `starting` (the only detail a `conflict` result may carry) only for a
controller that advertised **`chat-reattach-detail-v1`**; any other controller gets a plain `conflict`. A plain
`conflict` means another session owns the conversation. Because the marker is negotiated, the controller and the machine
can be updated in either order; an older controller shows its old "open in another session" wording for that rare
moment.

**A chat a person ended is never reconnected in place.** The machine answers a person's **End** of a Gaffer chat with
`exited` (code 0); the controller records that close of an `end_requested` structured row as `ended` (no exit code). Rows
ended before this was recorded are stored `exited` (or `lost`, when the machine went away before it answered); the
controller refuses a reattach of any row that has an end operation with `chat_reattach_ended`. When an automatic attempt
gets that answer, the pane falls back quietly to the ended note with **Continue with history** (no failure card), and the
header menu offers **Continue in Gaffer with history…** again. A manual **Reconnect** or **Try again** refused this way shows the failure card with the server's message, **Continue with history** and **Start a new chat**, and no **Try again**.

**An ended chat starts a new session.** A chat that a person ended (`ended`, or refused as ended) keeps **Continue in Gaffer with history…**. That
creates a **new** reet session row with `resumeAcp` set to the old id; the old row stays in history. The machine runs
`session/load` with the same folder (its worktree, for a chat given one, which is kept while the new row works in it), checks mode `build`, and replays OpenCode's stored conversation before the new Gaffer
is ready; the replay is read from OpenCode, so a machine whose OpenCode store is gone cannot be continued with history.
A continuation row whose create operation failed cannot itself be continued, so repeated clicks no longer pile up rows.
Nor can a chat given a worktree its machine never named: the only folder on record is the person's own checkout.

**Older connectors keep the manual path.** A connector that did not negotiate `chat-reattach-v1` is never sent
`chat_reattach`. For lost, exited and ended chats with a saved id and history support, the ended-chat notice offers
**Continue with history**, which uses the same new-row continuation as the actions menu, keeps the original folder and
model, and sends no prompt automatically. The browser runs one continuation per saved conversation at a time, never
alongside an in-place reconnect of the same chat. The old row's pane shows "Starting a new session…" until the create
returns, then the browser switches to the new row; a failure is shown in that pane. If the reply is uncertain, clicking again checks the same operation id. A reload refusal
leaves the old transcript and both recovery and fresh-chat choices visible. Without a saved id or verified history support,
the notice offers a new chat.
The machine refuses a second load while that conversation already has a live or starting process. A successful manual
continuation replaces its older restart record so the next connector start restores one copy.

**Limits of reconnecting.**

- Automatic reconnect never sends a folder-trust confirmation. A folder with OpenCode plugins is refused with the trust
  message; the pane shows the plugin files and offers **Trust this folder and reconnect** (in place: the same row, URL and
  transcript, with the same "Reconnecting to your conversation…" state), the explicit **Continue with history** (a new
  row that confirms trust, as the manual path always did) and **Start a new chat**, without **Try again**. Only a click on
  **Trust this folder and reconnect** sends `{"trust": true}`, as one request; the controller does not keep it, so a later in-place reconnect asks
  again (the machine's own restart restores a trusted chat as it does any chat started with trust, see above). The card
  shows only the plugin files from the machine's detail. A trusted attempt refused for another reason shows that reason as usual. The header menu offers **Continue in
  Gaffer with history…** again for that chat.
- A YOLO chat is refused, not downgraded, if the account or its project no longer allows YOLO, or the machine's local
  YOLO consent is off. When it is the project, the card offers **Continue on Ask me**: Continue with history under
  another name, so a new row, which never carries YOLO.
- While the machine is offline the pane shows the idle ended note, not a waiting state, and a failure uses up the one
  automatic attempt (**Try again** or **Reconnect** still works).
- Claude and Codex chats are not covered.
- Recovery depends on OpenCode's saved history being present on the machine.

Replayed tools left `pending` or `in_progress` are shown as interrupted, not as still working. Pending approvals are not restored; a new prompt starts cleanly. The controller will only load an id that belongs to one of the account's own closed
structured sessions on that machine, so a crafted `resumeAcp` cannot read another project's OpenCode history.

A connector that predates `acp-history-v1` can still run a new Gaffer, but it does not report or accept an OpenCode session
id, so its reet sessions have no Continue action. The `acpHistory` and `chatReattach` capabilities are sent only to a controller
that negotiated the feature, and the older controller's strict decoder never sees the new fields.

## Images

In Gaffer, **Attach image** (or paste/drop) uploads the file to the machine over the launch-upload route, then sends
the image with the prompt: the connector reads its own uploaded file and embeds the bytes as an ACP image
content block. The agent sees the image itself, not a path it has to open with a tool, so no extra read approval is needed.
The prompt can be images alone. Limits are PNG, JPEG, GIF or WebP, 5 MiB each and at most eight in one prompt. Uploads live
under the machine's private `launch-uploads/` folder and are removed by the existing 24-hour sweep.

A connector that predates `acp-image-v1` keeps the old behaviour: the prompt carries the absolute path as text, and an
agent that needs the image opens it with its own read tool. The controller never sends the image fields to such a machine.

## Approvals

The card names the tool, the folder and, for a command, the full command text; for an edit it shows the whole-file diff
from the permission request. The machine cuts a diff or command that is too large for one control frame and marks the card
truncated, as it does a path over 1 KiB; **Allow** actions are disabled then, only **Deny** is available, and the controller
refuses an allow for such a card and never answers one from an earlier session approval. The browser never sends the agent's own
`allow_always` option. An unknown answer is treated as Deny.

A card offers **Allow once**, **Deny**, and, when the card names a command or a path, **Allow this command/file for this
session**. The last choice is remembered by the controller for that chat only, by exact command or path and tool kind:
a repeat is answered automatically, every automatic answer is audited as `session-allow`, and the approval is forgotten
when the chat ends, is archived or the controller restarts. It never widens to other commands or files, and it is never
sent to the agent as `allow_always`.

A card is for one tool call. Answering it closes it; a later call asks again unless the person allowed that exact
command or file for the session. The agent's completion update and the person's answer both appear in Gaffer.

## Switching Ask me and YOLO while it runs

A structured session's header shows **Ask me** and **YOLO** for a live chat on a machine that negotiated
`acp-approval-v1`. Switching to YOLO asks for the same per-session confirmation as a launch and passes the same gates:
the account's Allow YOLO setting, the project's `noYolo` (409 `project_no_yolo`, or `project_no_yolo_unread` when either
cannot be read), the machine's `yolo` capability and the agent's reviewed YOLO option. The controller
then sends `acp_mode`; the connector sets its own auto-answer for this chat and answers any card already waiting (a Codex chat is answered only in the modes that ask the person, and a card in "Let Codex decide" is left to you). The
store's `yolo` flag, the YOLO badge and the audit (`yolo-mode`, then one `yolo-allow` row per turn that counts the answers given in it) follow. Switching back
to Ask me stops the auto-answer immediately, and never reads the project's setting. Where the project has `noYolo`, the
confirmation gives that as the reason and cannot be accepted. A connector older than `acp-approval-v1` reports no `acpApproval` capability,
so the switch is not offered; terminal sessions keep the mode they launched with. A refusal is sentence-shaped and leaves
the mode as it was.

## Switching between Gaffer and the agent's TUI

The primary **Chat / Terminal** header control is a view change, independent of runtime mode. For a supported chat, it attaches a disposable native client to the existing worker and conversation. Returning to Chat preserves its draft and stream. Closing the terminal client leaves the worker running. Service credentials remain local to the connector.

When the shared terminal view is not available, the header's **Terminal** button (and **Chat**, from the agent's TUI) switches with a confirmation instead. It stops one process and starts another on the same saved conversation, loses terminal scrollback and can take a few minutes. The restrictions below apply to that switch, not to the shared view.

- **Only reet-started sessions return to Gaffer.** Going to Gaffer needs the agent's session id, which reet
  records only for a session that started (or has been) in Gaffer. A session started in the agent's TUI keeps the
  **Chat** button disabled: "This session started in the agent's TUI, so a chat cannot pick up its
  conversation." Going the other way needs the same id: a Gaffer session whose id was never recorded keeps
  the TUI button disabled, and the controller refuses it too: "This session has no saved conversation yet, so it
  cannot move to the agent's TUI." The TUI opens on that id with the agent's own resume flag (`claude --resume`,
  `codex resume`, `opencode --session`, `cline --id`, `agy --conversation`).
- **Idle only.** A chat with a running turn, an approval card or a question waiting does not switch: "Wait for the agent
  to finish or answer what it is asking." The controller refuses it too.
- **Work a turn left running stops with the switch, and the dialog says so.** A chat whose turn has ended while work the
  agent started is still running in the background (the adapter reports it as held work; the header says "In
  background") can be switched, because the person can accept that the work stops. The dialog adds a first line: "3
  tasks the agent started in the background are still running, and will stop." ("1 task ... is still running", and
  "Work the agent started in the background is still running, and will stop." while the chat is not open and only the
  list knows there is some). Nothing is refused for it: neither the controller nor the machine looks at held work.
- **`session-mode-v1` machines only** (and, for any agent but OpenCode, `session-mode-agents-v1`, which a connector that
  can open that agent's terminal on a saved conversation negotiates). A connector that did not negotiate it, has no chat history for the agent, or
  cannot launch the agent in a terminal (it is not among its launch tools) is not asked: "Update reet on this
  machine to switch between the chat and the agent's TUI." Only a running session can switch. Asking for the mode
  the session is already in changes nothing.
- **Never into the project's own folder by mistake.** A session given a worktree that its machine has not named here is
  not switched, or reconnected in place: "The machine has not said which folder this session works in. Update reet on
  it, or reconnect it, and try again."
- **YOLO stays YOLO, and is checked again.** A YOLO session moving to the OpenCode TUI starts it with `--auto`, so the
  switch is refused if the account no longer allows YOLO ("An owner or admin can allow YOLO for this account in
  Settings."), before anything is stopped. The way back to the chat is refused while **Allow YOLO** is off as well (409
  `project_no_yolo`, "YOLO is turned off in Settings. End this session, then continue it on Ask me."). A project with `noYolo` refuses it in both directions (409
  `project_no_yolo`), also before anything is stopped, because either way starts the agent again. The switch is audited (`session-mode`, with `yolo`), and a YOLO switch to the
  OpenCode TUI also records a `yolo-launch` event like a launch when the switch request is answered (a switch settled
  later by a reconnect is not audited).
- **A project's variables go with the session.** Either way starts the agent again, so it gets its project's variables as
  they are now. The switch is refused before anything is stopped where the machine cannot give one of them, still has a
  removed one to delete, or has a reet too old to give them (409 `project_variables`). If one is removed in the moment
  between that check and the start, neither side can be started and the session ends. The reason names the variable, and
  the session can be continued with its history.
- **Terminal scrollback is not carried over.** Gaffer rebuilds the conversation from OpenCode's own store with
  `session/load`, as **Continue in Gaffer with history…** does; the OpenCode TUI opens that conversation on a fresh
  screen.
- **The OpenCode TUI is stopped before the chat opens.** The machine waits up to five seconds for the TUI to exit after its
  tmux session closes. A TUI that has not exited by then is sent SIGTERM and, if it is still there, SIGKILL; the chat
  opens only once its process group is gone, so two OpenCode processes never share one conversation. If a TUI survives
  even that, no chat is opened and the session ends.
- **A failed switch says whether the session survived.** When the other mode cannot start, the machine restores the
  previous one and the switch reports "The session could not be switched. Try again, or end it and start a new
  session." When neither mode could be left running, the machine ends the session and the switch reports "The session
  could not be switched and has ended. Start a new session or continue it with history."
- **A switch cut short by a restart leaves one of the two.** The machine marks the chat's restart record, with the
  direction of the switch, before it stops either side, and clears the mark once the switch has settled. A mark that
  cannot be saved stops the switch before anything is stopped ("The machine could not save a note of the switch, so
  nothing was stopped. Check that its disk has room, then try again."). If reet on the machine stops in between (a
  crash, an upgrade, a reboot), its next start settles the switch before it reopens any other chat: it keeps the agent's
  TUI when tmux shows it still running, and otherwise opens the chat. A chat the switch was leaving comes back with the
  usual "This chat was restored after reet restarted on the machine." notice. A chat the switch was opening from the TUI
  says "reet restarted on the machine while this session was moving from the agent's TUI to Gaffer. It has opened here
  as a chat." below its earlier messages. The machine tells the server of the chat before the agent replays them (on a
  connection that attaches later, before anything else for that chat), and the server takes the session for a chat as
  soon as it reads that, so the replay is kept. If the server still has an earlier report of that session waiting to be
  read, it takes the session for a chat only after that report, and the replay can still be dropped; the conversation is
  intact in the agent's own store. While tmux does not answer (after a reboot it may start after reet) the machine keeps
  asking, with the session shown as it was: an end is sent once it answers, and a switch is refused as busy until then.
  When the machine's record of terminals cannot be read at all, it asks for a minute, then leaves the chat closed until
  its next start, at most three starts in all. It opens the chat without asking tmux only where no TUI can run: no
  terminal set up, or no tmux installed and no tmux server running. Rarely, a session whose TUI was kept can still be
  shown as a chat until the machine reconnects, if the server read the machine's list of sessions just before the TUI
  was found running.
- **Gaffer is as durable as any chat.** A session in the agent's TUI runs in tmux; once switched to Gaffer it is a chat
  like any other, so a restart of reet on the machine reopens it from its restart record (see
  [Recovery after a connector restart or reboot](#recovery-after-a-connector-restart-or-reboot)).
- **Folder trust when returning to Gaffer.** OpenCode project plugins run when Gaffer opens the session. If
  the folder has `.opencode` plugins and the request does not carry the person's trust, the machine refuses it before
  stopping anything: the OpenCode TUI keeps running untouched. The dialog then shows the plugin warning and an **I trust
  this folder** confirmation, and sends the switch again with the person's trust.

## Recovery after a connector restart or reboot

A machine upgrade restarts the connector, and a reboot does both. Chats used to end there. Now the connector keeps a
private record of the structured chats it was running, beside its terminal state, and the next connector process reopens
each one with `session/load` under the same reet session id. The controller then adopts the row instead of marking it
lost, so a session survives an upgrade or a reboot rather than asking for a new chat.

- **OpenCode keeps the conversation.** The record holds only which `ses_…` belongs to which reet session, its folder,
  model, approval mode and folder trust. The conversation itself is read from OpenCode's own store.
  A live model switch updates that record from the agent's confirmed model, even when it applies a different model than
  requested. An unconfirmed switch clears the recorded model so a restart cannot force an old choice back onto the chat.
- **Only chats that were live are reopened.** Ending a chat, archiving it, or switching it to the OpenCode TUI removes its
  record. A record left by a crash is retried on the next start.
- **The replay is not shown twice.** The controller already holds the transcript (live, or restored from its own store),
  so the connector drops OpenCode's `session/load` replay and adds a notice that the chat was restored. A reply that was
  running when the connector stopped was stopped; the chat starts idle and can be prompted again.
- **A project's variables are read again.** The record holds the project's id and the names of its variables, never a value.
  A chat that had one that is no longer on the machine is not reopened without it: a notice in the chat names the project
  and the variable. If it was removed on purpose, **Reconnect** starts the chat with what the project has now. A reet from
  before project variables, put back on the machine, does not reopen a chat that has some: the chat is reported lost.
- **The gates still apply.** The folder trust recorded at launch is re-checked, so a folder that gained `.opencode`
  plugins is not reopened without a confirmation. YOLO is re-checked against the machine's local switch: when that
  is off, the chat reopens on Ask me, and reet shows it on Ask me as soon as that machine connects. The setting and the project are asked before the next message, below. A missing or broken OpenCode installation, an unresolvable
  folder, or a disabled machine environment drops the record.
- **Allow YOLO in Settings, the project's `noYolo` and the machine's local switch are asked before a restored YOLO chat works again.** A machine that connects as a new reet
  process has its YOLO sessions marked (`terminal_sessions.yolo_recheck`); a dropped connection marks none. The next
  message, queued message, steer or shared terminal view settles the mark first (`settleYoloRecheck`). When all
  allow YOLO it is only cleared. When one does not, the chat is put on Ask me, with a notice in the chat that names the
  project, else Settings, else the machine, and what was asked then goes ahead. When one cannot be read, or the machine does not confirm the change, nothing is sent and the
  reason is given. A machine that connects as a new process with its own switch off has brought its chats back asking:
  they stop saying YOLO at once (`terminal_sessions.yolo`), and the next message still has the machine confirm Ask me,
  even if the switch is on again by then, and even after **Reconnect**, which a machine may answer without applying Ask me. For a Codex chat outside its two modes that ask you, the notice says that Codex
  still decides. A chat whose machine did not restart goes on as it was.
- **Bounded and forgetful.** Records older than seven days are dropped, and a record that fails to reopen is retried at
  most three connector starts. A failed restore retains its conversation id so the person can explicitly try
  **Continue with history** (or **Reconnect**, on a machine with `chat-reattach-v1`) without restarting the connector. A connector that stops does not leave its chats in the controller's quota: the controller marks a
  chat lost only if the next connector does not report it running.

## Limits

- **History is kept, bounded.** The controller keeps at most 1,000 events / 256 KiB per reet session in its SQLite database,
  and the live ring uses the same bounds. A message or a thought that streams, and a tool call that reports its output again
  as it grows, count as one event at their latest state (text is split every 8 KiB), so one long command does not push the
  conversation out. An open page still receives every update as it comes. The live ring evicts ordinary output before waiting approvals, questions and the
  latest status, so a browser reconnect can still show a pending card after a long stream. If pending state alone fills
  the ring, the hard limits still apply. A controller restart or a reboot restores the stored transcript with the session; archiving
  a session drops it. A lost or crashed Gaffer session reconnects in place from OpenCode's own store, and a closed one can be
  reopened as a new session with Continue in Gaffer with history…
- **The browser's log is bounded too.** Gaffer keeps at most 400 items / 256 KiB of the conversation, drops the
  oldest history first and says at the top of the log when earlier messages are no longer shown. Waiting approvals and questions are retained
  separately from evictable history: a card never pins the output after it, and tool commands, paths and diffs count towards
  the text budget. If waiting cards alone exceed the budget they stay answerable. A continued chat replaying a long history stays responsive instead of building an
  unbounded page.
- **Messages typed while it works are queued.** A message sent while the agent is idle is delivered at once; it only waits
  in the queue when the turn is busy or an earlier message must go first. On upgraded connectors, the queue holds at most ten
  messages per session in the controller database and is shared by all tabs. Images are uploaded before enqueueing. Closing a browser or restarting
  the controller preserves queued messages; sending normally waits for the actual turn to finish, including cancellation,
  approvals and compaction. The end of a turn sends the next message at once; a pass each second is the fallback.
  **Edit**, **Remove** and **Retry** use revisions so another tab cannot overwrite a delivery in progress.
  **Send now** appears when the active agent explicitly supports mid-turn steering. It injects the selected message into that
  turn. Only an explicit `promptRequired` response permits submitting it as a new turn. **Stop and send** cancels first, then
  waits for the actual turn to end. A stop whose acknowledgement is lost or temporarily refused is asked again on the next
  pass; the message stays queued and goes by itself once the turn is over, rather than becoming a failure you must retry.
  If cancellation ends the session, a **Stop and send** message goes by itself once the chat is reconnected; any other
  waiting message is kept as not sent, for **Retry**. The agent's answer to a prompt ends its turn, whatever the native view
  last reported. The connector also re-reads the native agent's status while it believes a turn is running, connected to the
  event stream or not, so an idle the stream missed cannot keep a finished chat looking busy and hold the queue. Before a
  stop ends the agent's process over a turn only the native view reports, that status is read once more.
  A lost acknowledgement or controller restart during delivery leaves the message **uncertain** and pauses ordinary queue
  processing. It is never resent automatically. A failed agent turn also pauses what was already queued until an explicit edit or retry; a first message typed after it is sent. Check the conversation and acknowledge the possible duplicate before retrying.
  The queue API is `GET`/`POST`/`PATCH /api/v2/terminal/sessions/{id}/chat/queue`. Enqueues carry a stable client ID; completed
  IDs retain only a receipt until session deletion. Archiving erases queued content. Uploaded images still follow the machine's
  24-hour expiry; an expired image needs to be attached again. Older connectors retain their browser-only queue, which is lost
  when the pane closes.
- **A control connection loss does not end a reet session.** The connector owns one process per reet session for the life of
  the agent process. A reconnect adopts the running sessions, includes them in reconciliation, and drains the bounded event
  queue produced while detached. A connector restart or machine reboot reopens the recorded chats from the agent's own store;
  see [Recovery after a connector restart or reboot](#recovery-after-a-connector-restart-or-reboot).
- **Reviewed agents, at their version floors.** OpenCode 1.19.5 or newer, Cline 3.0.74 or newer, or Claude Code and Codex
  behind their machine switches. A machine with an older agent shows its version refusal; a newer release passes the name
  and semver checks.
- **The model is chosen at launch.** **Agent default** uses OpenCode's configured model. A chosen model is passed in
  `OPENCODE_CONFIG_CONTENT`. New and loaded chats must report exactly one valid model matching that choice; missing, empty, ambiguous or mismatched read-back refuses startup before the opening prompt. A definite failed chat create clears its unconfirmed model metadata while keeping the refusal receipt for replay. Agent-default launches keep their existing behaviour.
  Thinking remains OpenCode's own. Continuing a chat keeps the model recorded on the closed session.
- **Switching TUI is for a running, idle session of an agent that has a Gaffer chat** on a `session-mode-v1` machine
  (`session-mode-agents-v1` for any agent but OpenCode), and only a session reet started in Gaffer can return to it.
  Terminal scrollback is not carried over and a switch can take a few minutes. A restart of reet on the machine reopens a
  session in Gaffer from its restart record.
- **Approval mode can change while a structured chat runs**, on a connector that negotiated `acp-approval-v1`. The
  per-session approval card and the Ask me/YOLO switch are described above. A terminal session cannot change the flags
  it was launched with.
- **Dropped provider errors are recovered.** When an agent ends a turn without streaming any progress, the connector reads
  the newest matching error from that agent's own store and shows it instead of leaving a silently empty turn. OpenCode's
  store and log are read this way, and so is Cline's log (`CLINE_DIR/data/logs/cline.log`, this chat's error written after
  the turn started). An error written while a turn is still silent is read the same way; the connector shows it and stops
  that turn rather than leaving "still working" until the deadline.
- **Images are embedded when the machine supports it.** An `acp-image-v1` machine embeds the uploaded image in the ACP prompt
  (at most eight per prompt); an older machine names the path as text. OpenCode's agent modes, MCP servers, resume of a live turn and other
  agents are not in this slice.
- **No physical phone, Safari or live provider run** was part of the checks. The fake ACP child covers the protocol; the
  real 1.19.5 binary opened and then loaded a session in a throwaway HOME, but no model turn was sent.
