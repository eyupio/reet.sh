## CI-FASTER-4: a pull request runs what it can affect, once, in shards of the same length (27 December 2026)

Why. The checks of a pull request took about 35 minutes. On #1400 (every job's start and end, 27 December): `gaffer-settings (1)`
35 minutes, `shared native view (1.19.5)` 26, `offline (native)` 24, `benchmarks` 22, `terminal ui (3)` 20, macOS 13, the Go shards 10.

What was found.

- Jobs on the self-hosted pool waited 8 minutes to start by the median and 21 at worst (70 jobs, 100 runs that morning).
  GitHub's runners started every job within 22 seconds, with up to 42 running at once.
- The browser lists were dealt out by turns, so the shards of one list took 9, 15 and 19 minutes.
- Path filters were coarse. A change to the web client alone ran every Go test, a change to Go alone ran every browser
  suite, which stubs the server, and a handoff entry, which every pull request has, built the docs site.
- Work ran twice: `binary release` built and checked every web and Go change that other workflows check, and a race build of `internal/api` for one test in
  `structured worktree`.

What changed.

- `scripts/ci-affected.py` lists the Go packages a pull request can affect: those that import what changed, and those whose
  tests name the changed file. The shards run those. A push to `main` and a release run everything.
- Go shards: `internal/api` has four, of two processes each, and `internal/gaffer`, under a minute of tests a half, is one shard.
- Each package's Go shards have a compile cache of their own. They shared one with jobs that never build for the race detector,
  so an `internal/api` shard compiled for 145 seconds before its first test. The first run after `go.mod` changes still does. The tests themselves always run (`-count=1`), never an old result from that cache.
- `TestAnUpdatedMachineMakesItsTemplateAgain` failed one run in nine: its cases run in random order, and the `--setup` one left
  its mark on the template when it came last. The step after them now sets every setting they change.
- `terminal ui (real)` failed on this pull request, and its phone size was in `flaky-tests.md`: both read the terminal's size on
  the way to its last one. Maximising sends 118, sometimes 147, then 143 columns, logged from the browser's own messages. The
  test now reads a size again when a newer one has been sent. With six runs at once, 2 of 6 failed before and none of 12 after.
- `TestOwnerAndAdminChangesNeedASignedInBrowser` downloaded the real OpenCode archive, 34 seconds in CI. It uses the mirror
  tests' small one now. `TestPrivateControlKeepsTheLinkForEveryMachineAnswer` waits 0.7 seconds for each of 20 answers, side by side now.
- `run-browser-suites.sh --list` shares suites out by the seconds written beside them. `terminal ui` has eight shards of about
  5.3 minutes of suites each; `gaffer-settings` has six, of 7.4 minutes each
  (three, of 14.8). Each also builds the client and installs Chrome, 2 to 3 minutes, so on a day when the pool has no free runner
  the six wait longer for one and the gain is smaller.
- `start-page.e2e.mjs`, the longest suite at 495 seconds, is four: `start-page`, `start-page-chat`, `start-page-shell` and
  `start-page-setup`, with what they share in `helpers/startPage.mjs`. Every line of the old suite is in one of them, once.
- `desks.e2e.mjs`, 409 seconds, keeps its tests in one file, in parts. CI runs `desks-tabs`, `desks-panes`, `desks-starts` and
  `desks-bars`, which name the parts they run; `desks.e2e.mjs` alone still runs them all, and `REET_DESKS_ONLY` takes any one.
- `terminal ui (real)` is its own workflow (`terminal-real.yml`), so `terminal-browser.yml` starts only for the web client.
- `offline (native)` runs on a pull request only when Go, a script or a workflow changed. The container leg drives the same flow.
- `structured worktree` is a step of `shared native view (1.19.5)`, which has compiled the package already.
- `benchmarks` skips a package whose test binary is the same, byte for byte, on both sides.
- `binary release` on a pull request starts for packaging files and `cmd/` only.
- `docs` ignores the directories that the site leaves out. The macOS service job is two jobs.
- No test was removed, skipped or given a longer limit. What a pull request does not run, `main` does.

What this gives up. A pull request can pass and `main` then fail, where a test depends on a file in a way that neither its
imports nor its text show. A break that only the release build or the native offline leg would see is also found on `main`.

Decided by the owner. The jobs still on the pool (`gaffer-settings`, `offline (native)`, `benchmarks`, `shared native view`,
`docs`) stay there. They are now the slowest by far, for the wait and the speed of the runners.

Checked, on a 4 CPU cloud machine. `api-1` passed in two processes under `-race` when it was half the package, and the eight parts now name each of the
1,612 tests of `internal/api` once. The lists' shards add up to 317 to 319 and 439 to 444 seconds and hold every suite once. For 31
recent merges, `ci-affected.py` runs no Go package for the 9 that a Go test cannot see, and all 64 for the one that touched
`mcp/`. A benchmark run with a change to `internal/terminalbroker` measured it and `internal/api`, which imports it, and
skipped `internal/store`. actionlint finds nothing. Not checked here: the jobs themselves, which only CI runs, and this pull request
changes nearly every workflow, so it starts nearly all of them.
