## CLINE-USAGE-1: Cline usage from on-disk task history (28 November 2026)

Adds a **Cline usage** page under **More → Usage**. It reads this controller
machine's own Cline history and shows input, output, cache-write and cache-read
tokens, totalled per UTC day and per model, with the folders read and a count of
records skipped. Cost is deliberately not shown: reet has no reliable model
pricing to check Cline's stored cost against.

What changed.

- New `internal/clineusage` package. `Discover` reads the extension task folders
  for VS Code, Cursor and VSCodium (`~/.config` on Linux, Application Support on
  macOS, under `saoudrizwan.claude-dev/tasks`), plus `CLINE_DIR/data` (or
  `~/.cline/data`). `CLINE_DATA_DIR` replaces all defaults. Duplicate roots are
  deduped by real path. Missing or unreadable roots are ignored.
- Extension parsing reads `ui_messages.json`. Only completed `api_req_started`
  entries with input and output counters count. `partial` requests,
  `subagent_usage`, `deleted_api_reqs`, malformed `text` and missing counters
  are skipped (one each in `Skipped`). A request's model comes from its
  `modelInfo`; otherwise a single `task_metadata.json` model labels it; no
  recorded model, or several, groups it under `Unknown model` so its tokens
  still count. A malformed or empty file beside a healthy task still leaves the
  task counted.
- CLI parsing reads `<data root>/sessions/<id>/<id>.json` and its
  `.messages.json`. `metadata.aggregateUsage` is the whole-session total. When
  the per-message metrics add up to it, the session keeps per-request days and
  models; when they disagree (compaction), the manifest wins and the session is
  counted on its `started_at` UTC day. Manifest-only or truncated sessions are
  counted from the manifest.
- Tokens are normalised to disjoint `input`, `output`, `cacheWrite`, `cacheRead`
  buckets; `total` is input plus output, matching the Usage page. Days are UTC.
- `GET /api/v2/usage/cline` answers with `directories`, `tasks`, `skipped`,
  `from`, `to`, `totals`, `days` and `models`. The route uses the Usage page's
  account browser check (writer only; viewers, account-less requests and
  cross-site reads are refused). Registered in one line in `internal/api/api.go`.
  It sits under `/api/v2` because `WithHostedPages` sends `/usage/cline` (an SPA
  page) to the SPA.
- Web: `web/src/lib/ClineUsagePage.svelte` fetches through `terminalRequest`;
  `web/src/lib/clineUsage.ts` holds the wording. `/usage/cline` is added to the
  SPA route table, one nav entry under Usage, one page title and one render
  branch in `App.svelte`.

Checked: `go test ./internal/clineusage`, the API tests (writer 200 with expected
totals, viewer/account-less/cross-site refused), `go test ./internal/webroute`,
the web unit test for the range, totals, model label, empty and skipped
sentences, the `navigation` and `supporting-nav` browser suites with the new
More entry, and the real history at `CLINE_DATA_DIR=$HOME/.cline/data`. The real
run counted 7 sessions with no skips; its CLI totals and the compaction cases
(three sessions whose message sums exceed the manifest) matched a by-hand sum of
the manifest `aggregateUsage` values.

Not checked: a real VS Code/Cursor/VSCodium extension folder (none was present on
the development machine; extension fixtures are synthetic), Windows paths, and
Cline's cost figures (not read).
