# For agents (and people in a hurry)

Only what the code does not show. How to build, test and open a pull request is in [CONTRIBUTING.md](CONTRIBUTING.md).

## Every change leaves two small files, not edits to shared ones

- A handoff entry: `docs/handoffs/log/<ID>.md` (see [handoff.md](handoff.md)).
- A changelog fragment for anything a person running reet would notice: `changelog.d/<name>.md` (see
  [changelog.d/README.md](changelog.d/README.md)). Do not edit `CHANGELOG.md` or `handoff.md` in a pull request. The `notes` check fails a pull request that adds no handoff entry, and notes (without failing) a change to `web/src`, `internal/api` or `cmd` that adds no fragment.

## House style

- British spelling, plain words, no em dashes in UI copy. Commit subjects are an imperative sentence with no prefix.
- UI takes its colours from the design tokens in `web/src/app.css` (a literal colour fails `web/src/lib/theme.test.mjs`); there are no spacing or size tokens, so sizes are written in px as the surrounding CSS does. It uses the product's own marks (✓ ! ✕ · …), and 44 px touch targets
  on coarse pointers. Check light and dark, 390 px and desktop.
- Do not name other products reet was compared with in a commit, pull request, comment, code or doc. A published
  comparison page (`docs/compare-*.md`) and the lines that list or link to it may name them.

## Traps

- **Worktrees have no `web/node_modules`.** `npm ci` in `web/` first, or link an existing one. Several Go tests
  transpile the web client's TypeScript and need it too.
- **Tests that transpile `web/src/lib/api.ts` or `web/src/lib/terminal/api.ts` allow one import only (`./inflight`).**
  A new import there fails those tests; put the helper in the file instead.
- **Every `REET_*` setting the server reads must be in the backup checklist** (`internal/backup/checklist.go`), in
  `serverEnv` in `internal/lifecycle/config.go` and under `environment` in `docker-compose.yml` (and in
  `.env.example`), or `TestTheChecklistNamesEverySettingTheServerReads` or
  `TestEverySettingTheServerReadsReachesAnInstalledOrComposedServer` fails. A setting left out of either list never
  reaches a server deployed that way, and nothing says so.
- **A feature added to the terminal protocol is stripped for older peers** by its negotiated feature name. Add the name
  to the feature lists in `internal/api/private_control.go` and the worktree test that lists them.
- **A style selector with several steps can take minutes to compile** in a component with many snippets: one in
  `GafferOutcome.svelte` took 200 s of every type check and build. Write `>` where the parent is direct.
- **Browser suites** run against a built UI: `cd web && npm run build`, then
  `npx vite preview --host 127.0.0.1 --port N --strictPort` and
  `REET_UI_URL=http://127.0.0.1:N node tests/<name>.e2e.mjs`. Stop a preview by its PID; never `pkill`, which kills
  other people's runs.
- **`git fetch` before you merge `main`.** A stale local `origin/main` leaves the pull request conflicted, and a
  conflicted pull request does not start the main test workflow at all (only CodeQL runs).
- **A test that needs a fresh store opens it with `storetest.Open(t)`** (`openTemplateStore(t)` inside `internal/store`),
  which copies a database migrated once. `store.Open` runs every migration, about 2.5 s a test under `-race`: keep it for
  reopening a store and for tests of the migrations.
- **The Go suite runs in seven shards in CI** (`scripts/ci-go-shard.sh`). A new slow package should get its own shard.
  Locally, `go test ./...` is still the whole suite.
- **A pull request runs only the Go packages it can affect** (`scripts/ci-affected.py`); `main` runs them all. A test that
  reads a file outside its package must spell out the file's name or its path, or a change to that file does not run it.
- **A new browser suite goes into `web/tests/ci-terminal-ui.txt` or `ci-gaffer-settings.txt` with the seconds it takes**
  (or into a job's list in `terminal-browser.yml`), so that the shards stay the same length.
- **Do not skip, retry or lengthen a timeout to get green.** Find the cause. Known unstable tests, with an owner and a
  date, are in [docs/handoffs/flaky-tests.md](docs/handoffs/flaky-tests.md).
