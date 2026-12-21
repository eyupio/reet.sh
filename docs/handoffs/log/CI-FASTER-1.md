## CI-FASTER-1: the Go shards and the benchmark job stop repeating the same setup (21 December 2026)

Why. A pull request that touches Go waited 34 to 39 minutes for `image` (the `api-2` shard was the last each time) and 41
minutes for `benchmarks`. The time went on setup, not on the tests.

What was found, from CPU profiles of the race builds.

- `store.Open` runs the whole schema and every migration, about 2.5 s under `-race`. `storetest.Open` (a copy of a database
  migrated once per test binary) already existed and most packages used it, but 40-odd test files still called
  `store.Open(t.TempDir())`, among them the one fixture every `internal/gaffer` test uses (57% of that package's time).
- The race detector was also instrumenting `modernc.org/sqlite/lib`, SQLite's C code translated to Go. That was more than
  half of a store test's time.
- The store benchmarks looped over `b.N`, so Go ran the setup again (up to 620 writes, each a disk sync) for every probe of
  every sample. A store sample took about 95 s on the pool for six benchmarks of 1 s.
- `terminal ui (1)` ran `npm run check` (130 s), which `checks` in `image.yml` already runs for the same paths.

What changed.

- Tests that want a fresh store use the template. Tests that reopen a store, or test a migration, still use `store.Open`.
  `AGENTS.md` says which to use.
- `scripts/ci-go-shard.sh` builds `modernc.org/sqlite/lib`, and only that package, without the race detector
  (`-gcflags=modernc.org/sqlite/lib=-race=false`). **What this gives up:** a data race inside SQLite's own translated code
  would no longer be reported. reet's code, the SQLite driver around that package and every other dependency are still
  instrumented, and SQLite's locks are `sync.Mutex`, so the detector still sees them.
- The store benchmarks use `b.Loop`, which runs the setup once a sample.
- `terminal ui (1)` no longer runs the web check, and a few lines of `ci-terminal-ui.txt` and `ci-gaffer-settings.txt`
  swapped places so the three shards of each take about the same time (by the 21 December timings: 695/403/573 s to
  573/526/573 s, and 553/461/638 s to 553/551/548 s). Each list holds the same suites as before.
- No test was removed, skipped or given a longer limit. The shards and their names are the same.

Checked, on a 4 CPU cloud machine, under `-race`, everything passing.

- `internal/gaffer` whole: 334 s with the template alone (its two shards took 1,013 s and 1,620 s on GitHub's runners).
- `internal/api` halves, run side by side: 624 s and 713 s with the template, 449 s and 436 s with SQLite uninstrumented too
  (1,491 s and 1,907 s on GitHub's runners).
- With both changes: `internal/store` whole 108 s (841 s on GitHub's runners), `internal/backup` 114 s (822 s), `cmd/reet` 26 s
  (203 s).
- Part of `internal/store` (`^Test[M-P]`): 151 s, and 57 s with SQLite uninstrumented.
- A deliberate race in a scratch store test is still reported with the new flag.
- The store benchmarks give the same times and allocations with `b.N` and `b.Loop`.

Left for later.

- `hostedMCP` (`internal/api/mcp_server.go`) builds a server for each request and gives the SDK a schema cache, but the cache
  is keyed by `*jsonschema.Schema` and the tools' schemas are maps, so it never hits: every MCP request resolves every tool's
  schema again. It is the largest single cost left in the MCP tests, and it is paid in production too. Giving the tools
  parsed schemas once would fix it; it changes how `tools/list` is encoded, so it was not done here.
- `binary release` runs the same six shards as `image` on every push to main. It was left, as the gate before publishing.
- The benchmark job's gain shows in full only after this merges, because it also measures the base branch.
