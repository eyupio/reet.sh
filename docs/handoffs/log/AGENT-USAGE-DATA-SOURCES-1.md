## AGENT-USAGE-DATA-SOURCES-1: record where opencode, Cline and Ollama keep usage data (28 November 2026)

Adds `docs/research/agent-usage-data-sources.md`, a research note for a later
stage that will surface missing agent usage stats. It covers data sources,
formats, fields, granularity, retention and reliability for opencode 1.19.6,
Cline CLI 3.0.75 and Ollama 0.40.4, including Ollama Cloud. It records evidence
and confidence per claim and keeps every source pinned to an immutable tag or
commit.

Why. The design stage asked for the art of the possible beyond each agent's own
command line before any collector or stats design is chosen. The note also
records the gaps that need their own parts: prior-art on other projects, a
schema, collectors, UX and navigation. It adds no changelog fragment because it
is internal research, not a change a person running reet would notice.

What was checked.

- `opencode --version` 1.19.6, `cline --version` 3.0.75, `ollama --version`
  0.40.4, and the local Ollama `/api/version`, all on Ubuntu 24.04.5 x86-64.
- opencode: read-only SQLite schema at `~/.local/share/opencode/opencode.db`,
  key names in message and part JSON, and `opencode stats --days 1 --tools 0`.
  Confirmed session cost/token columns, per-message and `step-finish` token
  shapes, the backfill migration, explicit deletion, archive and tool-output
  pruning.
- Cline: read-only schema at `~/.cline/data/db/sessions.db`, key paths from
  manifests and message files, and `cline history --json` reduced to key names
  only. Confirmed usage and aggregate usage fields, per-message metrics
  (present in 7 of 17 files), compaction preserving aggregate usage, explicit
  deletion, and OTel `task.tokens` documentation.
- Ollama: local inventory and source at `v0.40.4`. Confirmed local response
  token fields and the local proxy to cloud `/api/usage` and `/api/balance`;
  confirmed cloud fields, ranges and limits from the pinned OpenAPI and docs.
  No usage history file was found under `~/.ollama`.
- `git diff --check` and the docs checks below.

What was not checked.

- The Ollama Cloud API was not called: it needs an account key and would read
  private account usage. Its documented shape is Medium confidence, not High.
- No agent session was started, no prompt was sent and no billable request was
  made. Real prompts, responses, account ids, credentials and token values were
  not read; JSON was reduced to key names and schema.
- `sqlite3` is absent here, so Python 3's read-only `sqlite3` module was used.
- Cline OpenTelemetry and `schedule_executions` were not exercised at runtime;
  they are documented and schema-checked only.
- No macOS or Windows path was probed, and no Cline cloud or account-level
  usage endpoint was accessed.
- `mkdocs build --strict` and `scripts/check-docs.py` were run; the browser docs
  check was not run because it needs Playwright and Chromium.
