# Agent models: read from the machine, favourites and defaults

A session can carry a model. The model-name rule is the same in the browser,
controller and connector (`internal/terminalproto/launch.go`). A negotiated
`models-v1` extension lets a machine list the models its agent reports; the
controller caches that list and lets an account keep favourites and launch
defaults. The shared model picker is used everywhere a model or default is
chosen; a list is a suggestion and never changes the launch path.

## What a machine can list

Every agent reet can launch has a connector-owned listing. None of them sends a prompt or starts a session of yours:

| Agent | What the connector runs | Needs a sign-in |
| --- | --- | --- |
| Claude Code | `claude --bare -p` with one fixed `initialize` request on stdin; `--bare` keeps hooks, MCP servers and key helpers from running, so it is never retried without it | no |
| Codex | `codex debug models`, then `codex debug models --bundled` if that fails | no |
| OpenCode | `opencode models --verbose`, then plain `opencode models` if that fails | no |
| Cline | `node`, reading the model catalogue in Cline's own npm package (`cline` has no listing command) | no |
| Google Antigravity | `agy models` | yes |
| GitHub Copilot | `copilot --headless --stdio` with one fixed `models.list` request | yes |

An agent that lists only once signed in answers `signed_out`, and the page says to sign in to it on that machine. A
Cline that was not installed as an npm package answers `unsupported`. The commands were measured on the versions named
in `internal/terminalhost/catalogue.go`. Each runs with:

- a fresh 0700 temporary working directory, so no project settings are read;
- the launch allowlist minus `TERM` and `SHELL`, plus the row's own opt-outs of updates and telemetry; no
  provider keys, SSH agent or tokens are passed (on a microVM, also what a session there is handed: its sign-ins
  and proxy);
- one 10 s deadline for every step, and its own process group killed on timeout;
- at most 8 MiB of output, of which only the fields below are kept, and 4 KiB of stderr that is never forwarded;
- no controller-supplied argument at all. The argv and stdin are a catalogue row.

Disabled presets (Pi, Cursor Agent) never list. A machine with the capability but not an installed binary answers
`not_installed`.

Each entry has the model's `id` and `provider` (the text before the first `/`), and where the agent says so its
`name`, the `efforts` it takes and the billing `sources` that offer it (Cline). `efforts` absent means that the agent
does not say, and an empty list that the model takes none. Efforts reet cannot start an
agent on (`none`, `minimal`) and names that fail the model-name rule are dropped, the list is de-duplicated and capped at 500 entries, and an answer over 48 KiB (inside the 64 KiB control frame) loses its
names first, then its efforts, and only then its last models, with `more` set.

A listed name is a suggestion: the launch path still validates the explicit `Create.Model` and never reads the
cache, and an effort a model does not list is never a refusal. Before a Factory stage starts, the controller reads the
cache for the efforts of the chosen model: a level the model takes is asked for even where the agent's chat describes
fewer (Antigravity's says low to high), and one it does not take steps down to the nearest lower level it takes, with
a note. A model whose efforts are not listed goes by the agent's chat, as before. The live session has the last word: it
takes only a level it lists for that model itself, and a refused stage is asked for again on the nearest lower level
the chat describes, then on the agent's default. Only OpenCode's list is every name the agent takes.
The others also take names that they do not list (Claude Code takes `opus` and full ids alike), so a work order's
crew treats their lists as partial and refuses no model for not being in one.

`opencode models` may contact `models.opencode.ai`, and a signed-in Codex, Antigravity or Copilot may contact its own
service. With the user's HOME a command may list providers that the agent's own auth makes visible; env-only
providers that the allowlist removes will be missing, which the UI must state honestly.

## Capability, switch and request

`models-v1` is advertised with the other private terminal features. A connector
reports `models` only when the token was negotiated, terminal control is on,
terminal access is enabled and the local switch is on; it reports `modelsOff`
when the token is negotiated but the switch is off. Both require terminal
control and never appear together.

```
reet terminal models on|off|status        # also: reet agent terminal models …
```

It is on by default and refused while terminal access is off. A request is
`Models{tool}`; the reply is `ModelsResult{tool, models:[{id,provider,name,efforts,sources}],
more, version, reason}`. The reason set is `not_installed`, `unsupported`, `timed_out`,
`too_large`, `exited`, `unreadable`, `denied`, `conflict`, `off` and `signed_out`. One
listing per agent runs at a time on a connection (a second answers `conflict`), and at
most six in the connector's process; the connector answers its last result for 60 s per
agent instead of running again, unless a person asked for a refresh (`models-refresh-v1`).
`signed_out` and `not_installed` are not held, because a person puts them right between two reads.

`models-detail-v1` covers everything past OpenCode's ids: the other agents, `name`,
`efforts`, `sources`, `signed_out` and an answer over 12 KiB. Both ends decode strictly,
so none of it is sent to a peer that did not agree to it, whose connection it would end:

- a connector whose controller is older sends `id` and `provider` only, trimmed to
  12 KiB, and `exited` for `signed_out`;
- a controller asks a machine without the `modelsDetail` capability for OpenCode's list
  only, and answers `update` for any other agent without sending anything.

## Controller cache and API

The controller keeps one row per account, machine and tool in
`machine_agent_models`. A listed answer replaces the models, provider metadata,
source (the agent, and whether it was read before `models-detail-v1`), version and `fetched_at`. Any other answer changes
only the state, reason and `checked_at`, so a failed refresh keeps the last good
list and its age. Forgetting a machine deletes its rows. The cache is derived
state and is not part of a reviewed backup.

All routes are account-scoped and behind the terminal wrapper:

```
GET  /api/v2/machines/{agentId}/models?tool=opencode
POST /api/v2/machines/{agentId}/models/refresh   {"tool":"opencode"}
GET  /api/v2/models?tool=opencode                # the same, for every machine
```

The read is cache first. A listed row is served for 24 hours. After that, or where
there is no list, a machine that can be asked is read once, synchronously (14 s at
most), and the answer is stored: a list read from an older reet, or `unsupported` or
`off` from before an update or a switch, is therefore replaced on the next view. A
failed read is not tried again by a page view for 5 minutes, except after `signed_out` and
`not_installed`, which a person puts right on the machine. `conflict` is never stored.
An offline machine, an old connector, a local off switch, an agent with no listing or a
failed read are returned as `offline`, `update`, `off`, `unsupported` or `failed`; a
machine that cannot be asked answers with its last good list instead where it has one,
and a failed read keeps it. The list for every machine reads them side by side, so it
waits for the slowest, and one machine's failure leaves the others' lists whole. A
refresh is rate limited to 6 per minute per account, machine and agent, answers 409
`models_busy` when the machine is already listing, and writes the
`machine-models-read` audit row (machine, tool, state, count) only for a
person-pressed refresh. A cache hit never contacts a machine. The response
carries `{tool, state, models, more, source, version, fetchedAt, checkedAt,
reason, sentence}`; the browser adds the relative age.

No page has to be open for the lists to be there. When a machine connects (a microVM aside, which is made for one job), the controller reads the missing and old
lists of the agents it has, one agent after another, and it does the same when an agent asks what a machine can run
(`reet_list_crew_options` over MCP, `GET /api/v2/gaffer/crew-options`, a work order's check). That answer does not wait
for the read, so the first one after a change can still be short. The background read leaves an answer without a list
alone for 5 minutes, `signed_out` and `not_installed` included. Reads of one list at the same time are one read, so a
page opened meanwhile waits for it.

## Favourites and defaults

- Favourites are per account, at most 50, ordered, validated by the model-name
  rule and `ValidToolV2`. A favourite can be the **default for this agent**
  (at most one per agent). Every model picker offers **Make default** beside the
  star, so the agent default can be set or cleared wherever a model is chosen
  (Home's launch bar, Start an agent, Add project/Project settings,
  Settings › Agents and a live chat's model switch). The server still stores one
  default per agent, and picking a model that is not yet a favourite stars it
  first. The favourites manager keeps its checkbox and order controls.
- Each agent also has a **default effort** of its own (`efforts`, a map of agent to level, in the favourites answer;
  the default favourite repeats it as `effort`). It needs no default model, and it stays when the default model changes
  or is cleared. **Settings › Agents** sets both in one row an agent. A live chat's **Make default** saves the effort
  the chat is running along with the model, and clearing that star clears both. Only a level the agent's launches or
  chats take is saved (Claude Code and Codex up to max, for example). The Start dialog and launch bar open on it, and a chat
  keeps it only where the agent offers that level.
- Cline also has a **default source**: the billing source a new Cline session starts on (Usage-Billing, ClinePass
  or Cline's own choice). The account profile stores it as `defaultClineSource`, a provider id Cline reports
  (blank is Cline's own choice), validated by the model-name rule and audited by value. A read-only account cannot
  set it. It is separate from the favourite default model, with one rule between them: the agent's default model
  prefills only while the chosen source is the saved default source (or none is saved), so a model is never
  offered to a source it was not chosen under. The precedence is an explicit choice, then the saved default
  source, then Cline's own.
- The account profile holds `defaultTool`, the agent a session opens on when its
  project names none. `defaultModel` and `defaultEffort` are older: they were
  set for sessions outside a project before each agent had its own default, the
  page no longer writes them, and where one is still saved it offers to move it
  to the agent's default or discard it. A model needs its agent; an effort needs an
  agent whose preset takes one. An existing profile row with a model but no agent
  stays readable; editing the launch defaults is validated as a whole, while an
  unrelated profile edit is not blocked by that legacy pairing.
- A folder project gains `defaultEffort`, and its `defaultTool` now accepts
  Cline (`ValidToolV2`), which fixes the old four-agent check. A project model
  needs its project agent; an effort needs an agent that takes that level in a terminal or
  has a chat with an effort setting. A level only the chat takes (OpenCode) is not sent to a terminal.
- The **browser** resolves the precedence, nearest first: an explicit choice,
  then the project's default for that agent, then the person's default for the
  agent (Settings › Agents), then the older account default, then whatever the
  agent itself chooses. The model and the effort are resolved apart, so a
  project that names a model and no effort still starts on the agent's default
  effort. The server stores and validates
  these values and substitutes none into a launch from the browser: what the
  browser sends is what runs. The exception is a Factory stage (a start from the
  Factory page, a work order or MCP, an added pipeline, a stage changed later)
  that names no model or effort: the server gives it the favourite marked as its
  agent's default, and the agent's default effort only where the machine's last
  report lists that effort for the model or, where it does not say what the model
  takes, for the agent's chat. What a stage names wins. A Cline
  model belongs to a billing source, so with a source saved the starred model is
  filled only for a stage that runs on that source (an MCP start names none). A
  stage that already has a recorded model is not rewritten; a stage changed later
  is filled.

API:

```
GET    /api/v2/profile/model-favourites
POST   /api/v2/profile/model-favourites          {tool, model}
DELETE /api/v2/profile/model-favourites?tool=&model=
PUT    /api/v2/profile/model-favourites/order    {version, items:[{tool,model}]}
PUT    /api/v2/profile/model-favourites/default  {tool, model}   # "" clears; the agent's effort stays
PUT    /api/v2/profile/model-favourites/default-effort  {tool, effort}   # "" clears; needs no default model
PATCH  /api/v2/profile                            defaultTool/defaultModel/defaultEffort/defaultClineSource
PATCH  /api/v2/folder-projects/{id}               defaultEffort (and Cline as defaultTool)
```

Errors use `invalid_tool`, `invalid_model`, `invalid_effort`, `favourites_full`,
`favourite_not_found` and `favourites_stale`. Mutations are writer-only; reads
are available to any signed-in account. Audit rows name the tool and model only
(and the effort, for `model-favourite-default-effort`): `model-favourite-added`,
`model-favourite-removed`, `model-favourite-default`.

## What is here, and what is next

The models UI now exists wherever a model or a default is chosen:

- **Home's launch bar** opens on the project, account and favourite defaults,
  reads the chosen machine's list automatically, and shows the agent default,
  favourites, Recent, the machine list by provider, reet's suggestions and
  Other…, with a star, Make default and an honest status/Refresh line.
- **Start an agent** shows **Source** for a Cline chat on a machine that supports it, and uses the same picker, applies the project or account
  defaults when it has one, and offers **Thinking** for an agent that takes it
  (Cline). A read or star failure only changes the status line and never
  disables Start.
- **Add project** and **Project settings** choose the default agent (including
  Cline), model and thinking with the picker for that project's machine.
- **Settings › Agents** has one row an agent with its default model and default effort (Cline's row also has its
  billing source), then how a new session opens (the agent, the base branch and the worktree choices), then the
  starred models (order, removal, add from any machine's list). Every control saves as it changes. Choosing a
  model in a row stars it and makes it the agent's default; the list marks which starred model that is.
- **A live Cline chat's Source control** sits beside Chat model when the session reports more than one billing source. It switches the source, the model list follows, and its star saves the default source. It is disabled while a turn runs.
- **A live chat's model controls** sit beside Change model: typing or choosing a
  model offers **Make default**, which stars it first when it is not yet a
  favourite, and **Clear default** for the model that is already the agent
  default. The choice is the account's default for that agent, so it applies to
  new sessions, not the one already open. Where the chat has an effort control, Make
  default saves its level along with the model.
- **Machines → a machine's Settings → Agents** lists the installed launchable
  agents and the model state last read: “42 read 3 h ago”, “not supported”,
  “couldn't read: timed out”, “off”, “offline” or “update”. **Refresh** asks the
  machine only when it is online and models-capable; offline disables it and
  says so. A failed refresh keeps the last list and age.
- **Activity** names model reads and favourite changes in plain words, and a
  profile edit that names a default reads as that default change. A session's
  card on Home's In flight shows its agent and model, and the workspace panel's
  session row tooltip names it too.

An agent whose list could not be read shows favourites, suggestions and
Other…, and says so. A per-machine default stays deferred. The next stage is
Program 2 (structured OpenCode sessions), not more model UI. See
[terminal layout](https://github.com/eyupio/reet.sh/blob/main/docs/ui-verification.md) for the size/touch evidence.

No real provider or paid model was used to test this backend: the listing parser
and runner are tested with fake executables, the protocol with round-trip and
limit tests, and the cache/API with synthetic machines. A physical phone, Safari
and a live machine with provider credentials are not checked.

See [the design](https://github.com/eyupio/reet.sh/blob/main/docs/research/models-design.md) for the task split and the
reasoning, and [terminal launch](terminal-launch.md) for the model field itself.
