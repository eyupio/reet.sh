---
name: reet-faster-ci
description: Make GitHub Actions checks faster and cheaper. Use when they are slow, pull requests wait a long time for checks, jobs queue for runners, workflow minutes cost too much, small or docs-only changes run the whole suite, or someone asks to speed up, shard, cache or audit CI. For any language, on GitHub-hosted, larger or self-hosted runners.
---

# Faster CI

A pull request waits for its **longest chain of jobs**, and each link is time waiting for a runner plus time
running. Measure both, shorten that chain, measure again. Speed that comes from a check quietly not running is a
fault: every step says what still catches the mistake.

**Asked to make CI faster:** do the work on a branch, check it, report it. **Asked to audit or advise:** measure and
report in the same order, and change nothing.

Read when you reach them: [recipes.md](recipes.md) (tested workflow and shell to adapt), [stacks.md](stacks.md)
(affected tests, sharding, caching and slowest tests for each language and build tool), [runners.md](runners.md)
(sizes, limits, prices), [feedback.md](feedback.md) (at the end, if a rule here was wrong or missing). Without these
files, the rules here are enough.

## 1. Measure first

Look in the repository's CI docs and agent guidance for a "CI speed notes" section from an earlier run. Start from what it
tried and rejected, and measure again: its figures are old.

`python3 ci-timings.py --repo OWNER/NAME --save before.json` prints waiting, running, which job ends last, and the
slowest jobs and steps. Without the script, read `gh api "repos/O/N/actions/runs/ID/attempts/1/jobs?per_page=100"`:
waiting is `started_at - created_at`, running is `completed_at - started_at`. Take about 20 finished pull requests,
without cancelled runs and jobs. Save the figures, because GitHub deletes old runs. If you cannot reach GitHub, use
timings kept in the repository, or time the suites by CPU time, because a busy machine distorts wall time.

A merge queue runs everything a second time: measure it too (`--event merge_group`) and report the sum. If publishing is
slow, measure `--event push --branch main`. Then run the project's lint, build and tests once **before you edit**, and
note what already fails and how many tests there are.

Write down the chain that ended last, such as `wait 9 + test 24 + wait 9 + e2e 40`. Then go to its
biggest part:

| Biggest part | Go to |
| --- | --- |
| Waiting for a runner | Step 2, then "Which runners" |
| A job waiting for another whose result it does not use | Step 3 |
| Small changes running everything | Step 4 |
| One long step or one slow suite | Step 5, then 7 |
| Installs, compiling | Step 6 |
| Images, checkouts | Images and Checkouts in recipes.md |

After each change work out the chain again.

## 2. Stop runs nobody needs

- Cancel a pull request's older run when a new push arrives: one group for each pull request, and
  `cancel-in-progress: ${{ github.event_name == 'pull_request' }}`. **Never cancel the default branch.** Stop the run of a
  pull request that closes from a separate workflow (recipes.md), not by adding `closed` to this one.
- `on: [push, pull_request]` runs everything twice. Use `push` on the default branch, plus `pull_request`, plus
  `merge_group` if there may be a queue. Keep any tag or release branch that something publishes from: a `branches:`
  filter alone stops every tag run, and nothing says so.
- Two workflows, or two jobs in one, often run the same check or build the same target. Before you delete one, compare
  its checkout depth, services, env and runner with the other's, then plant a fault and see the survivor fail.
- Group dependency updates, so ten bumps are one run.

## 3. Break false dependencies

`needs:` is for a result the job uses. Lint, type checks and unit tests should run beside the browser suite, not in
front of it. If a job needs only the build from a long job, give the build its own job and pass it as an artifact.
Split a job that runs lint, types, unit, build and image one after another whenever it is on the longest chain. The
price: a pull request with a lint error now also spends browser time.

## 4. Run only what a change can affect

One small `plan` job maps changed paths to parts, and each job asks it. Follow the scope script in recipes.md:

- **Unknown means everything**: a path no rule names, a base that cannot be read, the workflow, its scripts,
  lockfiles and shared config. Use `git diff --no-renames`, or a file moved out of `src/` disappears.
- **Scope every part, not only docs.** A change to one service or language runs that part and what depends on it.
- **Look for cross-reads before you exclude anything.** Search the tests for files they open outside their own
  folder: a fixture, a schema, another language's source, a Markdown file. Those paths belong to both parts.
- Separate what ships from what only tests it: a changed unit test needs no browser run or image.
- **The default branch runs everything**, or the merge queue does. That is what makes a narrow pull request safe.
- Before you change a job's checkout depth, find the scripts in it that read git history. Many pass on a shallow clone
  by comparing nothing.

Inside a part, use the tool's own selection or its result cache if it has one (stacks.md). A wrong selection is
silent in almost every tool.

## 5. Make the slow thing cheap

Before you add runners, list the slowest tests and steps, and profile the worst. The usual finds:

- **Set-up repeated for every test**: migrations, seeds, sign-in. Do it once, then copy it: a template database, a
  copied SQLite file, saved sign-in state.
- **Instrumentation on code that is not yours**: a race detector, sanitizer or coverage inside a vendored or
  machine-translated library. Exclude that one package by exact name, never the vendor's whole tree.
- Production-strength password hashing in tests; fixed sleeps; real network calls; one pathological file.
- The same program compiled in two jobs, or in a job and again in an image: compile once, hand the files on.
- Work CI throws away: coverage, screenshots, every platform on a pull request. Keep one, and leave
  the rest to the default branch. Build arm64 on arm64 runners, not under emulation.
- Tools that count the host's CPUs in a small container. Set workers and memory.

## 6. Reuse

Key each cache on what it contains: lockfile, tool version and kind of build. Let the default branch write and pull
requests read. Then **prove it hits** in the second run's log (`(cached)`, `FROM-CACHE`, `CACHED`, restored size):
a cold fallback only warns. Drop a cache that takes as long to load **or save** as the work it spares.

## 7. Split what is still longest

1. Balance by **recorded seconds**, longest first into the emptiest shard. Most built-in `--shard` flags
   count files or tests, not time.
2. No shard is shorter than its longest file, so split or shorten that file first.
3. Take the file list from the disk, not from the timings file, so a new test cannot be missed.
4. Stop when the longest shard is about as long as the next job, or one more would save less than a minute.
5. Merge shards again when set-up plus waiting outweighs what they save. That is common once step 5 is done, so if you
   had to size them from old times, say so and measure again.

## Which runners

| Runners | What decides |
| --- | --- |
| GitHub-hosted, public repository | Free and they start at once: split widely, up to the account's limit on jobs at a time. |
| GitHub-hosted, private repository | Every job is billed, rounded up to a minute, and repeats its set-up. Do steps 2 to 6 first, group short checks in one job, then say what each extra shard costs a month. |
| Larger hosted | Pays when one step uses all the cores. A single-threaded suite gets dearer, not faster. |
| Self-hosted | Slots are scarce. Fewer, fuller jobs beat many short ones. Caches can live on the host's disk. Compare a job across hosts before you blame the code. |
| Both | Put `plan` and the gate on a hosted runner, so that no change queues twice for seconds of work. Do it if any workflow already uses one. If none does and you cannot ask, do it and tell the user: where hosted runners are blocked, this pull request's own checks will hang and show it before anything merges. |

Read the visibility and labels; do not assume.

## What must stay true

Check each one before you finish, and say so in the report:

- [ ] **One required check that always reports.** A gate job with `if: always()` needs every other job and fails on
  anything but success, or a skip that `plan` asked for. Without `always()` it is skipped when a job fails, and
  GitHub counts skipped as passed. A `paths:` filter on a required workflow leaves the check pending for ever.
- [ ] Required names are unchanged. With several, keep a gate for each name. Search the tests for the workflow's file
  name too: some repositories have tests that hold its runners and jobs.
- [ ] Every test runs in exactly one shard. Compare the lists, do not assume.
- [ ] An older run cannot publish over a newer one, and a busy day cannot stop publishing. Queue default-branch runs
  in one group. Old runs can be started again, so whatever moves a tag, a `latest` image or a deployment refuses when
  what is live is newer than its own commit, and only then. "Publish only if I am the newest" never publishes on a
  busy branch.
- [ ] Write permissions and secrets sit on the one job that uses them, not on the workflow.
- [ ] The merge queue still works: `merge_group` is a trigger, and it runs everything.
- [ ] Every job has `timeout-minutes`, two to three times its longest pass. Leave a deployment alone without timings.
- [ ] No test was skipped, retried or given longer to get green. Parallel runs expose races: fix the cause.
- [ ] No cache that a pull request can write feeds a release. If forks can reach self-hosted machines, tell the user:
  only the approval setting stops that, because a fork can edit the workflow.

## Check it, then report

Run `actionlint`. It may not know new keys (`queue`, `cache-mode`, `parallel`) or your own runner labels: look those
up instead of removing them. Run the scope script against a docs change, one change for each part, a moved file, an
unknown path and a missing base. Run each test command you changed. If the suite cannot run here, try the change in a
small stand-in project, and say so. The pull request that changes CI runs everything on cold caches,
so judge the gain by the next few, with the script again.

Open with the result in one sentence, then anything to know before merging (it publishes or deploys, or it needs
hosted runners). Then, briefly (an audit gives its recommendations in place of 2 and 3, ranked, each with its
estimated saving and risk, and what is not worth doing):

1. **Before**: median and 90th percentile, split into waiting and running, and from how many pull requests.
2. **After**: measured, or marked "estimate" with the sum behind it. Fewer than 10 runs is a sample.
3. **What changed**, biggest gain first, one line each.
4. **What this gives up**, and what catches it instead ("a pull request no longer runs X; the default branch does").
5. **For you to do**: anything that already failed before you started, settings only they can see, runner count, cost,
   and how to measure it again.

If you changed CI, also ask to add "CI speed notes" to the branch for the next run: date, chain before and after, what
worked, what was rejected and why. Under 20 lines, in place of older notes, in the CI docs, else the agent guidance, else a
new `docs/ci.md`. Without a yes, only offer them in the report.

## Common mistakes

| Mistake | Instead |
| --- | --- |
| Adding shards to a pool that is already full | Remove work first; more jobs only lengthen the queue |
| Scoping the default branch to the last push | Run everything, or compare with the last run, and run everything if that one failed |
