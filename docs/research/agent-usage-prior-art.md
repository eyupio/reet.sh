# Agent usage prior art: local dashboards and observability stacks

Research date: 28 November 2026. Reet baseline: commit
`4663570e865899e43ac4b8988fd600a756b8d81d` (the head this branch started from). This is a research
note, not a product decision. It changes no application code, schema or UI, and copies no code from
any project below.

## 1. Scope and method

**Scope.** How other tools show coding-agent consumption: where the numbers come from, whether they
run on the person's machine or a server, what they break down, how they present it, and what they do
when data is missing. The comparison covers three groups: local tools, observability stacks, and
agent or provider surfaces. It deliberately leaves out private per-agent storage formats; for
OpenCode, Cline, Ollama Cloud and the provider consoles it records the public usage surfaces only.

**Method.** Each external repository was cloned shallow and treeless (`--depth 1 --filter=blob:none`)
on 28 November 2026. Its HEAD commit was recorded before any file was read, and files were read with
`git show <commit>:<path>`, so every path cited below is the file at that commit. No project was
built, installed or run. No model call was made. Licence text was read from the repository's own
licence file. Last activity is the commit date of the pinned commit; no release cadence is inferred
from it.

Two projects needed their identity settled first (section 3). Where a name was ambiguous, the
candidate list is given rather than one guess.

**Evidence labels.**

- **[read]** I read the pinned source at the commit named, and the sentence describes what that
  source does.
- **[doc]** the claim is in the project's pinned README or documentation at that commit. It is the
  project's own claim, not behaviour I observed.
- **[standard]** a versioned standard or specification defines it.
- **[unverified]** no pin, no access, or the evidence is too thin. Treated as a gap, never as a fact.

A claim without one of these labels is about reet and cites a reet path or is a statement about this
document.

## 2. Reet baseline at `4663570e`

### 2.1 What is counted, and the premise to reconcile

`docs/usage.md:56-58` says the figures start when the version is installed and that "Only chats
report. Claude Code, Codex, OpenCode, Cline and Google Antigravity report tokens in a chat. Plain
terminals, GitHub Copilot and machines whose reet does not report usage count nothing."

That is correct, and it is backed by code:

- `internal/acpagent/usage.go:23-48` reads the optional `usage` object on an ACP prompt result,
  accepting camelCase and snake_case token fields, and rejects a zero-only report.
- `internal/acpagent/usage.go:51-70` reads a `usage_update` for context used and context size.
- `internal/terminalproto/acp_usage.go:3-7` gates the report behind the negotiated feature
  `acp-usage-v1`.
- `internal/terminalbroker/broker.go:621` writes a report with
  `AddTerminalSessionUsage`.
- `internal/store/store_terminal_usage.go:36-64` accumulates tokens per session and dates each
  report that carries tokens.
- `internal/api/usage.go:32-36,73-80` serves them, with `reports` set to `chat`, `terminal_only` or
  `retired`.

So the brief's "missing support" cannot mean that OpenCode and Cline chat tokens are absent. They are
present. What is actually missing or limited is narrower:

1. **Terminal-only agents report no tokens.** A plain terminal has no usage frame; `terminal_only`
   is the honest answer. GitHub Copilot is listed this way.
2. **No backfill.** Nothing before the installing version was dated (`docs/usage.md:56`).
3. **No queue.** A report made while the machine is disconnected is lost (`docs/usage.md:59`).
4. **No price.** reet passes numbers through and attaches no price (`docs/usage.md:54`).
5. **Plan limits cover five agents only.** `docs/agent-accounts.md:9-10` names Claude Code, Codex,
   OpenCode Go, Google Antigravity and GitHub Copilot. Every other agent has no plan figure.
6. **Only ACP chats can report.** An agent whose chat surface does not send ACP usage cannot be
   counted without new format work.

Any statement in this document that reet "lacks usage" should be read against that list. The
research question worth asking is not "does reet count tokens" but "what do others count that reet
does not: historical import, cost, terminal agents, team rollups, and presentation".

### 2.2 Supported agents and their sources

| Agent surface | Tokens | Plan limits | Evidence |
| --- | --- | --- | --- |
| Claude Code, Codex, OpenCode, Cline, Google Antigravity | Yes, from an ACP chat's own report | Claude Code, Codex, OpenCode Go, Antigravity, Copilot have readers | [read] `docs/usage.md:56-58`, `internal/acpagent/usage.go:23-70`, `docs/agent-accounts.md:9-17` |
| Plain terminal, GitHub Copilot | No (`terminal_only`) | Copilot has a plan reader; its terminal tokens are not counted | [read] `docs/usage.md:57-58`, `internal/api/usage.go:73-80` |
| Gaffer's own model calls | Yes, per provider and model, separate from agents | Not applicable | [read] `docs/usage.md:39-40`, `internal/api/usage.go:45-52` |
| Retired agent | Only if it has figures in the range | No | [read] `internal/api/usage.go:32-35` |

Plan-limit sources, all read on the machine, no credential sent to the controller
(`docs/agent-accounts.md:1-7,76-98`):

| Agent | Sign-in read from | Provider asked |
| --- | --- | --- |
| Claude Code | `~/.claude/.credentials.json` or the keychain | `GET https://api.anthropic.com/api/oauth/usage` |
| Codex | `~/.codex/auth.json` or the keychain | `GET https://chatgpt.com/backend-api/wham/usage` |
| OpenCode | OpenCode 2 store or `auth.json`, or `OPENCODE_API_KEY` | `GET https://opencode.ai/zen/go/v1/usage` |
| Google Antigravity | OAuth token file or keyring | `POST https://daily-cloudcode-pa.googleapis.com/v1internal:retrieveUserQuotaSummary` |
| GitHub Copilot | Copilot config files and `gh auth` | `GET https://api.github.com/copilot_internal/user` |

`docs/agent-accounts.md:87-91` states the important limit: these are the providers' internal
endpoints, not published interfaces, and they can change or close without notice. That is the same
fragility the projects in section 5 manage.

### 2.3 Storage and API flow

Token report flow: an ACP chat emits a usage frame, the connector's broker writes
`terminal_session_usage` and, for a token-bearing report, a dated row in `terminal_usage_events`
with session title, machine and project in `terminal_usage_sessions`
(`internal/store/store_terminal_usage.go:36-64`, `internal/store/store_usage.go:86-110`,
`docs/usage.md:77-79`). The page reads `GET /api/v2/usage?from=<ms>&to=<ms>`, a same-origin browser
account read that refuses viewers, accepts a range of up to 92 days, and answers with
`{from,to,since,sessionCount,agents,gaffer,sessions,more}` (`internal/api/usage.go:18-22,83-95`,
`docs/usage.md:71-80`). Session rows older than 90 days are pruned in bounded batches when the same
account next reports (`docs/usage.md:63-66`).

Plan flow: a machine reads its own sign-ins and asks providers; the controller keeps the last answer
per account and machine in `machine_agent_accounts`, replaced whole, and serves it for five minutes
(`docs/agent-accounts.md:138-152`). There is no switch: terminal access is the gate
(`docs/agent-accounts.md:113-120`).

### 2.4 Where it is rendered

- Usage page: `web/src/lib/UsagePage.svelte` (period, per-agent blocks, Gaffer, session list).
- Plan chips: `web/src/lib/PlanMeters.svelte` (one chip per account, tightest window, dimmed when
  stale).
- A chat's strip: `web/src/lib/terminal/ChatStatus.svelte:36-44` (context left and the agent's plan).
- Machine settings: `web/src/lib/AgentsSettings.svelte` (sign-ins, check now).
- API: `GET /api/v2/usage` and the machine account routes named in `docs/agent-accounts.md:141-146`.

### 2.5 Known loss and staleness

- Reports before install are absent; disconnected reports are lost; no queue (`docs/usage.md:56,59`).
- Counts expire after 90 days, lazily (`docs/usage.md:63-66`).
- A removed session or forgotten machine keeps its reported figures; deleting the account removes
  them (`docs/usage.md:67-68`).
- Factory labels depend on the latest 30 pipelines (`docs/usage.md:60-62`).
- Plan figures are cached for five minutes; a failed read keeps the last figures, dimmed; a rate
  limit is honoured up to an hour; tokens are never refreshed and an expired sign-in is reported
  (`docs/agent-accounts.md:94-111`, `web/src/lib/PlanMeters.svelte:134`).

### 2.6 Concrete extension costs

These are cost shapes from the code, not estimates from the research projects.

- **A new ACP agent that reports usage:** no reet storage change. It needs an adapter that emits the
  ACP usage frame; reet already reads it (`internal/acpagent/usage.go:23-70`).
- **A terminal-only agent's tokens:** a new parser or protocol path, a new `reports` value and a
  decision about deduplication. Nothing in the current pipeline reads terminal output for usage.
- **A plan-limit reader:** a new Go reader in `internal/agentaccounts/` (currently five readers,
  `internal/agentaccounts/accounts.go:264`), provider endpoint handling, tests, protocol fields and
  UI wording; `docs/agent-accounts.md:87-91` warns that the endpoint is private and may change.
- **Historical import:** new ingestion from an agent's logs, plus pricing and deduplication policy;
  none exists today.
- **Cost:** a price table, model matching, cache-token pricing and a currency decision; reet
  currently attaches no price (`docs/usage.md:54`).

## 3. Identity resolution

### 3.1 "ovis / ovis herdr"

Resolved, with two separate upstreams:

- **Ovis** is `devswha/ovis`, pinned at `ca4f18826746e85276f7c4f1291a9eb7fd5459e5` (28 November
  2026). Its README describes it as "Ovis (formerly herdr web UI)" and "built on herdr"
  [doc] (`README.md` at the pin).
- **herdr** is `herdrdev/herdr`, pinned at `e8d7d9705a7a2c89cef4dd42079379f05685af87` (20 November
  2026), the runtime Ovis uses.

Near-named candidates that are not the intended upstream, listed so a later reader does not merge
them: `herdrdev/herdr-app` (desktop app), `sheprd-labs/sheprd` (native client), `AltanS/collie`
(mobile client), `eliasstravik/shepherdr` (phone plugin). All were seen in the search results on
28 November 2026; none was inspected beyond its repository description [unverified]. The phrase
"ovis herdr" most plausibly means Ovis plus herdr, and both are profiled.

### 3.2 "agents of empire"

Resolved to **Agent of Empires**, canonical repository `agent-of-empires/agent-of-empires`, pinned at
`b0161b2edfa6d63a4f8986966c7c305eacca586b` (28 November 2026). The `njbrake/agent-of-empires`
remote resolves to the same commit [read] (git remote and `git ls-remote`, 28 November 2026).

Ambiguous or unrelated candidates found in the same search: `agent-of-empires/cityhall` (multi-tenant
deployments), `agent-of-empires/plugin-cron`, `ducks/agents-of-empires` (battle arena),
`f-edwards/agents_of_empire` (academic analysis), `wagejs/agents-of-empire` (3D colony),
`RabidTrollStudios/AgentsOfEmpires`. They are different projects and are not profiled
[unverified beyond repository descriptions].

No intended upstream is left ambiguous.

## 4. How to read the profiles

Each profile is one project at one commit. "Last activity" is that commit's date, not a release. The
licence path is the file read at that commit. "Missing data" records the project's own behaviour,
not a guess about what it could do.

## 5. Local tools

### 5.1 OpenUsage

- **Canonical:** OpenUsage, `https://github.com/robinebers/openusage`, commit
  `53f70b396698656cb5e1e3f59c40d1b86d6b5296`, inspected 28 November 2026. Last activity 20 November
  2026.
- **Licence:** MIT, `LICENSE`.
- **Capture:** provider APIs called with the account's own OAuth token or API key; tokens in the
  Keychain; "never reads other tools' credentials, files, or logs" [doc] (`README.md`). This is a
  provider-API reader, not a log parser.
- **Deployment:** local macOS menu-bar app; no server [doc] (`README.md`).
- **Granularity:** per account and per provider: session, weekly and monthly windows, model limits,
  credits, balances, resets; some providers also report today, yesterday and 30-day tokens or spend
  [doc] (`docs/providers.md`). It computes no spend from logs and applies no model pricing
  [doc] (`docs/providers.md`).
- **Presentation:** menu bar, priority and all-usage panels, notifications, a JSON CLI
  (`openusage`) with a versioned `openusage.limits.v2` envelope [doc] (`docs/cli.md`).
- **Missing or stale data:** a metric the provider does not report stays hidden; a value is never
  invented; the app fetches every five minutes and the CLI never refreshes, printing what was last
  fetched or exit code 4 when nothing was [doc] (`docs/providers.md`, `docs/cli.md`).
- **Why it matters here:** it is the clearest prior art for "plan left" panels and for the rule that
  provider-reported numbers outrank estimates. Ovis cites it as the source of its sign-in layout
  [doc] (`devswha/ovis` `server/usage.ts:1-4`).

### 5.2 ccusage

- **Canonical:** ccusage, `https://github.com/ccusage/ccusage`, commit
  `b1ccd4343e528a031da1f270e15f21bb788c6e04`, inspected 28 November 2026. Last activity 28 November
  2026.
- **Licence:** MIT, `LICENSE`.
- **Capture:** filesystem and log parsing. Claude Code reads `~/.claude/projects/**/*.jsonl` and
  `~/.config/claude/projects/**/*.jsonl` [read] (`rust/adapters/claude/README.md:8`,
  `rust/adapters/claude/src/README.md:5-17`). Other adapters cover Codex, OpenCode, Cline, Gemini,
  Copilot, Antigravity and more [doc] (`apps/ccusage/README.md`, "Supported Sources").
- **Deployment:** local CLI; `--offline` uses cached pricing [doc] (`apps/ccusage/README.md`).
- **Granularity:** day, week, month, session, Claude's five-hour blocks, model, project and agent;
  input, output, cache-create and cache-read tokens; cost in USD [doc] (`apps/ccusage/README.md`).
  Cost can be recorded, calculated from tokens and pricing, or displayed only [doc]
  (`docs/guide/cost-modes.md`).
- **Presentation:** coloured CLI tables, compact mode, JSON, and statusline output for Claude Code
  and Codex [doc] (`apps/ccusage/README.md`).
- **Missing or stale data:** a row with neither tokens nor cost is omitted; logs are the only
  history, so old or deleted logs are gone; sources without recorded USD cost show `$0` in display
  mode [doc] (`docs/guide/cost-modes.md`). No plan-limit reading [doc] (`apps/ccusage/README.md`).
- **Why it matters here:** it shows what a backfill over existing agent logs looks like, and that
  cost can be a presentation mode rather than a stored fact.

### 5.3 Claude Code Usage Monitor

- **Canonical:** Claude Code Usage Monitor, `https://github.com/Maciek-roboblog/Claude-Code-Usage-Monitor`,
  commit `c59a83bf943f329f0e61f1a29c760353ee1860a5`, inspected 28 November 2026. Last activity
  27 June 2026 (the oldest pin here).
- **Licence:** MIT, `LICENSE`.
- **Capture:** hybrid. It scans Claude data directories (JSONL), can run as a Claude Code statusline
  hook to capture official `rate_limits`, and has an opt-in experimental Anthropic OAuth usage API
  [doc] (`README.md:53-56,193-199`; `src/claude_monitor/output/api_usage.py:1-15`). It keeps an
  opt-in local warehouse to survive Claude's 30-day cleanup [doc] (`README.md:56`).
- **Deployment:** local terminal tool; no server [doc] (`README.md`).
- **Granularity:** five-hour session, messages, token and cost estimates; project, model and day in
  the warehouse; forecasts and pace [doc] (`README.md:51-58`).
- **Presentation:** Rich live terminal monitor, one-shot and compact output, state files, CSV and
  JSON exports [doc] (`README.md:53-57`).
- **Missing or stale data:** the strongest explicit provenance model in this set. Every number is
  labelled `official`, `local_estimate`, `experimental` or `unknown`; stale or expired official
  captures fall back to labelled estimates [doc] (`README.md:55`). The OAuth endpoint is
  undocumented and opt-in [doc] (`src/claude_monitor/output/api_usage.py:1-4`).
- **Why it matters here:** it is the best example of not hiding uncertainty. A single confidence
  label per figure is cheap and honest.

### 5.4 herdr

- **Canonical:** herdr, `https://github.com/herdrdev/herdr`, commit
  `e8d7d9705a7a2c89cef4dd42079379f05685af87`, inspected 28 November 2026. Last activity
  20 November 2026.
- **Licence:** Apache-2.0, `LICENSE`.
- **Capture:** not a usage collector. Panes carry plugin-reported metadata tokens: arbitrary
  key-value strings with an optional TTL [read] (`src/metadata_tokens.rs:1-60`). The sidebar renders
  configured tokens, including a custom token, per agent, space or pane [read]
  (`src/ui/sidebar/tokens.rs:1-80`).
- **Deployment:** local runtime, optionally across saved SSH machines [doc] (`README.md`).
- **Granularity:** whatever a plugin reports (for example a quota string). No token accounting of
  its own [read] (`src/metadata_tokens.rs`).
- **Presentation:** terminal sidebar rows and pane tokens [read] (`src/ui/sidebar/tokens.rs`).
- **Missing or stale data:** a token disappears when its TTL expires or a plugin clears it; no
  value means no row [read] (`src/metadata_tokens.rs`).
- **Why it matters here:** it is the extension point Ovis uses. A runtime that exposes a generic
  per-pane metadata channel lets a separate tool supply quota text without owning the terminal.

### 5.5 Ovis

- **Canonical:** Ovis, `https://github.com/devswha/ovis`, commit
  `ca4f18826746e85276f7c4f1291a9eb7fd5459e5`, inspected 28 November 2026. Last activity
  28 November 2026.
- **Licence:** MIT, `LICENSE`.
- **Capture:** hybrid:
  - reads agent credential files and keychains, then asks each provider's usage endpoint, read-only,
    never refreshing a token [read] (`server/usage.ts:1-21`);
  - reads OpenCode's own store when needed [read] (`server/usage.ts:1-40`);
  - reads a Claude statusline payload when the endpoint refuses [doc] (`docs/guide.md:520-524`);
  - reads another tool's recorded limits where that tool keeps them [doc] (`docs/guide.md:514`);
  - displays herdr plugin metadata tokens [read] (`server/pane-tokens.contract.test.ts:1-20`).
- **Deployment:** local server on the agent's machine; optional account relay or hub; the desktop,
  phone and browser are clients [doc] (`README.md:35-52`).
- **Granularity:** per account: session, week, month, per-model windows, credits, resets
  [doc] (`docs/guide.md:489-524`); per pane, plugin tokens; per chat, a ring with the last request's context and exact token counts on a tap [doc]
  (`docs/guide.md:395-398`). Provider-API usage, not log-derived spend [read]
  (`server/usage.ts`).
- **Presentation:** a strip beside Settings, a popover, Settings, per-pane sidebar tokens, chat
  counts, phone and browser [doc] (`docs/guide.md:489-524`).
- **Missing or stale data:** explicit states for expired sign-in, rate limit, provider failure,
  unreadable file, and another tool's record; last figures stay but are dimmed; asks at most every
  five minutes and honours `Retry-After` [read] (`server/usage.ts:1-21`; [doc]
  `docs/guide.md:511-516`). Nothing runs in the background [doc] (`docs/guide.md:515`).
- **Why it matters here:** the closest match to reet's plan chips, with a stronger provenance story
  ("recorded by another tool", expired, stale) and a generic pane-token channel.

### 5.6 Agent of Empires

- **Canonical:** Agent of Empires (AoE), `https://github.com/agent-of-empires/agent-of-empires`,
  commit `b0161b2edfa6d63a4f8986966c7c305eacca586b`, inspected 28 November 2026. Last activity
  28 November 2026.
- **Licence:** MIT, `LICENSE`.
- **Capture:** two different things that must not be conflated. The session dashboard reads local
  session state and, for structured sessions, ACP-reported context and cumulative cost [read]
  (`src/acp/state.rs:237`, `web/src/components/acp/ComposerControls.tsx:318`). Separately, opt-in
  anonymous product telemetry sends aggregate counts and a per-agent/per-model-family census
  [doc] (`docs/telemetry.md:1-8`). It is not a token-usage warehouse: `usage_snapshot` counts
  sessions, not tokens [doc] (`docs/telemetry.md:11-17`).
- **Deployment:** local TUI or daemon; the web dashboard is served by the daemon, locally or over a
  tunnel [doc] (`docs/guides/web-dashboard.md`).
- **Granularity:** per structured session, the latest context-window percentage and cumulative cost
  [read] (`src/acp/state.rs:237`, `web/src/components/acp/ComposerControls.tsx:318`); aggregate
  session counts by status, agent and model family in telemetry [doc] (`docs/telemetry.md:11-17`).
- **Presentation:** TUI, web dashboard, CLI and HTTP API; no token report or cost chart in the
  dashboard, as far as the pinned files show [read] (`web/src/components/Dashboard.tsx` has no
  token or cost reference).
- **Missing or stale data:** telemetry is opt-in, best effort, no offline buffering, failures
  swallowed [doc] (`docs/telemetry.md:19-31`). Structured usage depends on the agent's ACP report
  [read] (`src/acp/state.rs:237`).
- **Why it matters here:** a nearby product that chose session monitoring and product analytics
  rather than per-user token accounting. It is a useful counter-example, not a template for reet's
  Usage page.

## 6. Observability stacks

These are infrastructure, not agent-aware dashboards. Their relevance is the ingestion contract and
the cost model, not their UI.

### 6.1 OpenTelemetry Collector

- **Canonical:** `https://github.com/open-telemetry/opentelemetry-collector`, commit
  `4c6c46bf6bc6344e4507e5dec2028893f5045767`, inspected 28 November 2026. Last activity
  26 November 2026; module set version `v1.72.0` [read] (`versions.yaml:1-10`).
- **Licence:** Apache-2.0, `LICENSE`.
- **Capture:** receives, processes and exports telemetry over open protocols; it does not instrument
  anything itself [doc] (`README.md:35-48`).
- **Deployment:** agent or gateway, local or server-side [doc] (`README.md:35-48`).
- **Granularity:** whatever the instrumentation emits: spans, metrics and logs [doc]
  (`README.md:35-48`).
- **Presentation:** none; a backend does that [doc] (`README.md:35-48`).
- **Missing or stale data:** no instrumentation, no data; retries and queueing are configuration,
  not promises [doc] (`README.md`).
- **Why it matters here:** a future export path for reet would target this contract, not a vendor
  API. It also explains why "OTEL support" is not itself a dashboard.

### 6.2 OpenTelemetry GenAI semantic conventions

- **Canonical:** `https://github.com/open-telemetry/semantic-conventions-genai`, tag `v0.1.0`,
  commit `d0e74ba6c48bcc4ded473b1828a8212f06b23753`, inspected 28 November 2026. Status
  **Development**, not stable [standard] (`docs/gen-ai/gen-ai-token-metrics.md:6`).
- **Licence:** Apache-2.0, `LICENSE`.
- **Capture:** a naming and aggregation contract for spans and metrics [standard]
  (`docs/gen-ai/gen-ai-spans.md`, `docs/gen-ai/gen-ai-token-metrics.md`).
- **Deployment:** not applicable; a standard.
- **Granularity:** per inference operation: input, output, cache-read, cache-write and reasoning
  tokens, broken down by modality; usage counters and per-operation histograms [standard]
  (`docs/gen-ai/gen-ai-token-metrics.md:30-52`).
- **Presentation:** none; backends decide.
- **Missing or stale data:** the standard warns that the same tokens can appear on agent and
  inference spans, so naive sums double-count; filter by operation name [standard]
  (`docs/gen-ai/gen-ai-token-metrics.md:20-29`).
- **Why it matters here:** it names the double-counting trap any cross-agent rollup will meet. It
  also shows that "tokens by model" is a solved vocabulary, while "tokens by agent session" is not.

### 6.3 Langfuse

- **Canonical:** `https://github.com/langfuse/langfuse`, commit
  `751f68096a9183d9d02e1a31af58d11d8b982743`, inspected 28 November 2026. Last activity
  28 November 2026.
- **Licence:** MIT for content outside `ee/`, `web/src/ee/`, `worker/src/ee/` and
  `packages/shared/src/server/ee/`; those directories use `ee/LICENSE` [read] (`LICENSE:1-8`).
- **Capture:** SDK and OpenTelemetry ingestion, plus an AI gateway that records calls
  [doc] (`README.md:63-75`).
- **Deployment:** self-hosted or Langfuse Cloud [doc] (`README.md:1-15`).
- **Granularity:** traces and observations, token usage and cost per model, users and sessions,
  custom dashboards and metrics API [doc] (`README.md:63-83`).
- **Presentation:** dashboards, charts, tables, trace views and an alerts API [doc]
  (`README.md:81-83`).
- **Missing or stale data:** instrumentation is required; cost depends on a model price map;
  self-hosting needs its own database and object storage [doc] (`README.md:63-75`).
- **Why it matters here:** its spend view is per gateway key, user and model, not per coding-agent
  plan window. It is a different question from "how much of my Claude plan is left".

### 6.4 Helicone

- **Canonical:** `https://github.com/Helicone/helicone`, commit
  `9254d10e5f11af76912f050e6198f274abc2f005`, inspected 28 November 2026. Last activity
  17 November 2026.
- **Licence:** Apache-2.0, `LICENSE`.
- **Capture:** proxy or gateway, with asynchronous SDK logging via OpenLLMetry [doc]
  (`README.md:1-40`).
- **Deployment:** cloud or self-hosted Docker/Helm [doc] (`README.md:49-70`).
- **Granularity:** request, session, provider and model; cost, latency, custom properties; requests
  can carry token usage [doc] (`README.md:1-40`; `docs/faq/enable-stream-usage.mdx:1-6`).
- **Presentation:** dashboard, traces, sessions, charts and exports [doc] (`README.md:1-40`).
- **Missing or stale data:** a streaming call without `include_usage` or the Helicone header can be
  costed wrongly [doc] (`docs/faq/enable-stream-usage.mdx:6`); traffic must go through the proxy or
  gateway [doc] (`README.md:30-40`).
- **Why it matters here:** the proxy is the most complete capture mechanism, and the most invasive.
  It cannot see a coding agent's subscription plan windows unless the agent sends traffic through it.

### 6.5 OpenLLMetry

- **Canonical:** `https://github.com/traceloop/openllmetry`, commit
  `92ffa1c2fde74de10d7960563f389f95f63d6740`, inspected 28 November 2026. Last activity
  24 November 2026.
- **Licence:** Apache-2.0, `LICENSE`.
- **Capture:** in-process OpenTelemetry instrumentation for model providers and vector databases,
  plus a convenience SDK [doc] (`README.md:30-80`).
- **Deployment:** in the application process, exporting to any OTEL backend [doc]
  (`README.md:80-120`).
- **Granularity:** spans per library call, with provider token attributes [doc] (`README.md`).
- **Presentation:** none of its own; a backend does that [doc] (`README.md`).
- **Missing or stale data:** each provider needs an instrumentation package; uninstrumented calls
  are invisible [doc] (`README.md:100-120`).
- **Why it matters here:** it is the cheapest way to add token spans to a codebase that already
  owns the model call, and no help at all for an agent that owns its own process.

### 6.6 Arize Phoenix

- **Canonical:** `https://github.com/Arize-ai/phoenix`, commit
  `2676de0e37cf14b50c41061a9e2c0922c974eff8`, inspected 28 November 2026. Last activity
  26 November 2026.
- **Licence:** Elastic License 2.0, `LICENSE` (not an OSI licence).
- **Capture:** OpenTelemetry and OpenInference instrumentation [doc] (`README.md:61-79`).
- **Deployment:** local machine, container, self-hosted or Arize cloud [doc] (`README.md:79`).
- **Granularity:** spans and traces; token counts and model pricing rolled up to trace and project
  level; custom pricing [doc]
  (`docs/phoenix/release-notes/06-2025/06-25-2025-cost-tracking.mdx:8-20`).
- **Presentation:** trace tables, metric charts, cost summaries, dashboards [doc]
  (`docs/phoenix/release-notes/06-2025/06-25-2025-cost-tracking.mdx`, `README.md`).
- **Missing or stale data:** token counts must be present on spans; manual instrumentation must add
  them; otherwise cost is absent [doc]
  (`docs/phoenix/release-notes/06-2025/06-25-2025-cost-tracking.mdx:14-20`).
- **Why it matters here:** the licence is a real constraint for a self-hosted product, and its cost
  rollup is trace-shaped, which suits API calls but not plan windows.

## 7. Agent and provider surfaces

These are the surfaces a coding agent or model provider already ships. Only public, high-level usage
surfaces are recorded; storage formats are out of scope.

### 7.1 OpenCode

- **Canonical:** `https://github.com/anomalyco/opencode`, commit
  `c3fa442b45255b9eb3e1943cbbcf66bbadaf14b1`, inspected 28 November 2026. Last activity
  28 November 2026.
- **Licence:** MIT, `LICENSE`.
- **Capture:** its own server records session data; the CLI and app read that server, and the hosted
  Console exports usage [read] (`packages/cli-rs/crates/cli/src/commands/stats.rs:1-80`;
  [doc] `services/site/src/docs/content/console/api/usage-export.mdx`).
- **Deployment:** local CLI/app with a local server; Console for hosted models.
- **Granularity:** CLI stats for a day range, a year or all time, by session and project, with optional model,
  tool and cost detail [read] (`packages/cli-rs/crates/cli/src/commands/stats.rs:1-120`). Console CSV: UTC
  day, member or service account, provider, model, requests, input, output, cache read, cache
  write, cost [doc] (`services/site/src/docs/content/console/api/usage-export.mdx:1-80`). The app's
  Usage dialog shows plan budgets, Go windows and credits [read]
  (`packages/app/src/usage/limits.ts:1-90`).
- **Presentation:** terminal stats cards, JSON, app dialog, Console CSV [read]/[doc] as above.
- **Missing or stale data:** stats need a reachable local server and time out after 30 seconds
  [read] (`packages/cli-rs/crates/cli/src/commands/stats.rs:100-120`); the dialog has loading,
  refreshing, signed-out and failed states [read] (`packages/app/src/usage/machine.ts:1-50`);
  the Console CSV covers a workspace's hosted usage [doc]
  (`services/site/src/docs/content/console/api/usage-export.mdx`).
- **Why it matters here:** OpenCode already has the two surfaces reet would otherwise build:
  per-session token stats and per-plan budget windows. reet counts its ACP chats; it does not read
  OpenCode's local stats or Console CSV.

### 7.2 Cline

- **Canonical:** `https://github.com/cline/cline`, commit
  `d92f9393acec3f7f6d8b2bdf59f2c7e1d23ccb87`, inspected 28 November 2026. Last activity
  28 November 2026.
- **Licence:** Apache-2.0, `LICENSE`.
- **Capture:** the agent records per-task usage; the desktop UI reads it, and enterprise deployments
  can emit OpenTelemetry events [doc] (`docs/enterprise-solutions/monitoring/opentelemetry-events.mdx`).
- **Deployment:** IDE extension, desktop app, CLI or SDK; OTEL exports to a backend.
- **Granularity:** current-request context (input, output, cache read, context window) in the ring,
  task history token usage, and a `task.tokens` OTEL event with input, output, cached and cost
  [read] (`sdk/packages/ui/components/agent-context-usage.tsx:1-40`; [doc]
  `docs/enterprise-solutions/monitoring/opentelemetry-events.mdx:128`). SDK agents expose
  `usage.inputTokens`, `usage.outputTokens`, `usage.totalCost` [doc]
  (`docs/sdk/model-providers.mdx:98-106`).
- **Presentation:** a context ring and popover in the composer, task history cards, and whatever
  the OTEL backend draws [doc] (`docs/usage/tui.mdx:39`; `sdk/packages/ui/components/agent-context-usage.tsx`).
- **Missing or stale data:** the ring is explicitly "current request context metrics, not
  accumulated session token traffic" [read]
  (`sdk/packages/ui/components/agent-context-usage.tsx:5`); it renders nothing when usage or context
  size is unavailable [read] (same file, `:34-37`); OTEL events are emitted only when the integration is enabled [doc]
  (`docs/enterprise-solutions/monitoring/opentelemetry-events.mdx:1-10`).
- **Why it matters here:** the ring is a good compact presentation, but its own comment is the
  warning: context size is not a usage total. reet counts the accumulated reports, which is the
  right choice.

### 7.3 Codex

- **Canonical:** `https://github.com/openai/codex`, commit
  `065e18b04021008e2e7d504db8dc50275f589f73`, inspected 28 November 2026. Last activity
  28 November 2026.
- **Licence:** Apache-2.0, `LICENSE`.
- **Capture:** the app-server protocol exposes account token usage and per-thread usage; a turn-cost
  worker polls the backend for estimated and native dollar usage [read]
  (`codex-rs/app-server-protocol/src/protocol/v2/thread_usage.rs:1-40`,
  `codex-rs/app-server/src/turn_cost_worker.rs:1-50`).
- **Deployment:** local agent; backend calls for authenticated account usage.
- **Granularity:** account lifetime tokens, peak daily tokens, streaks and daily buckets
  [read] (`codex-rs/app-server-protocol/schema/typescript/v2/AccountTokenUsageSummary.ts`,
  `.../AccountTokenUsageDailyBucket.ts`); per thread, a breakdown by model, reasoning effort and
  speed with input, cached input, output, total, estimated credits and native USD [read]
  (`.../ThreadUsage.ts`).
- **Presentation:** protocol data only; the client decides [read] (same files).
- **Missing or stale data:** native usage may be unknown rather than zero [read]
  (`thread_usage.rs:8-14`); the worker polls every 150 seconds with a 15-second timeout and bounded
  retries [read] (`turn_cost_worker.rs:20-30`).
- **Why it matters here:** it is the most granular agent-owned usage protocol in this set, and it
  separates native dollars from credit estimates. reet's token counts are coarser but need no
  polling.

### 7.4 Ollama Cloud

- **Canonical:** `https://github.com/ollama/ollama`, commit
  `d227b7e210b569e9e01c6b4b0c40748e73dcd01a`, inspected 28 November 2026. Last activity
  27 November 2026.
- **Licence:** MIT for the repository, `LICENSE`; the hosted service is not covered by that licence.
- **Capture:** the hosted Console keeps usage; the documented API returns it [doc]
  (`docs/cloud/usage.mdx:1-30`, `docs/api/cloud-usage.mdx:1-80`).
- **Deployment:** hosted service; the local CLI can run cloud models but the usage account is
  server-side [doc] (`docs/cloud.mdx`, `docs/cloud/usage.mdx`).
- **Granularity:** total request count, USD usage, input, cached input and output tokens; hourly
  buckets for 24 hours and daily buckets for 7 or 30 days [doc]
  (`docs/api/cloud-usage.mdx:20-80`). The page also covers balances, plans and (for admins) team
  usage [doc] (`docs/cloud/usage.mdx`).
- **Presentation:** web usage page at `https://ollama.com/settings`, pricing page, JSON API
  [doc] (`docs/cloud/usage.mdx:5-12`).
- **Missing or stale data:** "New usage may take time to appear" [doc]
  (`docs/cloud/usage.mdx:20`, `docs/api/cloud-usage.mdx`); the final bucket is `partial: true`;
  ranges are UTC and bounded to 30 days [doc] (`docs/api/cloud-usage.mdx:40-80`).
- **Why it matters here:** the cleanest provider-side contract: token totals, cost and time buckets
  in one response, with an explicit lag warning. It is also the model for how reet could state
  "hosted usage is reported by the provider, not counted here".

### 7.5 Provider consoles (Anthropic and OpenAI)

- **Canonical:** Anthropic's Claude Code cost and usage documentation,
  `https://code.claude.com/docs/en/costs`, and OpenAI's developer console. These are unversioned web
  pages, fetched 28 November 2026. There is no commit or tag to pin; this is an explicit gap, not a
  pinned source [unverified].
- **Licence:** documentation, not software; the products are proprietary.
- **Capture:** the provider's own account records. In Claude Code, the `/usage` command opens plan
  usage, prompt-cache statistics and a plan breakdown; the team console has analytics and spend
  reports [doc] (the costs page).
- **Deployment:** server-side, in the provider's console.
- **Granularity:** plan windows, credits, token counts and spend; team analytics [doc]. The exact
  fields were not verified against a live account [unverified].
- **Presentation:** terminal `/usage`, the Claude Console, and OpenAI's dashboard [doc]/[unverified].
- **Missing or stale data:** the pages describe failure states for the usage request, but the
  behaviour was not exercised [unverified].
- **Why it matters here:** it is the source of truth reet's plan reader already queries. A research
  note should not treat a marketing page as observed behaviour, hence the strong label.

## 8. Comparison

"Missing data" is what the project does when a number is absent, not a criticism. "Activity" is the
pinned commit date.

| Project | Source | Local/server | Granularity | Presentation | Missing data | Licence/activity |
| --- | --- | --- | --- | --- | --- | --- |
| OpenUsage | Provider APIs | Local | Account, plan window, credits, some daily tokens | Menu bar, panels, JSON CLI | Hidden when provider omits; CLI exit 4 when nothing fetched | MIT, 20 Nov 2026 |
| ccusage | Agent JSONL logs | Local | Day/week/month/session/5h block, model, project, tokens, cost | CLI tables, JSON, statusline | Omits rows with no tokens or cost; no plan limits | MIT, 28 Nov 2026 |
| Claude Code Usage Monitor | JSONL, statusline, opt-in OAuth API | Local | Session, message, token, cost, project/model/day | Rich terminal, state, CSV/JSON | Explicit provenance; falls back to labelled estimate | MIT, 27 Jun 2026 |
| herdr | Plugin metadata | Local | Whatever a plugin reports | Sidebar and pane tokens | Token expires or is cleared; no accounting | Apache-2.0, 20 Nov 2026 |
| Ovis | Credential files, provider APIs, statusline, plugin | Local with optional relay | Account/window/model, pane token, chat tokens | Strip, popover, settings, phone | Expired, rate-limited, failed, unreadable, recorded-by-another-tool states | MIT, 28 Nov 2026 |
| Agent of Empires | ACP session state; opt-in telemetry | Local/daemon | Per-session context/cost; aggregate session counts | TUI, web dashboard, CLI | Telemetry opt-in and best effort; no token warehouse | MIT, 28 Nov 2026 |
| OTel Collector | OTEL receivers | Local or server | Whatever is instrumented | None (backend) | No instrumentation, no data | Apache-2.0, 26 Nov 2026 |
| GenAI semconv | Standard | Not applicable | Per inference operation, token categories | None (backend) | Warns of double counting across spans | Apache-2.0, tag v0.1.0 |
| Langfuse | SDK/OTEL/gateway | Self-host or cloud | Trace, model, user, session, cost | Dashboards, charts, traces | Needs instrumentation and price map | MIT plus EE dirs, 28 Nov 2026 |
| Helicone | Proxy/gateway/SDK | Self-host or cloud | Request, session, provider, model, cost | Dashboard, charts, export | Streaming usage must be enabled; proxy required | Apache-2.0, 17 Nov 2026 |
| OpenLLMetry | In-process OTEL | Local in app | Spans per call, provider tokens | None (backend) | Uninstrumented calls invisible | Apache-2.0, 24 Nov 2026 |
| Phoenix | OTEL/OpenInference | Local, container, cloud | Span/trace, token cost rolled to trace/project | Traces, charts, cost summaries | Token attrs must be present | ELv2, 26 Nov 2026 |
| OpenCode | Own server, Console | Local server; hosted Console | Session, day, project, model, cost, plan budgets | CLI stats, app dialog, Console CSV | Server must be reachable; dialog has failure states | MIT, 28 Nov 2026 |
| Cline | Agent record, OTEL | Local; OTEL backend | Current context, task tokens, cost | Ring/popover, history, OTEL backend | Ring is context only; OTEL opt-in | Apache-2.0, 28 Nov 2026 |
| Codex | App-server protocol, backend | Local; backend poll | Account, day, thread, model/effort/speed, credits, USD | Protocol only (client decides) | Unknown is distinct from zero; poll lag | Apache-2.0, 28 Nov 2026 |
| Ollama Cloud | Hosted Console API | Server | Hour/day, request, tokens, USD | Web page, JSON API | Usage may lag; final bucket partial | MIT repo, 27 Nov 2026 |
| Provider consoles | Provider account | Server | Plan windows, credits, spend, team analytics | `/usage`, console dashboards | Failure states documented, not exercised | Proprietary, unpinned |

## 9. Presentation ideas worth copying

Section 8 records observed behaviour. This section is proposals. Nothing here is a reet design or a
commitment.

1. **A provenance word on every figure.** Claude Code Usage Monitor labels `official`,
   `local_estimate`, `experimental` and `unknown` [doc]. reet already tells the difference between a
   plan read and a token report, but not in one word. A short source label per block would be
   cheaper than a long explanatory sentence.
2. **"Not reported" is a state, not zero.** OpenUsage hides a metric the provider does not report
   [doc]; Cline renders no ring when context size is unknown [read]. reet does this for tokens and
   plan figures; the same rule should survive any new breakdown (cost, model, per-day).
3. **A compact context ring beside a separate usage total.** Cline's ring shows the current
   request's context, not accumulated traffic [read]. reet's chat strip already separates context
   left from plan left; that distinction is easy to lose when adding a "tokens" badge.
4. **Group by what stops the work first.** OpenUsage and Ovis order accounts by the limit closest to
   running out, and fold the rest into `+N` [doc]/[read]. reet's plan chips already pick the
   tightest window; the copyable part is the fold and the ordering rule.
5. **A per-pane extension channel beats a hard-coded agent list.** herdr lets any plugin report an
   arbitrary token with a TTL [read]. For reet, the equivalent is not a plugin system but keeping
   the token report a small, agent-agnostic frame (`acp-usage-v1`) rather than a per-agent schema.
6. **Show the window and its reset, not just a percentage.** Every mature tool in this set names the
   reset time [doc: OpenUsage, Ovis, Ollama]. A percentage without a horizon invites the wrong
   decision.
7. **A lag sentence where the source is known to lag.** Ollama says "New usage may take time to
   appear" [doc]. reet says reports are lost while disconnected (`docs/usage.md:59`); the same
   explicit sentence belongs anywhere a figure can be late.
8. **Cost as a mode, not a stored fact.** ccusage offers recorded, calculated and display-only cost
   [doc]. If reet ever adds price, keeping the raw token count authoritative and the price a
   presentation mode avoids locking a wrong price into history.
9. **One stable machine-readable envelope.** OpenUsage's `openusage.limits.v2` and Ollama's usage
   response are small, documented and versioned [doc]. reet already has a documented JSON read
   (`docs/usage.md:71-80`); versioning it before third parties depend on it is cheaper now.
10. **Do not copy a proxy.** Helicone's completeness comes from sitting in the request path [doc].
    reet's outbound-only, no-proxy architecture is a deliberate advantage; a usage feature that
    needs traffic to pass through reet would trade that away.

## 10. Disagreements, unresolved identities and gaps

### 10.1 Sources that disagree

- **Plan windows vs tokens.** Provider APIs report plan consumption as percentages and resets; agent
  logs report tokens. OpenUsage explicitly refuses to derive spend from logs or apply pricing
  [doc] (`docs/providers.md`), while ccusage and ccusage-derived tools do exactly that [doc]
  (`docs/guide/cost-modes.md`). Both are defensible because they answer different questions. reet
  already keeps them in separate blocks (`docs/usage.md:19-40`); this research found no reason to
  merge them.
- **Context size vs token total.** Cline's ring is current-request context [read]; its SDK usage
  total is per run [doc] (`docs/sdk/model-providers.mdx:98-106`). A UI that shows one number for
  "tokens" without saying which is which will mislead.
- **"Usage" meaning product analytics.** Agent of Empires' `usage_snapshot` counts sessions and
  features, not tokens [doc] (`docs/telemetry.md:11-17`). The word is overloaded across projects.
- **OpenCode's lag.** Ollama's docs warn that new usage may take time to appear; OpenCode's Console
  docs do not say so [doc] (`docs/api/cloud-usage.mdx`, OpenCode `usage-export.mdx`). No OpenCode
  lag claim is made here.

### 10.2 Unverified or unpinned

- **Provider consoles.** Anthropic's costs page and OpenAI's console have no commit or tag. The
  high-level surfaces are recorded with `[doc]`/`[unverified]`, and no field-level behaviour is
  claimed. This is the largest evidence gap in the document.
- **Near-named projects.** `sheprd`, `collie`, `shepherdr` and the `agents-of-empire` variants were
  seen only in search results; nothing was cloned or read.
- **Running behaviour.** No project was executed. Anything about how a UI actually behaves under a
  slow provider, a locked keychain or a deleted log is either read from code or marked unverified.
- **Licence compatibility.** Licences were read, not analysed for compatibility with reet's
  distribution. Phoenix's ELv2 in particular is not an OSI licence and would need a legal read
  before reuse.

### 10.3 Research gaps

- **No team or multi-user usage study.** Only OpenCode's Console export, Ollama's team admin and
  provider consoles expose team rollups; none was exercised.
- **No pricing-table study.** Every cost-capable project has its own price map and none was compared
  for coverage or staleness.
- **No long-running staleness test.** The five-minute caches, 150-second polls and 90-day retention
  are read from code or docs, not observed over time.
- **No terminal-agent token capture prior art.** Every token-counting tool in this set either
  instruments the request, parses a log, or reads a provider API. None reads a plain terminal's
  screen for tokens. That supports reet's `terminal_only` answer rather than challenging it.
- **Only English documentation was read.** Localised docs may state different limits.

## 11. Verification performed

- Every reet path cited was checked against the baseline commit
  `4663570e865899e43ac4b8988fd600a756b8d81d` in this worktree.
- Every external repository path was read from the pinned commit or tag recorded in its profile.
- Every external URL in the profiles was checked for resolution on 28 November 2026; the provider
  console pages are the only unpinned sources.
- A temporary claim-to-citation checklist covered every comparison row and substantive statement;
  it is not committed.
- `git diff --check`, `mkdocs build --strict` and `python3 scripts/check-docs.py` were run after the
  document was written. `docs/research/` stays in `exclude_docs` (`mkdocs.yml:97-103`), so the page
  is not published and the published-site checks do not see it.
