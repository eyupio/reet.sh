## OLLAMA-CLOUD-USAGE-REVIEW-1: review of the Ollama Cloud usage card (28 November 2026)

Review of commit `135d8633` ("Show Ollama Cloud usage on the Usage page"). The adapter, handler, card and their tests
hold up: the documented endpoint and response shape are the ones the research note records at High confidence, the key
stays in the adapter, and absent figures are never turned into zeros. One deployment gap was found and fixed.

What changed.

- `internal/lifecycle/config.go`: `OLLAMA_API_KEY` joins `serverEnv`, so `reet install` saves it and a service started
  from that state receives it. Without this, only a key exported straight into the server process worked; a service
  install showed "not configured" even when the operator had set the key at install time.
- `internal/backup/checklist.go`: the moved-controller checklist now names `OLLAMA_API_KEY`, and its sentence mentions
  the Ollama Cloud token.
- `internal/backup/restore_public_url_test.go`: the derived-checklist pattern also matches `OLLAMA_API_KEY`, so the
  "every setting the server reads at start is in the checklist" test covers it. The `serverEnv` list already feeds the
  same test.
- `docker-compose.yml`, `.env.example`, `README.md`: one-line registrations so the supplied Compose deployment passes
  `OLLAMA_API_KEY` to the container and the setting is documented next to `SKILLS_SH_TOKEN`.
- `internal/lifecycle/cli.go`: the install message now names the Ollama Cloud key among the settings saved privately.

Why. The adapter reads `OLLAMA_API_KEY` in `serve`, but the deployment paths that exist for that setting did not know
about it. The code-stage handoff did not list these files. This is the smallest registration in each shared file; no
route, page or package structure changed.

What was checked. `go test ./internal/backup` passed, including `TestTheChecklistNamesEverySettingTheServerReads`.
`go test ./internal/ollamacloud` and `go test ./internal/api -run TestOllamaUsage` passed again after the edits.
`node src/lib/ollamaCloudUsage.test.mjs` passed 7 of 7. `gofmt -l` is clean on the edited Go files.

What was not checked. `go test ./internal/lifecycle` fails at `TestDoctorIsReadOnlyAndRedactsCredentials` ("token not
sent"); the same test fails at the code-stage commit with these edits stashed, so the failure predates this review and
is not caused by it. No live Ollama Cloud call was made. The full `internal/api` package and the web build/typecheck
were not re-run here; they were reported clean in the code stage and this review only touched docs and env wiring.

Decisions still needed (not fixed).

- **Who may see the figures.** Every non-viewer account currently reads the instance account's Ollama Cloud request,
  spend and token totals, because the route uses the same guard as the Usage page. The card exposes instance-wide
  billing data to members. Making it admin-only is a product decision, and the code-stage handoff already records the
  current access as an accepted risk.
- **Live behaviour.** The documented interface is High confidence but no request has been made against a real account;
  runtime is Medium. Confirm the response, lag and error behaviour against a test account before relying on it. The
  client also treats a missing `scope` in the response as `unavailable`, which is conservative and may hide valid data
  if the live response omits that field.
- **Rate limits.** Successful reads are cached for 60 s, but failures (including 429) are not, so rapid refreshes
  during a rate-limit window keep calling the provider. A short failure backoff would respect the documented 10
  requests/minute limit more strictly; the current choice to retry immediately is deliberate and left to the owner.
- **Plan balance.** `/api/balance` is not mapped, so the card shows consumption, not the remaining plan balance.
