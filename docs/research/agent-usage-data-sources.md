# Agent usage data sources for opencode, Cline and Ollama Cloud

Research note, 28 November 2026. This page asks what usage data opencode, Cline
and Ollama expose beyond the agent's own command line, so a later design can
choose a collector without guessing. It does not design a schema, collector,
stats surface or navigation change, and it does not survey other open-source
projects. Those are separate parts of the wider effort.

## 1. Scope and method

### Platforms and installed versions

| Tool | Installed command | Version | Source studied | Observed platform |
| --- | --- | --- | --- | --- |
| opencode | `~/.opencode/bin/opencode` | 1.19.6 | tag `v1.19.6`, commit `f4e363c8295fa90a03dddc451882fffe8fbce357` | Linux x86-64, Ubuntu 24.04.5 |
| Cline CLI | `/usr/local/bin/cline` | 3.0.75 | tag `cli-v3.0.75`, commit `06f0ec711ea417430d552b98e7911fdac6f495a1` | Linux x86-64, Ubuntu 24.04.5 |
| Ollama | `/usr/local/bin/ollama` | 0.40.4 | tag `v0.40.4`, commit `45e6011815c74acde6a346512856b69dd79dd22b` | Linux x86-64, Ubuntu 24.04.5 |

The installed versions and the pinned tags agree for all three tools. The
Cline source checkout is the CLI tag, not a desktop or VS Code tag. Where this
note says "Cline" without a qualifier it means the CLI and its shared SDK/store
packages at that commit.

### Evidence and confidence

Every factual claim below is tagged with an evidence reference and a
confidence. The references are defined in section 7.

| Confidence | Meaning in this note |
| --- | --- |
| High | Reproduced by a safe local probe, or an explicit code path read at the pinned commit, or both. |
| Medium | Upstream documentation or source, with the runtime not fully exercised. |
| Low | Partial or inferred. Wording stays conditional. |

"Not verified" records absence of evidence. It is not a claim that something
does not exist. "Not installed" and "could not access" are explicit outcomes,
not negative findings.

### Privacy and probing constraints

- Upstream source at an immutable tag was read first, then local storage was
  inspected read-only.
- No real conversation content, prompt, response, account id, credential or
  token was read out. SQLite schemas were read with Python's `sqlite3` module
  in read-only URI mode. JSON files and `cline history --json` were reduced to
  key names and key paths only.
- No agent session was started, no prompt was sent, no billable request was
  made, no account was authenticated, no live traffic was intercepted and no
  TLS or proxy experiment was run.
- The Ollama Cloud endpoint was not called. It needs an account key and would
  read private account usage, which the probing boundary excludes.
- `sqlite3` is not installed in this environment (`command -v sqlite3` returned
  nothing). Python 3's `sqlite3` module was used instead, read-only.

### Probe log

| Probe | Result |
| --- | --- |
| `opencode --version` | `1.19.6` |
| `cline --version` | `3.0.75` |
| `ollama --version` | `ollama version is 0.40.4` |
| `uname -a` | Linux x86-64, kernel 7.0.0-42-generic |
| `/etc/os-release` | Ubuntu 24.04.5 LTS |
| `curl -sS http://127.0.0.1:11434/api/version` | `{"version":"0.40.4"}` |
| `opencode stats --days 1 --tools 0` | Rendered a text table of sessions, messages, cost, tokens and tool counts. Exit 0. |
| `opencode stats --help` | Lists `--days`, `--tools`, `--models`, `--project`; no JSON flag. |
| `cline history --json --limit 3` piped through `jq 'map({keys, metadata_keys, usage_keys, aggregate_keys})'` | Confirmed row and usage key names only. No titles, prompts, costs or token values were printed. |
| Read-only schema query on `~/.local/share/opencode/opencode.db` | `session` table has cost and token columns; `message.data` has `cost` and `tokens`; `part.data` has `step-finish` usage. |
| Read-only schema query on `~/.cline/data/db/sessions.db` | `sessions.metadata_json` and `schedule_executions.tokens_used` / `cost_usd`. |
| Key-path scan of `~/.cline/data/sessions/*/*.messages.json` | 17 message files, 7 contain per-message `metrics`; fields were key names only. |
| Inventory of `~/.ollama` | `config.json`, `id_ed25519`, `id_ed25519.pub`, `models/`, `cache/`, `backup/`. No usage history file found. |
| `git ls-remote` for the three tags | Pinned commits above. |

### Error and uncertainty handling

| Case | How this note records it | Where it appears |
| --- | --- | --- |
| Agent not installed, or version unknown | Records the absent command and marks the affected claim Not verified. No path is assumed. | Version table and probe log |
| Source and installed version disagree | Pins the source commit, records both versions, and treats runtime claims as Medium until reproduced. | Version table, confidence definitions |
| OS or config path differs | States the Linux probe and marks other platforms Not verified. Lists the environment overrides that change each path. | Each location table |
| Storage absent or inaccessible | Records the inventory or the failed command, then says no store was found or could not be accessed. Never turns that into a negative claim. | Probe log, Ollama local storage |
| Storage encrypted or credentials protected | Does not read it. Records the boundary and the limitation. | Scope and method |
| Storage migrated or schema-incompatible | Cites the migration or schema version and says older or unopened stores may lack fields. | opencode migration, Cline schema |
| Deletion, compaction or log rotation loses detail | Marks the loss against the source and prefers the surviving aggregate. | opencode pruning, Cline compaction |
| Cloud page or API behind auth, or only aggregates | Rates the interface High and the runtime Medium, then names the unprobed behaviour. | Ollama Cloud |
| Documented capability not confirmable in source or runtime | Keeps it Medium and adds it to open questions. | Cline OTel, schedule runs, Ollama Cloud |
| Conflicting evidence | Records both sides and escalates to an open question rather than choosing silently. | Section 6 |
| Probe skipped for privacy or cost | Records the probe that was not run and why. | Ollama Cloud, real session content |

### Out of scope

Application code, collectors, stats changes, UX, schema design, navigation,
new dependencies, prior-art on other projects, and publication of this page.
Research pages are excluded from MkDocs publication by `mkdocs.yml`.

## 2. opencode

### 2.1 Data sources and locations

| Source | Location | Evidence | Confidence | Limitation |
| --- | --- | --- | --- | --- |
| Main local database | `~/.local/share/opencode/opencode.db` on Linux; `$XDG_DATA_HOME/opencode/opencode.db` when XDG data is overridden | S1:`packages/core/src/global.ts:10-21`, S1:`packages/core/src/database/database.ts:43-54`; observed | High | The filename can change with the install channel unless the channel is `latest`, `beta` or `prod`, or `OPENCODE_DISABLE_CHANNEL_DB` is set. |
| Database override | `OPENCODE_DB` may be an absolute path or a name relative to the data directory | S1:`packages/core/src/database/database.ts:43-47` | High | A collector must honour the same variable or it can read the wrong database. |
| Write-ahead log sidecars | `opencode.db-wal`, `opencode.db-shm` beside the database | Observed | High | A read-only reader can see a stale snapshot if the WAL is not checkpointed; SQLite read-only URI mode is the safe default. |
| CLI stats | `opencode stats` | D1:`packages/web/src/content/docs/cli.mdx:447-462`, S1:`packages/opencode/src/cli/cmd/stats.ts:49-68`; probed | High | Human-readable table only; no JSON output option in 1.19.6. |
| Session export | `opencode export <sessionID>` | D1:`packages/web/src/content/docs/cli.mdx:466-468`; help output mentions JSON | Medium | The export includes conversation data, not just usage, so it is a poor collector input for privacy reasons. |
| Logs | `~/.local/share/opencode/log/opencode.log` | S1:`packages/core/src/global.ts:22-23`, S1:`packages/core/src/observability/logging.ts:49`; observed | High | This is an operational log, not a usage record. Its size on the measured machine (about 220 MB) also makes it a poor primary source. |

The measured database was about 35 GB including the WAL. That size is an
observation, not a limit, but it rules out reading the whole database on every
poll without a targeted query.

### 2.2 Storage and response format

The database is SQLite. Usage exists at two levels.

The `session` table stores rolled-up totals as plain columns:

```sql
-- Synthetic excerpt of the opencode session table, not a real row.
CREATE TABLE session (
  id TEXT PRIMARY KEY,
  cost REAL NOT NULL DEFAULT 0,
  tokens_input INTEGER NOT NULL DEFAULT 0,
  tokens_output INTEGER NOT NULL DEFAULT 0,
  tokens_reasoning INTEGER NOT NULL DEFAULT 0,
  tokens_cache_read INTEGER NOT NULL DEFAULT 0,
  tokens_cache_write INTEGER NOT NULL DEFAULT 0,
  time_created INTEGER NOT NULL,
  time_updated INTEGER NOT NULL,
  time_archived INTEGER
);
```

Evidence: S1:`packages/core/src/session/sql.ts:43-59`, S1:`packages/core/src/database/schema.sql.ts:3-10`; observed schema. Confidence
High. Limitation: other columns are omitted here for brevity.

The `message.data` column is JSON and carries `cost`, `tokens`, `modelID`,
`providerID`, `role`, `agent` and `time`. The `part.data` column is JSON; parts
of type `step-finish` carry the same cost and token shape. A synthetic message
and part follow:

```json
{
  "role": "assistant",
  "providerID": "example-provider",
  "modelID": "example-model",
  "cost": 0.0012,
  "tokens": {
    "total": 1234,
    "input": 1000,
    "output": 200,
    "reasoning": 34,
    "cache": { "read": 400, "write": 0 }
  },
  "time": { "created": 1790000000000, "completed": 1790000005000 }
}
```

```json
{
  "type": "step-finish",
  "reason": "stop",
  "cost": 0.0012,
  "tokens": {
    "total": 1234,
    "input": 1000,
    "output": 200,
    "reasoning": 34,
    "cache": { "read": 400, "write": 0 }
  }
}
```

Evidence: S1:`packages/schema/src/v1/session.ts:453-485` (message),
S1:`packages/schema/src/v1/session.ts:240-256` (step),
S1:`packages/core/src/database/migration/20260510033149_session_usage.ts:14-53`;
observed key names. Confidence High. Limitation: `total` is optional, and older
rows can have zeroes until the migration has run.

### 2.3 Available usage fields

| Field | Where | Meaning | Confidence | Limitation |
| --- | --- | --- | --- | --- |
| `cost` | `session.cost`, assistant message/step `cost` | Provider-reported or calculated cost for the session, message or step | High | Provider pricing data can change; a stored cost is a historical value, not a re-computation. |
| `tokens_input` / `tokens.input` | session column / message and step | Input tokens | High | Semantics follow the provider's usage report. |
| `tokens_output` / `tokens.output` | session column / message and step | Output tokens | High | Reasoning is stored separately. |
| `tokens_reasoning` / `tokens.reasoning` | session column / message and step | Reasoning tokens | High | Not every provider reports reasoning separately. |
| `tokens_cache_read` / `tokens.cache.read` | session column / message and step | Cache-read input tokens | High | Not every provider reports cache reads. |
| `tokens_cache_write` / `tokens.cache.write` | session column / message and step | Cache-write input tokens | High | Not every provider reports cache writes. |
| `modelID`, `providerID` | assistant message | Model attribution | High | The `session.model` column stores one model, so a session that switches models needs message-level data for an accurate breakdown. |
| Tool usage | `part.data` where `type` is `tool` | Tool name counts | Medium | This is activity, not inference usage. The CLI counts it; it is not a token or cost field. |

The `opencode stats` command derives its report from these fields. It sums
session cost and tokens, counts assistant messages per provider/model, and
counts tool parts. Evidence: S1:`packages/opencode/src/cli/cmd/stats.ts:163-247`,
S1:`packages/opencode/src/cli/cmd/stats.ts:24-47`. Confidence High. Limitation:
the command's model breakdown adds reasoning tokens to output tokens
(`stats.ts:196-201`) while the session total keeps reasoning separate
(`stats.ts:238-242`). A collector should choose one convention and state it.

### 2.4 Granularity and timestamps

| Level | Timestamp | Granularity | Evidence | Confidence | Limitation |
| --- | --- | --- | --- | --- | --- |
| Session | `session.time_created`, `session.time_updated`, optional `time_archived` | One aggregate per session | S1:`packages/core/src/session/sql.ts:43-59`, S1:`packages/core/src/database/schema.sql.ts:3-10` | High | `time_updated` moves whenever the session changes, so it is not a usage timestamp. |
| Message | `message.data.time.created` and `time.completed` | One usage record per assistant message | S1:`packages/schema/src/v1/session.ts:453-485`; observed | High | User messages do not carry usage. |
| Step | Part time fields, with a `step-finish` part | One usage record per model step | S1:`packages/schema/src/v1/session.ts:240-256`; observed | High | A single assistant message can contain more than one step, so summing messages and steps together double-counts. |
| CLI window | Filter on `session.time_updated` | Whole sessions only | S1:`packages/opencode/src/cli/cmd/stats.ts:95-113` | High | `--days` includes a session if it was touched in the window, then reports the session's whole totals. A session started before the window contributes all of its usage. |

Timestamps are epoch milliseconds. The CLI converts them for display only.
Confidence High.

### 2.5 Retention and deletion/compaction behaviour

| Behaviour | Evidence | Confidence | Limitation |
| --- | --- | --- | --- |
| Explicit session removal deletes the session and its children | S1:`packages/opencode/src/session/session.ts:606-623` | High | The code publishes a deleted event and removes events; the database cascade is part of the event store, not a separate retention job. |
| Archiving hides a session from the default list but keeps it | S1:`packages/opencode/src/session/session.ts:557-563`, S1:`packages/opencode/src/session/session.ts:755-757` | High | Archived sessions still contribute to an all-time query unless the collector filters them out. |
| Compaction pruning erases old tool output, not usage fields | S1:`packages/opencode/src/session/compaction.ts:270-317` | High | The prune path modifies completed tool parts only; it does not rewrite session or step usage. |
| Automatic age-based retention | Not verified | Not verified | No automatic purge was found in the read paths, but this note cannot prove one is absent. |

For a collector, deletion is a real removal event. Archiving is not. Usage that
only exists in a deleted session is gone.

### 2.6 Reliability and version/platform constraints

| Constraint | Evidence | Confidence | Limitation |
| --- | --- | --- | --- |
| Usage columns were added by migration `20260510033149_session_usage` | S1:`packages/core/src/database/migration/20260510033149_session_usage.ts:4-13` | High | A database that has never opened with a version carrying this migration will lack the columns. |
| The database filename depends on install channel | S1:`packages/core/src/database/database.ts:43-54` | High | A fixed `opencode.db` path is wrong for some channels. |
| The database is SQLite with WAL | Observed `-wal` and `-shm` files | High | A long-running writer can hold locks; read-only readers should use a busy timeout. |
| `opencode stats` loads all sessions before filtering | S1:`packages/opencode/src/cli/cmd/stats.ts:80-113` | High | The measured database had 887 sessions and about 35 GB, so this can be slow and memory-heavy. |
| The stats command has no machine-readable output | `opencode stats --help`; D1:`packages/web/src/content/docs/cli.mdx:455-462` | High | A collector must query SQLite or parse a human table; parsing is brittle. |
| Model attribution needs message-level data | S1:`packages/opencode/src/cli/cmd/stats.ts:183-202` | High | Session rows carry one `model`, so model switches are only visible per assistant message. |
| Platform paths | Linux probe only | Medium | macOS and Windows use different XDG or app-data roots; not probed here. |

### 2.7 Retroactive versus new-session capture

The usage migration backfills session totals from existing assistant messages:

```sql
-- Synthetic shape of the backfill, not executable here.
UPDATE session
SET cost = (
  SELECT sum(coalesce(json_extract(message.data, '$.cost'), 0))
  FROM message
  WHERE message.session_id = session.id
    AND json_extract(message.data, '$.role') = 'assistant'
);
```

Evidence: S1:`packages/core/src/database/migration/20260510033149_session_usage.ts:14-53`.
Confidence High. Limitation: the backfill can only use messages that survived in
the database. Deleted sessions or pruned parts are not recoverable.

New sessions are captured as messages are projected. A collector that reads the
database can therefore recover usage for sessions created before it was
installed, provided the database still has the messages. For pre-migration
databases, the migration must run at least once.

### 2.8 Evidence and confidence

The high-confidence claims are the database location and schema, the usage
columns, the per-message and per-step JSON shape, the CLI command and its lack
of JSON output, the explicit deletion path, and the backfill migration. The main
unverified area is automatic retention. The main practical limitation is size:
the measured database is large, so a collector should query columns and JSON
paths rather than load all sessions.

## 3. Cline

### 3.1 Data sources and locations

| Source | Location | Evidence | Confidence | Limitation |
| --- | --- | --- | --- | --- |
| Cline root | `~/.cline`, or `CLINE_DIR` | S2:`sdk/packages/shared/src/storage/paths.ts:158-167`; observed | High | Desktop and VS Code can use different roots; this note covers the CLI. |
| Data root | `<Cline root>/data`, or `CLINE_DATA_DIR` | S2:`sdk/packages/shared/src/storage/paths.ts:186-192` | High | A collector must honour the override. |
| Session SQLite database | `<data root>/db/sessions.db`, or `CLINE_DB_DATA_DIR` | S2:`sdk/packages/core/src/services/storage/sqlite-session-store.ts:29-45`, S2:`sdk/packages/shared/src/storage/paths.ts:247-253`; observed | High | SQLite is the preferred backend, with a file fallback if it cannot start. |
| Session manifests | `<data root>/sessions/<id>/<id>.json`, or `CLINE_SESSION_DATA_DIR` | S2:`sdk/packages/shared/src/storage/paths.ts:194-200`, S2:`sdk/packages/core/src/runtime/host/local-runtime-host.ts:594-596`; observed | High | The manifest is written as an artifact even when SQLite is the index. |
| Message artifacts | `<id>.messages.json` in the same folder | S2:`sdk/packages/core/src/runtime/host/local-runtime-host.ts:595-596`; observed | High | Older sessions can lack per-message `metrics`. |
| Compaction sidecar | `<id>.compaction.json` | S2:`sdk/packages/core/src/services/session-artifacts.ts:82-86`; observed | High | This is context state, not a replacement for the manifest totals. |
| CLI history | `cline history --json` | S2:`apps/cli/src/commands/history.ts:152-168`; probed | High | The JSON rows include prompt and title fields, so a collector must project only usage fields. |
| Scheduled-run records | `schedule_executions` in `sessions.db` | S2:`sdk/packages/shared/src/db/sqlite-db.ts:253-268`; observed schema | High | The measured database had zero schedule executions; runtime was not exercised. |
| Search index | `<data root>/db/session-search.db` | Observed | High | It indexes conversation text, not usage. |
| Hub databases | `hub-events-*.db`, `hub-runs-*.db` | Observed schema | High | Their schemas have no token or cost columns. |
| OpenTelemetry | `task.tokens` events when OTel is enabled | D2:`docs/enterprise-solutions/monitoring/opentelemetry-events.mdx:126-129`, D2:`docs/enterprise-solutions/monitoring/opentelemetry-events.mdx:410-427`, S2:`sdk/packages/core/src/services/agent-events.ts:122-146` | Medium | Not enabled or exercised in this probe; requires a configured OTel exporter. |

### 3.2 Storage and response format

Cline writes usage into `sessions.metadata_json` and into the session manifest.
A synthetic `sessions.db` row and manifest follow:

```sql
-- Synthetic Cline row, not real data.
INSERT INTO sessions (session_id, source, started_at, status, provider, model,
  cwd, workspace_root, enable_tools, enable_spawn, enable_teams,
  metadata_json, hook_path, updated_at)
VALUES ('example_session', 'cli', '2026-11-28T09:00:00Z', 'completed',
  'example-provider', 'example-model', '/example/cwd', '/example/workspace',
  1, 0, 0,
  '{"totalCost":0.01,"usage":{"inputTokens":1000,"outputTokens":200,"cacheReadTokens":300,"cacheWriteTokens":0,"totalCost":0.01}}',
  '', '2026-11-28T09:05:00Z');
```

```json
{
  "session_id": "example_session",
  "started_at": "2026-11-28T09:00:00Z",
  "ended_at": "2026-11-28T09:05:00Z",
  "status": "completed",
  "provider": "example-provider",
  "model": "example-model",
  "metadata": {
    "totalCost": 0.01,
    "aggregatedAgentsCost": 0.01,
    "usage": {
      "inputTokens": 1000,
      "outputTokens": 200,
      "cacheReadTokens": 300,
      "cacheWriteTokens": 0,
      "totalCost": 0.01
    },
    "aggregateUsage": {
      "inputTokens": 1000,
      "outputTokens": 200,
      "cacheReadTokens": 300,
      "cacheWriteTokens": 0,
      "totalCost": 0.01
    }
  }
}
```

Evidence: S2:`sdk/packages/shared/src/db/sqlite-db.ts:188-217`,
S2:`sdk/packages/core/src/runtime/host/local-runtime-host.ts:2248-2256`;
observed key names. Confidence High. Limitation: the manifest can contain
conversation fields as well; a collector must not copy the whole file.

Individual messages can carry metrics:

```json
{
  "role": "assistant",
  "ts": 1790000005000,
  "modelInfo": { "id": "example-model", "provider": "example-provider" },
  "metrics": {
    "inputTokens": 1000,
    "outputTokens": 200,
    "cacheReadTokens": 300,
    "cacheWriteTokens": 0,
    "cost": 0.01
  }
}
```

Evidence: S2:`sdk/packages/shared/src/llms/messages.ts:155-164`. Confidence High.
Limitation: `metrics` is optional and depends on the provider reporting usage.

The measured machine had 17 session message files; 7 contained per-message
`metrics`. The other 10 had no metrics at that path. Confidence High for the
observation, Medium for generalising it.

### 3.3 Available usage fields

| Field | Where | Meaning | Confidence | Limitation |
| --- | --- | --- | --- | --- |
| `usage.inputTokens` | manifest and `sessions.metadata_json` | Input tokens for the session or agent | High | Full prompt size, including cached tokens according to the SDK convention. Do not add cache fields again without checking the source. |
| `usage.outputTokens` | same | Output tokens for the session or agent | High | Reasoning is handled separately in some paths; not all providers report it. |
| `usage.cacheReadTokens` | same | Input tokens read from cache | High | Provider-dependent. |
| `usage.cacheWriteTokens` | same | Input tokens written to cache | High | Provider-dependent. |
| `usage.totalCost` | same | Session or agent cost | High | Can be zero for free-model paths. |
| `metadata.totalCost` | manifest and `sessions.metadata_json` | Root-agent cost convenience field | High | `aggregatedAgentsCost` can be larger when subagents or teammates spent more. |
| `aggregateUsage.*` | same | Root agent plus subagents/teammates | High | `aggregateUsage` is the field to use for whole-session totals. |
| `metrics.inputTokens`, `metrics.outputTokens`, `metrics.cacheReadTokens`, `metrics.cacheWriteTokens`, `metrics.cost` | message artifact | Per-message usage | High | Optional; missing in older sessions and for some providers. |
| `tokens_used`, `cost_usd` | `schedule_executions` | Per scheduled run usage | High schema, Low runtime | Schema observed; no rows to exercise. |
| `tokens_in`, `tokens_out`, `cached_tokens`, `cost` | OTel `task.tokens` | Per model request, disjoint buckets | Medium | Requires OTel; not exercised. The source also carries cache-write and reasoning counts. |

The subagent behaviour is documented: subagent token use and cost are added to
the session total (D2:`docs/features/subagents.mdx:22`, confidence High).
`cline history --json` exposes `metadata.usage`, `metadata.aggregateUsage`,
`metadata.totalCost` and `metadata.aggregatedAgentsCost`; the probe confirmed
those key names (confidence High). It also exposes prompt and title fields, so
the collector must select fields rather than store the whole row.

### 3.4 Granularity and timestamps

| Level | Timestamp | Granularity | Evidence | Confidence | Limitation |
| --- | --- | --- | --- | --- | --- |
| Session | `started_at`, `ended_at`, `updated_at` | One manifest/SQLite row | S2:`sdk/packages/shared/src/db/sqlite-db.ts:188-217`; observed | High | `updated_at` is a row change time, not a usage time. |
| Message | `ts` | One message record | S2:`sdk/packages/shared/src/llms/messages.ts:163-164`; observed | High | `ts` is optional on the type; a missing value leaves ordering to the file or session times. |
| Request | OTel event timestamp | One model request | D2:`docs/enterprise-solutions/monitoring/opentelemetry-events.mdx:410-427` | Medium | Only when OTel is enabled. |
| Scheduled run | `triggered_at`, `started_at`, `ended_at` | One execution | S2:`sdk/packages/shared/src/db/sqlite-db.ts:253-268` | Medium | Schema only; no rows to probe. |

Timestamps in the manifest and SQLite rows are ISO 8601 strings. Message `ts`
is epoch milliseconds in the observed files. Confidence High for the observed
files, Medium for all Cline writers.

### 3.5 Retention and deletion/compaction behaviour

| Behaviour | Evidence | Confidence | Limitation |
| --- | --- | --- | --- |
| Explicit session deletion removes the SQLite row and can cascade to children | S2:`sdk/packages/core/src/session/services/session-service.ts:217-228` | High | File artifacts are removed by the persistence layer, not by that single SQL statement. |
| Compaction strips per-message metrics and folds their totals into `metadata.usageBefore` on the compaction message | S2:`sdk/packages/core/src/extensions/context/basic-compaction.ts:314-341`, S2:`sdk/packages/core/src/extensions/context/basic-compaction.ts:640-660` | High | After compaction, summing `metrics` from messages undercounts. The manifest aggregate still holds the session total. |
| Repeated compaction accumulates earlier totals on the first message | S2:`sdk/packages/core/src/extensions/context/basic-compaction.ts:640-647` | High | This preserves aggregate usage, not per-message history. |
| Automatic age-based retention | Not verified | Not verified | No automatic session expiry was found in the read paths. |
| Team event retention | S2:`sdk/packages/core/src/services/storage/sqlite-team-store.ts:131-133` | High | The team store keeps newest events, not usage; that retention does not apply to session usage. |

The important failure mode is compaction. A naive per-message sum loses usage
after compaction. The session manifest and `sessions.db` metadata keep the
aggregate, so a collector should read the aggregate first and use messages only
for breakdowns where they still exist.

### 3.6 Reliability and version/platform constraints

| Constraint | Evidence | Confidence | Limitation |
| --- | --- | --- | --- |
| SQLite is the preferred session backend; file storage is a fallback | S2:`sdk/packages/core/src/runtime/host/host.ts:64-83` | High | On a machine where SQLite fails, only manifests and message files exist. |
| Usage metrics are optional and provider-dependent | S2:`sdk/packages/shared/src/llms/messages.ts:155-164`; observed 7 of 17 files | High | A provider that reports nothing yields no tokens or cost even though the session exists. |
| Free-model paths can zero the cost | S2:`apps/cli/src/utils/free-model-cost.ts:91-120` | High | Zero cost can mean free, not missing. |
| `cline history` hides cost for some providers | S2:`apps/cli/src/utils/history-format.ts:90-95` | High | The JSON still carries the metadata; the display rule is not a data rule. |
| Session database schema is created at runtime | S2:`sdk/packages/shared/src/db/sqlite-db.ts:351-359` | High | A very old database may undergo legacy migrations before use. |
| Version floor | CLI 3.0.75 observed; earlier 3.0.x may differ | Medium | This note does not test other versions. |
| Platform paths | Linux probe only | Medium | macOS and Windows roots differ; not probed here. |
| Cline cloud or hub usage | Not verified | Not verified | The local hub databases observed have no token columns, but a remote account view was not accessed. |

### 3.7 Retroactive versus new-session capture

Usage is accumulated after each turn and written into the manifest metadata
(S2:`sdk/packages/core/src/runtime/host/local-runtime-host.ts:2248-2256`,
confidence High). On resume, Cline can seed usage from the messages' metrics
(S2:`sdk/packages/core/src/runtime/host/local-runtime-host.ts:578-590`). This
means some existing sessions can be reconstructed from message artifacts.

The reconstruction is partial:

- Only sessions whose message files still have `metrics` can be rebuilt that way.
- Compaction removes those per-message metrics but preserves the aggregate in
  the compaction metadata and the manifest.
- The manifest and `sessions.db` metadata are the more reliable retroactive
  source where they exist.

Confidence High for the code paths; Medium for coverage across an arbitrary
machine, because 10 of 17 observed message files had no metrics.

### 3.8 Evidence and confidence

High-confidence claims are the path resolution, the SQLite and manifest
metadata usage shape, per-message metrics, compaction behaviour, explicit
deletion, the `cline history --json` key names, and the subagent aggregation.
Medium-confidence claims are OpenTelemetry and schedule-execution runtime
behaviour, because neither was exercised. The main unverified area is automatic
retention and any remote Cline account usage.

## 4. Ollama Cloud and local Ollama

### 4.1 Data sources and locations

| Source | Location | Evidence | Confidence | Limitation |
| --- | --- | --- | --- | --- |
| Ollama Cloud usage API | `GET https://ollama.com/api/usage` with `range` (`24h`, `7d`, `30d`) and `scope` (`self`, `team`) | D3:`docs/api/cloud-usage.mdx:9-114`, D3:`docs/openapi.yaml:2112-2179` | High for the interface, Medium for runtime | Not called; needs an account key and would read private account data. |
| Ollama Cloud balance API | `GET https://ollama.com/api/balance` | D3:`docs/api/balance.mdx:9-36`, D3:`docs/openapi.yaml:2180-2196` | High for the interface, Medium for runtime | Not called for the same reason. |
| Ollama Cloud web page | `https://ollama.com/settings/usage` | D3:`docs/cloud.mdx:80-82` | Medium | Behind account authentication; not accessed. |
| Local server proxy | `GET http://127.0.0.1:11434/api/usage` and `/api/balance` | S3:`server/routes.go:2375-2377`, S3:`server/routes.go:2649-2661` | High | The local server proxies the signed-in account and strips caller credentials. It is not a local usage store. |
| Local inference responses | `/api/generate`, `/api/chat`, `/api/embed` and compatible endpoints | D3:`docs/api/usage.mdx:5-38`; S3:`server/routes.go:769-773`, S3:`server/routes.go:3315-3320` | High | Metrics are per response and are not retained by the local server in any store observed here. |
| Local files | `~/.ollama/config.json`, `models/`, `cache/`, `backup/` | Observed inventory | High | `config.json` had only `integrations` and `onboarding_version` keys. No usage history file was found. |
| Readline history | `~/.ollama/history` when present | S3:`readline/history.go:46-50` | Medium | This stores prompts for line recall, not usage. It was absent in the probe and must not be read as usage. |
| App state database | Platform app-data `db.sqlite` | S3:`internal/onboarding/app_state.go:28-53` | Medium | Onboarding/app state, not observed here, not a usage source. |

### 4.2 Storage and response format

Ollama Cloud returns JSON. The following synthetic response follows the
documented shape:

```json
{
  "range": "24h",
  "scope": "self",
  "granularity": "hour",
  "from": "2026-11-27T00:00:00Z",
  "until": "2026-11-28T00:30:00Z",
  "totals": {
    "request_count": 12,
    "usage_usd": 0.0142,
    "input_tokens": 90000,
    "cached_input_tokens": 30000,
    "output_tokens": 12000
  },
  "buckets": [
    {
      "from": "2026-11-28T00:00:00Z",
      "until": "2026-11-28T01:00:00Z",
      "partial": true,
      "request_count": 3,
      "usage_usd": 0.0031,
      "input_tokens": 18000,
      "cached_input_tokens": 6000,
      "output_tokens": 2400
    }
  ]
}
```

Evidence: D3:`docs/api/cloud-usage.mdx:18-63`,
D3:`docs/openapi.yaml:1018-1074`. Confidence High for the documented shape,
Medium for live behaviour. Limitation: values are synthetic; the documented
example omits empty buckets.

The local server does not add its own usage store. It exposes response metrics
such as `prompt_eval_count`, `prompt_eval_cached_count`, `eval_count` and the
duration fields (D3:`docs/api/usage.mdx:5-38`, confidence High). These are
present in the response body and in the final streaming chunk.

### 4.3 Available usage fields

| Field | Where | Meaning | Confidence | Limitation |
| --- | --- | --- | --- | --- |
| `request_count` | Cloud totals and buckets | Recorded requests | High | Required field. |
| `usage_usd` | Cloud totals and buckets | Value of requests, including plan-covered and purchased-credit usage | High | Omitted for legacy plans when a bucket includes legacy requests. |
| `input_tokens` | Cloud totals and buckets | Input tokens, including cached input | High | Omitted for legacy plans. |
| `cached_input_tokens` | Cloud totals and buckets | Cached input tokens, already included in `input_tokens` | High | Do not add this to `input_tokens` again. |
| `output_tokens` | Cloud totals and buckets | Output tokens | High | Omitted for legacy plans. |
| `range`, `scope`, `granularity`, `from`, `until`, `partial` | Cloud response | Window metadata | High | Only three ranges and two scopes exist. |
| `prompt_eval_count` | Local inference response | Input tokens | High | Per response; not retained locally. |
| `prompt_eval_cached_count` | Local inference response | Cached input tokens | High | Per response; not retained locally. |
| `eval_count` | Local inference response | Output tokens | High | Per response; not retained locally. |
| `total_duration`, `load_duration`, `prompt_eval_duration`, `eval_duration` | Local inference response | Timings in nanoseconds | High | Performance metrics, not cost. |
| `included`, `purchased`, optional `session`, `weekly` | Balance API | Remaining credits and reset windows | High | Balance, not usage history. |

Evidence: D3:`docs/openapi.yaml:1018-1074`,
D3:`docs/api/usage.mdx:5-38`, D3:`docs/api/balance.mdx:18-60`. Confidence High
for the documented fields.

### 4.4 Granularity and timestamps

| Source | Granularity | Timestamps | Evidence | Confidence | Limitation |
| --- | --- | --- | --- | --- | --- |
| Cloud `/api/usage` | Hourly for `24h`; daily for `7d` and `30d` | UTC `from` inclusive, `until` exclusive; final bucket `partial: true` | D3:`docs/api/cloud-usage.mdx:73-93` | High | Only 25, 8 or 31 buckets. No custom range. |
| Cloud `/api/balance` | Current plan period | Plan period `from` and `until`, plus reset times on legacy plans | D3:`docs/api/balance.mdx:38-60` | High | Current balance only, not history. |
| Local inference response | Per request | Response `created_at`; timings are durations | D3:`docs/api/usage.mdx:17-38` | High | Not persisted, so no historical granularity. |

The cloud endpoint's `24h` range starts at the beginning of a UTC hour and
returns 24 complete hours plus the current partial hour. The `7d` and `30d`
ranges start at 00:00 UTC seven or thirty days ago and return complete days plus
today so far. Confidence High.

### 4.5 Retention and deletion/compaction behaviour

| Behaviour | Evidence | Confidence | Limitation |
| --- | --- | --- | --- |
| Cloud keeps enough history for the three documented ranges | D3:`docs/api/cloud-usage.mdx:73-93` | High | The API exposes `24h`, `7d` and `30d`; longer retention is not documented. |
| New cloud usage can lag | D3:`docs/api/cloud-usage.mdx:67` | High | A collector polling once a minute should expect late arrival. |
| Cloud reports zero buckets for hours or days with no requests | D3:`docs/api/cloud-usage.mdx:83` | High | Zero is a real value, not a missing value. |
| Legacy plans may omit token and cost fields | D3:`docs/api/cloud-usage.mdx:95-99` | High | `request_count` remains. |
| Cloud usage deletion or compaction policy | Not verified | Not verified | No public retention or deletion policy was found. |
| Local server usage history | Not verified | Not verified | No history store was found under `~/.ollama`; the source exposes metrics in responses only. |
| Local readline history cleanup | S3:`readline/history.go:92-103` | Medium | This is prompt history compaction, not usage history. |

### 4.6 Reliability and version/platform constraints

| Constraint | Evidence | Confidence | Limitation |
| --- | --- | --- | --- |
| Cloud requires a bearer API key for direct access | D3:`docs/api/authentication.mdx:9-32` | High | The local server can proxy the signed-in account instead. |
| Team scope requires a team admin | D3:`docs/openapi.yaml:2130-2136` | High | A non-admin team request should fail. |
| Rate limit is 10 requests per minute per user, shared across keys and devices | D3:`docs/api/cloud-usage.mdx:101-103` | High | Poll no faster than once a minute. |
| Error statuses include 400, 401, 403, 429 and 503 | D3:`docs/openapi.yaml:2144-2179` | High | A 429 carries `Retry-After`. |
| The local proxy uses the server's signed-in account and removes caller authorization | S3:`server/routes.go:2649-2661` | High | The caller cannot choose a different account through this path. |
| Local metrics depend on the engine and endpoint | D3:`docs/api/usage.mdx:5-38` | High | Not every endpoint returns every field; embeddings and generation differ. |
| Cloud breakdowns by model, key or team member | D3:`docs/api/cloud-usage.mdx:116-118` | High | Documented as coming soon, not available now. |
| Platform paths and desktop app state | Linux probe only | Low | macOS and Windows app-data paths were not probed. |

### 4.7 Retroactive versus new-session capture

Cloud usage is retroactive within the documented window: a collector can read
the last 24 hours, 7 days or 30 days on first run. It cannot read older history
through this API. Confidence High for the window, Medium for what happens at
the edge of the window.

Local Ollama inference metrics are not retroactive. They exist in the response
for a request; if nothing captured that response, the numbers are not available
from a local store in this probe. The local `/api/usage` proxy is not a local
database, so it returns cloud history for the signed-in account rather than
reconstructing local requests. Confidence High for the proxy behaviour, Medium
for local persistence because absence was not proven.

### 4.8 Evidence and confidence

High-confidence claims are the cloud endpoint shape, fields, ranges, UTC
bucketing, partial final bucket, rate limit, error statuses, legacy-plan
behaviour, the local response metric fields, and the local proxy's account
handling. Medium-confidence claims are live cloud responses and account pages,
because they were not called. The main unverified area is whether any Ollama
build persists local usage outside the response path.

## 5. Capture mechanism comparison

| Mechanism | Agents covered | Fields available | Granularity | Retention | Accuracy | Privacy cost | Retroactive? | Main failure modes |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| opencode SQLite read | opencode | Cost, input, output, reasoning, cache read/write, provider/model, tool counts | Session, assistant message, step | Explicit deletion removes; archiving hides; no automatic retention verified | Provider-reported or stored cost; historical values | High: the database also holds prompts, responses and account rows; query only usage columns and JSON paths | Yes, within surviving messages and after the usage migration | Wrong channel database, WAL/lock, missing migration, huge database, schema drift |
| `opencode stats` | opencode | Session cost/token totals, model and tool breakdowns | Whole sessions, filtered by `time_updated` | Same as database | Same as database | Medium: reads the same database but prints only aggregates | Yes, but only printed output | No JSON, whole-session windowing, slow on large stores, text parsing |
| Cline manifest and `sessions.db` | Cline CLI | Session and aggregate usage, total cost, root/aggregate agent cost | Session/turn | Explicit deletion; compaction preserves aggregate; no automatic retention verified | Provider-reported; optional and provider-dependent | High: manifests and messages hold conversation content; project only usage fields | Yes where manifests or metadata exist | SQLite fallback to files, missing metrics, old sessions, compaction losing message detail |
| `cline history --json` | Cline CLI | `metadata.usage`, `metadata.aggregateUsage`, `metadata.totalCost`, `metadata.aggregatedAgentsCost`, provider/model | Session | Same as Cline store | Same as Cline store | High: rows also contain prompt and title; select fields only | Yes where history rows exist | Human/JSON output includes private text; cost display can be hidden for some providers |
| Cline OpenTelemetry `task.tokens` | Cline with OTel enabled | `tokens_in`, `tokens_out`, `cached_tokens`, `cost`, model, provider, plus cache-write and reasoning counts in source | Per model request | Depends on the operator's OTel backend | Provider-reported, with disjoint cache buckets | Medium: events carry task ids and model metadata, not prompt text | Only if the backend already retained events | OTel not enabled, exporter loss, backend retention, attribute naming changes |
| Ollama local response metrics | Local Ollama | Input, cached input, output tokens, durations | Per request | None observed locally | Engine-reported counts; no cost | Low for counts, but the response also contains prompt and output; capture only metric fields | No | Not persisted, streaming final chunk needed, endpoint differences |
| Ollama Cloud `/api/usage` | Ollama Cloud account | Request count, USD, input, cached input, output | Hour or day buckets over 24h/7d/30d | 24h/7d/30d exposed | Account-side authoritative usage | Medium: needs an account key; reads account or team aggregates | Yes, up to 30 days | Auth, rate limit, lag, legacy plans omit tokens/cost, aggregates only |
| Ollama Cloud `/api/balance` | Ollama Cloud account | Included and purchased balance, reset windows | Current period | Current state only | Account-side authoritative balance | Medium: needs an account key | No | Auth, rate limit, balance is not usage history |

For agent-local collection, opencode and Cline both expose a session aggregate
plus finer per-message detail. The aggregate is the safer primary value because
compaction or pruning can remove message detail. For cloud inference, Ollama
Cloud is the only source with account-side history, but it is aggregate-only and
limited to 30 days. Local Ollama responses need a capture at request time.

## 6. Unknowns and open questions

1. **Cline remote or cloud usage.** Is there an account-level usage endpoint or
   dashboard for Cline cloud sessions that a local collector could read? Not
   verified. It needs an authenticated account and is outside this probe.
2. **Cline automatic retention.** Does any CLI, desktop or hub process delete
   old sessions on a schedule? No such job was found in the CLI source, but
   absence was not proven.
3. **Cline per-message coverage.** Why did only 7 of 17 observed message files
   have `metrics`? Is it provider-dependent, version-dependent, or specific to
   certain session types? A wider sample is needed.
4. **opencode compaction and history.** Does any opencode compaction path ever
   remove whole messages, or only tool output? The read path prunes tool output;
   whole-message removal was not established.
5. **opencode channel databases.** Which channel names occur in the field, and
   do any installs still use `opencode-<channel>.db` rather than `opencode.db`?
   A collector needs the same resolution rules as the agent.
6. **opencode `stats` machine output.** The command has no JSON flag in 1.19.6.
   Will a stable machine-readable interface arrive, or must a collector read
   SQLite directly?
7. **Ollama Cloud live response.** The documented shape is clear, but no live
   call was made. Fields, lag and error behaviour should be confirmed against a
   test account before a collector depends on them.
8. **Ollama Cloud coverage.** Does `/api/usage` count cloud inference only, or
   also web search and web fetch? The OpenAPI summary says cloud inference, web
   search and web fetch; the per-model breakdown is not available yet.
9. **Ollama local persistence.** Does any desktop or server build keep a local
   usage history outside the response path? The CLI probe found none, but the
   desktop app and other platforms were not inspected.
10. **Cross-platform paths.** All probes were on Linux. macOS and Windows roots
    for opencode, Cline and Ollama need their own checks.
11. **Cost semantics.** opencode and Cline store a cost that can be reported by
    the provider or calculated locally. Ollama Cloud reports account-side USD.
    A collector that combines them needs to say which costs are authoritative.
12. **Privacy projection.** Reading a session store can expose prompts and
    responses. Any later collector needs a narrow projection that touches only
    usage columns and usage JSON paths, and this note recommends that as a
    design constraint rather than a schema.

## 7. Source register

Repository references are pinned to the commits below. Line ranges were read at
those commits on 28 November 2026.

| ID | Reference |
| --- | --- |
| S1 | opencode, tag `v1.19.6`, commit `f4e363c8295fa90a03dddc451882fffe8fbce357`: `https://github.com/sst/opencode/tree/f4e363c8295fa90a03dddc451882fffe8fbce357` |
| S2 | Cline, tag `cli-v3.0.75`, commit `06f0ec711ea417430d552b98e7911fdac6f495a1`: `https://github.com/cline/cline/tree/06f0ec711ea417430d552b98e7911fdac6f495a1` |
| S3 | Ollama, tag `v0.40.4`, commit `45e6011815c74acde6a346512856b69dd79dd22b`: `https://github.com/ollama/ollama/tree/45e6011815c74acde6a346512856b69dd79dd22b` |

| ID | Documentation reference |
| --- | --- |
| D1 | opencode CLI docs at S1: `https://github.com/sst/opencode/blob/f4e363c8295fa90a03dddc451882fffe8fbce357/packages/web/src/content/docs/cli.mdx`, lines 447-468 |
| D2 | Cline docs at S2: `https://github.com/cline/cline/tree/06f0ec711ea417430d552b98e7911fdac6f495a1/docs`; subagents at `docs/features/subagents.mdx:22`; OpenTelemetry events at `docs/enterprise-solutions/monitoring/opentelemetry-events.mdx:126-129` and `:410-427` |
| D3 | Ollama docs at S3: `https://github.com/ollama/ollama/tree/45e6011815c74acde6a346512856b69dd79dd22b/docs`; usage at `docs/api/usage.mdx:5-38`; cloud usage at `docs/api/cloud-usage.mdx:9-118`; balance at `docs/api/balance.mdx:9-60`; authentication at `docs/api/authentication.mdx:9-32`; cloud overview at `docs/cloud.mdx:80-82`; OpenAPI at `docs/openapi.yaml:1018-1074` and `:2112-2196` |

Source paths read:

- opencode: `packages/core/src/global.ts`, `packages/core/src/database/database.ts`,
  `packages/core/src/database/migration/20260510033149_session_usage.ts`,
  `packages/core/src/session/sql.ts`, `packages/core/src/database/schema.sql.ts`, `packages/core/src/session/info.ts`,
  `packages/core/src/session/projector.ts`, `packages/opencode/src/session/compaction.ts`,
  `packages/opencode/src/session/session.ts`,
  `packages/opencode/src/cli/cmd/stats.ts`,
  `packages/schema/src/v1/session.ts`,
  `packages/web/src/content/docs/cli.mdx`.
- Cline: `sdk/packages/shared/src/storage/paths.ts`,
  `sdk/packages/shared/src/db/sqlite-db.ts`,
  `sdk/packages/shared/src/llms/messages.ts`,
  `sdk/packages/core/src/runtime/host/host.ts`,
  `sdk/packages/core/src/runtime/host/local-runtime-host.ts`,
  `sdk/packages/core/src/services/storage/sqlite-session-store.ts`,
  `sdk/packages/core/src/services/storage/sqlite-team-store.ts`,
  `sdk/packages/core/src/services/session-artifacts.ts`,
  `sdk/packages/core/src/session/services/session-service.ts`,
  `sdk/packages/core/src/services/agent-events.ts`,
  `sdk/packages/core/src/extensions/context/basic-compaction.ts`,
  `apps/cli/src/commands/history.ts`, `apps/cli/src/utils/history-format.ts`,
  `apps/cli/src/utils/free-model-cost.ts`, `docs/features/subagents.mdx`,
  `docs/enterprise-solutions/monitoring/opentelemetry-events.mdx`.
- Ollama: `server/routes.go`, `docs/api/usage.mdx`, `docs/api/cloud-usage.mdx`,
  `docs/api/balance.mdx`, `docs/api/authentication.mdx`, `docs/cloud.mdx`,
  `docs/openapi.yaml`, `readline/history.go`, `internal/onboarding/app_state.go`.

The source register is deliberately short. Where a claim repeats a source, the
inline reference gives the ID and path rather than repeating the full URL.
