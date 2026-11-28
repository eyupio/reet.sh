## OLLAMA-CLOUD-USAGE-1: the Usage page reads Ollama Cloud's account totals (28 November 2026)

Adds a server-side Ollama Cloud adapter and a Usage-page card. The card shows the instance account's own request,
spend and token totals for the period's provider range. It is read independently of the local Usage answer, so a
failure there never hides it.

What changed.

- `internal/ollamacloud/client.go`: reads `GET https://ollama.com/api/usage` with `range` (`24h`, `7d`, `30d`) and
  `scope=self`, a bearer `OLLAMA_API_KEY`, `User-Agent: reet.sh`, no redirects, a 10 s timeout and a 1 MiB body cap.
  It maps `request_count` (required) and the optional `usage_usd`, `input_tokens`, `cached_input_tokens` (already
  included in input) and `output_tokens`. `cached_input_tokens` is never added to input again.
- Successful reads are cached per range for 60 s and keep their original `checkedAt`. Failures are not cached.
  Missing or blank key, 401/403, 429 (with `Retry-After` only when it is a positive integer), 400/5xx/3xx, timeout,
  network, malformed JSON, wrong field types, a missing `totals`/`request_count`, an unknown range, non-self scope or
  an oversized body are explicit states, never invented figures. Optional fields stay absent; reported zeros stay 0.
- `internal/api/ollama_usage.go`: `GET /api/v2/ollama/usage`, guarded by `terminalAccess(sameOriginRead(...), true)`,
  the same access as the Usage page. It always answers 200 for provider outcomes, with `state`, `range`, `checkedAt`
  and a sentence, plus `from`/`until`/`totals` only for `ok` and `retryAfter` only for a positive rate-limit delay.
- `cmd/reet/main.go` reads `OLLAMA_API_KEY` once and passes `ollamacloud.New` through `api.WithOllamaCloud`. The
  handler never reads the environment and never receives the key; the key stays in an unexported client field and is
  never logged, returned or put in a URL or an error sentence.
- `web/src/lib/ollamaCloudUsage.ts` is the pure range/read/word layer and `OllamaCloudUsage.svelte` the card. It loads
  on mount and on period change, aborts the previous request, sends a reet 401 to `onsignedout`, and turns anything
  malformed into a local `unavailable`. No polling.
- `web/src/lib/UsagePage.svelte`: one import and one component line after the page totals and failure notice, before
  the agents block.

What was checked.

- `go test ./internal/ollamacloud` covers the documented shape, missing optional fields, reported zeros, blank key with
  no request, 401/403/429/400/503, malformed JSON, missing or wrong-typed fields, unknown range, non-self scope, an
  oversized body, caching successes but not failures, per-range caching, no redirects and no key in the result or log.
- `go test ./internal/api -run 'TestOllamaUsage|TestUsage'` covers the route mapping, every state sentence, range
  defaulting, no-key without a request, and owner/viewer/anonymous access.
- `npm test`, `npx svelte-check`, `npm run build`, `go vet ./...` and `gofmt -l` pass.

What was not checked.

- The live Ollama Cloud API was not called: it needs an account key and would read private account usage. The
  documented interface is High confidence, live runtime Medium.
- `/api/balance` is not mapped, so the card shows consumption, not plan balance. No feature flag.
- No browser suite was run. Admin-only access is a later decision; every non-viewer currently sees the instance
  account aggregate, an accepted risk.
