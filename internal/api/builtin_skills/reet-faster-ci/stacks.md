# Commands for each stack

Read only the sections for the repository you are in. Checked against each tool's documentation in December 2026; look
at the version the project uses, and use its own scripts and wrappers when it has them.

**Two things hold for every tool here.** A tool that compares with a base needs history: `fetch-depth: 0` with
`filter: blob:none`, or the exact base commit. And what a tool cannot see (a file read at run time, a program a test
starts, an environment variable, a service) is missed **silently, with exit 0**. Run everything on the default branch.

## JavaScript and TypeScript

| Tool | Only what changed | Split over jobs | Slowest |
| --- | --- | --- | --- |
| Vitest | `vitest run --changed origin/main` | `--reporter=blob --shard=1/3`, then `--merge-reports` | `--reporter=json`, sort by duration |
| Jest | `jest --changedSince=origin/main` | `--shard=1/3` | `--json`, sort by duration |
| node:test | none | `--test-shard=1/3` | sort `duration_ms` |
| Playwright | `--only-changed=origin/main`, not as a gate: it follows the tests' imports, not the app | `--reporter=blob --shard=1/4`, then `merge-reports --reporter html <folder>` | `reportSlowTests: { max: 10, threshold: 15000 }` |
| Cypress | none: build the list, pass `--spec` | `--shard 1/3` (16.7 and later, without `--record`), else `--spec` with each job's own list, or `--record --parallel` with its Cloud | per-spec times in the output |

- Apart from Cypress with its Cloud, these split by **number of files** (Playwright: by number of tests, files kept
  whole), not by time. Use the shard script in recipes.md, or a custom sequencer (Vitest `sequence.sequencer`, Jest
  `testSequencer`).
- Playwright with `fullyParallel: true` splits by single test, which gets past one long file. Use it only if the tests
  in a file do not depend on each other. For two uneven jobs, `--grep X` and `--grep-invert X` are exact and need no
  script. Install one browser: `npx playwright install --with-deps --only-shell chromium`. Before you split a suite
  that shares a server, run each shard alone against a fresh one: tests may lean on an earlier test or on another
  project's server. Start only the servers that shard uses.
- Vitest: `vitest doctor` (5 and later) measures whether `--no-isolate` or another pool is safe and faster for this
  suite. Add files that tests read to `forceRerunTriggers`, and repeat its defaults when you do.
- Jest: do not combine `--changedSince` with a path pattern; the pattern wins.
- `npm ci` with the package manager's own cache (`setup-node` with `cache:`; yarn and pnpm must be named). Check that
  optional native packages arrived: npm exits 0 when one fails to download.
- Type checks: `tsc --incremental` with the `.tsbuildinfo` file kept. Lint: `eslint --cache --cache-strategy content`,
  only without typed or import rules: the cache is per file, and those rules read other files, so it keeps a stale
  pass.

**Workspaces**

- Turborepo: `turbo run lint test build --affected`. On a shallow clone it runs everything, which is safe.
- Nx: `nx affected -t lint test build`, with the base from `nrwl/nx-set-shas` and
  `error-on-no-successful-workflow: true`, or it falls back to the previous commit.
- pnpm: `pnpm --filter "...[origin/main]" test`; the leading dots add the packages that depend on it. A changed root
  file selects nothing.
- Remote caches key only on declared inputs and environment. An undeclared one is a false hit.

## Python

- Slowest: `pytest --durations=20 --durations-min=1`. It lists set-up apart from the test, which shows costly fixtures.
- On one machine: `pytest -n auto` (pytest-xdist); `--dist worksteal` for uneven tests, `--dist loadscope` for costly
  module fixtures. Each worker needs its own database.
- Over jobs: pytest-split. `pytest --store-durations` on a full run, commit `.test_durations`, then
  `pytest --splits 3 --group 1 --splitting-algorithm least_duration`. The default algorithm loses or repeats tests if the
  order is random.
- Affected: pytest-testmon. It sees Python only: a changed JSON fixture or a script run as a subprocess selects nothing.
- Install with `uv` (`setup-uv`, cache on); pip's cache holds downloads, not installs. Django: `manage.py test
  --parallel`, or pytest-django with `-n auto`, and a fast password hasher in the test settings.

## Go

- Results are cached by package, but `-count=1` neither reads nor writes them. Leave it out, and on the default branch
  run `go clean -testcache` first: that runs every test and saves fresh results. The cache keys files a test opens on
  size and **modified time**, so a fresh checkout misses. Set each tracked file's time from a hash of its content (a
  date in the past), only when `CI=true`. Always run the packages whose tests start other programs: Go cannot see what
  those read.
- Affected: `go list -deps -test -json ./...` turned round, plus files that tests name. No built-in option.
- Split: packages by seconds from `go test -json`. Slowest: `gotestsum tool slowest --num 20 --jsonfile t.json`.
- `-race` over a large translated library: `-gcflags=<exact/package>=-race=false` for that one package,
  such as `modernc.org/sqlite/lib` (the driver, `modernc.org/sqlite`, stays checked). Excluding its
  vendor's whole tree reports races that are not there.
- `setup-go` keys its cache on `go.mod`, and the entry does not refresh when only source changes. Give race and plain
  builds different keys through `cache-dependency-path`.

## Rust

- `cargo nextest run --workspace --partition slice:1/3`. Build once and share:
  `cargo nextest archive --workspace --archive-file t.tar.zst`, then `cargo nextest run --archive-file t.tar.zst`.
- Affected: `cargo nextest run -E 'rdeps(crate-that-changed)'`; you map files to crates. nextest does not run doctests:
  keep `cargo test --doc`.
- `Swatinem/rust-cache@v2` with `save-if` on the default branch only; it caches dependencies, not your crates. `sccache`
  with `CARGO_INCREMENTAL=0` for shared compiled crates. Do not cache `target/` whole.
- Slowest compiles: `cargo build --timings`. Slow tests: `slow-timeout = "10s"`. Run `clippy` instead of `check`, not as
  well as it.

## Java, Kotlin and Android

- Gradle: first declare what tests read from outside their module, or the next step replays old passes. Environment
  variables, native libraries and shared fixtures are not tracked unless you say so:
  `tasks.withType<Test>().configureEach { inputs.files(rootProject.file("../shared")); inputs.property("API",
  providers.environmentVariable("API").orElse("")) }`. A plain `System.getenv` that finds nothing fails the build.
- Then `org.gradle.caching=true` and `org.gradle.parallel=true`, and no `--no-build-cache` or `--rerun-tasks` in CI.
  Tests of unchanged modules come back `FROM-CACHE`, which is Gradle's way of running only what changed. Drop `clean`:
  it is wasted work, though the cache survives it.
- `gradle/actions/setup-gradle` keeps the cache, and by default only the default branch writes it. There, use
  `cache-write-only: true`, so that its full run really runs. From version 6 the default cache is a commercial
  product, free for public repositories and in preview for private ones; `cache-provider: basic` is the open one,
  without write-only mode. A configuration cache helps little on a runner that is thrown away.
- Split: a set of `:module:test` tasks for each job. Inside a module, `maxParallelForks`. Leave the test-retry plugin
  off.
- Out of memory: separate compile and test, `--max-workers=2`, lower `-Xmx`, before you raise a timeout.
- Android devices: `-e numShards 4 -e shardIndex 0`. Run JVM tests and lint on Linux.
- Maven: `mvn -T 1C verify`; `mvn verify -pl :changed -am -amd`, where `-amd` adds the modules that depend on it (`-am`
  alone misses them). The build cache extension does not key on flags, so `-DskipTests` can store a pass that never ran.

## .NET

- Build once, then `dotnet test --no-build`. Affected projects: `dotnet affected --from origin/main`, which exits 166
  when nothing changed. Split with `--filter`, one set for each job. Slowest: `--show-slowest-tests 10`
  (Microsoft.Testing.Platform 2.4 and later).

## Ruby

- `parallel_rspec -n 4 --only-group 1 --group-by runtime --runtime-log <file>` for each job. Name `--group-by runtime`,
  because `--only-group` changes the default to file size. knapsack does the same from a committed report.
- Slowest: `rspec --profile 20`. `--only-failures` is not affected-test selection.
- Roll each example back instead of truncating, and load seeds once before the suite. System specs can use
  transactional tests too, because Rails shares the connection with the server it starts. Call
  `ActiveRecord::Base.connection_pool` before a `clean_with(:truncation)` in `before(:suite)`: until that class is
  loaded (loading the application does not do it), it cleans nothing and the seeds pile up. Expect to fix examples
  that need a real commit or a fixed id.
- `has_secure_password` is already cheap in the test environment unless something raises its cost. Code that calls
  BCrypt itself needs `BCrypt::Engine.cost = BCrypt::Engine::MIN_COST` in the test set-up. Keep `tmp/cache` for
  bootsnap with `BOOTSNAP_REVALIDATE=1`, because a fresh checkout changes every file's time.
- `setup-ruby` with `bundler-cache: true` works without a committed `Gemfile.lock`, but then its key changes whenever a
  gem has a new release. It does not save from a merge queue.

## PHP

- `paratest -p$(nproc)`; over jobs `--shard=1/3 --shard-test-distribution=duration` (7.29 and later, which needs PHP
  8.4; `round-robin` before that). Every shard must read the same history file, or tests are skipped or run twice.
  Turn Xdebug off, and use PCOV on the one job that needs coverage.

## Swift and Xcode

- `xcodebuild build-for-testing` once, then `test-without-building -only-testing:<Target>` for each job. macOS runners
  are few and dear: run package tests that do not need Apple frameworks on Linux.

## Docker

- `cache-from` and `cache-to` with `type=gha,mode=max,scope=<image>`, or a registry cache if 10 GB is too small.
  Lockfile and install above the source copy, a tight `.dockerignore`, and unrelated stages side by side.
- On a pull request build one architecture and do not push. Each architecture on its own runner, joined afterwards with
  `docker buildx imagetools create`.

## Bazel

- `bazel test //...` with a remote cache already skips what did not change. Use read-only access for untrusted runs
  (`--remote_upload_local_results=false`). Tools outside the workspace are not part of the key.

## Anything else

Look for four things in the tool's own help: select by change, split or shard, cache, and time each test. If it has
none, use the scope script by folder, the shard script with recorded seconds, a cache keyed on the lockfile, and the
timestamps in the job log.
