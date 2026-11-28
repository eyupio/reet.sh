## OPENCODE-USAGE-1: show opencode's local usage on the Usage page (28 November 2026)

Adds a read of opencode's own local store on the controller, shown as a block on the existing **Usage** page. It
sums every assistant message per UTC day and per provider/model: input, output, reasoning, cache read, cache write
and the cost opencode stored. It states the directory it read, the range the messages cover and an empty state when
the store has nothing. A later source (Cline, Ollama Cloud) can add its own parser and view beside it; the shared
edit here is one import and one component in `UsagePage.svelte`, plus one route line in `api.go`.

Why. The Usage page counts only what reet's own chats reported. opencode also keeps usage for sessions run outside
reet, and its store already holds a per-message cost and token breakdown.

What was built.

- `internal/opencodeusage` finds the store under `OPENCODE_DATA_DIR`, `XDG_DATA_HOME/opencode` or
  `~/.local/share/opencode`, and honours an absolute or relative `OPENCODE_DB`. If `opencode.db` is absent it uses the
  newest `*.db` in the directory, for channel-named stores. It opens SQLite read-only with a busy timeout and uses
  `immutable` only when the WAL sidecars are absent. A missing directory or store is an empty summary; a corrupt
  store is an error.
- It reads only the `message` table's `id`, `time_created` and `data` for rows that are assistant messages or whose
  JSON is invalid. A message counts once by id; invalid JSON, missing time and negative values are skipped or
  clamped; an empty model is named `unknown`. Days are UTC.
- `GET /api/v2/usage/opencode` returns the summary as `{directory, from, to, days, models, tokens, cost, messages,
  skipped}` behind the same account, same-origin and Sessions access the Usage read uses.
- `web/src/lib/OpencodeUsage.svelte` renders the block, with `opencodeUsage.ts` holding the pure wording and number
  helpers.

On-disk format relied on.

- `~/.local/share/opencode/opencode.db` (or `OPENCODE_DB`), SQLite with `-wal` and `-shm` sidecars.
- `message.data` JSON: `role`, `providerID`, `modelID`, `cost`, `tokens.{input,output,reasoning,cache.{read,write}}`
  and `time.created` in epoch milliseconds. The rolled-up `session` columns are not used, because per-model figures
  need the messages; a sample session's columns matched its message sums when checked.
- The research note says the store filename can change by install channel, hence the newest-`*.db` fallback. The
  measured machine used `opencode.db`.

What was checked.

- `go test ./internal/opencodeusage`: fixture stores cover two models over two days, a user row, an empty assistant
  row, a malformed JSON row, a duplicate message id, an unknown model, negative values, a missing directory, the
  discovery overrides and a corrupt store.
- `REET_OPENCODE_DATA_DIR=/root/.local/share/opencode go test ./internal/opencodeusage -run TestRealOpencodeUsageIfSet -v`:
  read the real 35 GB store in about 5 seconds. An independent read-only SQL/Python query returned the same shape and
  a total within the few messages the live opencode session added between the two reads; per-session column totals
  matched their message sums.
- `go test ./internal/api -run 'TestOpencodeUsageReadsTheControllerStore|TestUsage'`, `go build ./...`, `go vet` on
  the touched packages.
- `npm ci`, the new `opencodeUsage.test.mjs`, `npm run check` (136 test files and svelte-check), `npm run build`.

What was not checked.

- macOS and Windows data roots were not probed; the default follows the Linux path in the research note.
- No store with a channel-named database was available to read; the fallback is covered by code only.
- The page was not opened in a browser, so its layout at 390 px and in dark mode is unchecked.
- Cline and Ollama Cloud are out of scope and untouched.
