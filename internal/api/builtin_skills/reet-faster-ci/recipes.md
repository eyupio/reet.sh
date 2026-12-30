# Recipes

Working pieces to adapt. Rename the parts (`web`, `api`, `e2e`, `image`) to the repository's own. Keep the house style:
if the project writes its CI scripts in another language, port these.

## The shape of the workflow

```yaml
name: CI
on:
  push: { branches: [main] }
  pull_request:
  merge_group: # for a merge queue. Keep it if you cannot tell whether there is one

permissions: { contents: read }

concurrency: # one group per pull request, one for the default branch
  group: ${{ github.workflow }}-${{ github.event.pull_request.number || github.ref }}
  cancel-in-progress: ${{ github.event_name == 'pull_request' }}

jobs:
  plan:
    runs-on: ubuntu-latest # ubuntu-slim costs a third in a private repository
    timeout-minutes: 5
    outputs: # one for each job the plan can turn off, with the job's own name
      web: ${{ steps.scope.outputs.web }}
      api: ${{ steps.scope.outputs.api }}
      e2e: ${{ steps.scope.outputs.e2e }}
    steps:
      - uses: actions/checkout@v7 # or the version the repository already uses
        with: { fetch-depth: 2 } # the merge commit and its parents, so HEAD^1 is the base
      - id: scope
        run: bash scripts/ci-scope.sh | tee -a "$GITHUB_OUTPUT"
        shell: bash # with pipefail, which the default shell lacks

  web:
    needs: plan
    if: needs.plan.outputs.web != 'false' # not == 'true': an output nobody set must run the job
    runs-on: ubuntu-latest
    timeout-minutes: 15
    steps:
      - run: echo lint, types and unit tests

  api:
    needs: plan
    if: needs.plan.outputs.api != 'false'
    runs-on: ubuntu-latest
    timeout-minutes: 15
    steps:
      - run: echo tests

  e2e:
    needs: plan # not web: it does not use what web makes
    if: needs.plan.outputs.e2e != 'false'
    runs-on: ubuntu-latest
    timeout-minutes: 30
    strategy:
      fail-fast: false
      matrix: { shard: [1, 2, 3] }
    steps:
      - uses: actions/checkout@v7
      - run: |
          files=$(bash scripts/ci-shard.sh "$SHARD" "$SHARDS")
          # Playwright reads a name as a pattern, and drops one that matches nothing without a word.
          # shellcheck disable=SC2001,SC2016
          sed 's/[][()+?.*^${}|\\]/\\&/g' <<<"$files" | tr '\n' '\0' | xargs -0 npx playwright test
        shell: bash
        env:
          SHARD: ${{ matrix.shard }}
          SHARDS: ${{ strategy.job-total }} # only while shard is the one matrix key; else write the number of shards

  ci: # the one required check. Keep the name branch protection already knows
    needs: [plan, web, api, e2e] # every job above
    if: always()
    runs-on: ubuntu-latest
    timeout-minutes: 5
    steps:
      - env:
          NEEDS: ${{ toJSON(needs) }}
        run: |
          jq -r 'to_entries[] | "\(.value.result)\t\(.key)"' <<<"$NEEDS"
          # A skipped job passes only when the plan turned that job off.
          jq -e '.plan.outputs as $plan | to_entries
            | all(.value.result == "success" or (.value.result == "skipped" and $plan[.key] == "false"))' <<<"$NEEDS"

  publish:
    needs: ci
    # In full, because a skipped job further up skips this one too when the condition has no status function.
    if: ${{ !cancelled() && needs.ci.result == 'success' && github.event_name == 'push' }}
    runs-on: ubuntu-latest
    timeout-minutes: 20
    permissions: { contents: read, packages: write } # here, not on the workflow
    steps:
      - run: echo build and push
```

**Several required names today** (`test` and `e2e`, say): keep them, with one gate for each. The gate gets the old
name through `name:` and a job id of its own, so the work jobs keep the ids that match the plan's outputs. Together
the gates must need every job, and `publish` must need every gate and check that each one is `success`. A matrix job
reports as `e2e (1)`, so without such a gate a required `e2e` waits for ever.

```yaml
  e2e-gate:
    name: e2e # what branch protection asks for; give the work job another name, such as "browser"
    needs: [plan, e2e]
    if: always()
```

**A pull request that closes** should stop its run, from a second file (one for each workflow). If the workflow above
listened for `closed`, it would leave a skipped `ci` on the commit, GitHub would count that as passed, and a reopened
pull request could be merged:

```yaml
name: CI closed
on:
  pull_request: { types: [closed] }
permissions: {}
concurrency:
  group: CI-${{ github.event.pull_request.number }} # as above: that workflow's `name:`, or its path if it has none
  cancel-in-progress: true
jobs:
  stop: # never the name of a required check
    if: github.event.action != 'closed' # always skipped: joining the group is what cancels the run
    runs-on: ubuntu-latest
    timeout-minutes: 5
    steps:
      - run: "true"
```

**A default branch that queues** keeps one run going and one waiting, and a newer push replaces the waiting one. That is
right when the newest result is what matters, and nothing older publishes last
unless somebody re-runs an old run. Merges in between are tested together
with the next. If every merge needs its own result, group by `github.sha`, or give the default branch a workflow file of
its own with `queue: max` (up to 100 wait their turn; GitHub refuses it beside `cancel-in-progress: true`).

Runs overlap with `github.sha`, and an old run can always be started again. So whatever moves a tag or deploys must
refuse to go **back**. Do not ask "am I the newest commit?": on a branch that moves faster than its CI the answer is
always no, and nothing is published at all.

```yaml
  publish:
    concurrency: { group: publish-latest, queue: max } # the default queue lets an older run replace the newest one waiting
    steps:
      - id: order
        env:
          GH_TOKEN: ${{ github.token }}
          LIVE: ${{ steps.live.outputs.sha }} # your step reads the image's revision label or the deployment, and must fail if it cannot
        run: |
          status=ahead # nothing published yet
          [ -z "$LIVE" ] || status=$(gh api "repos/$GITHUB_REPOSITORY/compare/$LIVE...$GITHUB_SHA" --jq .status)
          echo "status=$status" >> "$GITHUB_OUTPUT" # behind: what is live is newer than this commit
      - if: steps.order.outputs.status != 'behind'
        run: echo move the tag
```

## Scope: `scripts/ci-scope.sh`

```bash
#!/usr/bin/env bash
# Says which jobs a pull request needs, as name=true or name=false. Whatever it does not know runs everything.
set -euo pipefail
jobs="web api e2e"
everything() { for job in $jobs; do echo "$job=true"; done; exit 0; }

[ "${GITHUB_EVENT_NAME:-}" = pull_request ] || everything # the default branch and the merge queue run it all
git rev-parse -q --verify HEAD^2 >/dev/null || everything # not a merge commit, so HEAD^1 is not the base
files=$(git diff --name-only --no-renames HEAD^1 HEAD) || everything
[ -n "$files" ] || everything

web=false api=false e2e=false
while IFS= read -r file; do
  case $file in # the first match wins: exceptions go above the folder they live in
    shared/prices.json) web=true api=true e2e=true ;; # the API's tests read it too
    web/tests/e2e/*) web=true e2e=true ;; # web, because lint and types cover these files too
    web/tests/*) web=true ;;
    web/*) web=true e2e=true ;;
    api/tests/*) api=true ;;
    api/*) api=true e2e=true ;;
    docs/* | README.md | CONTRIBUTING.md) ;; # searched: no test, build or image reads these
    *) everything ;; # workflows, scripts, lockfiles at the root, a new folder
  esac
done <<<"$files"
echo "web=$web"
echo "api=$api"
echo "e2e=$e2e"
```

If a pull request has a check for documents (links, a changelog rule), that is one more job, on for `docs/*`.

Test it as code, in the same pull request, by running it on real commits:

```bash
#!/usr/bin/env bash
set -euo pipefail
script=$(realpath "$(dirname "$0")/ci-scope.sh")
cd "$(mktemp -d)"
git init -q -b main . && git config user.name t && git config user.email t@example.com && git config commit.gpgsign false
mkdir -p web/src docs && echo a >web/src/a.ts && echo d >docs/d.md && git add . && git commit -qm base

try() { # try "what it is" "the jobs expected" a command that changes files
  local name=$1 want=$2 got; shift 2
  git checkout -qb change main && "$@" && git add -A && git commit -qm change
  git checkout -qB merged main && git merge -q --no-ff -m merge change
  got=$(GITHUB_EVENT_NAME=pull_request bash "$script" | sed -n 's/=true$//p' | xargs)
  git checkout -q main && git branch -qD change
  [ "$got" = "$want" ] || { echo "$name: wanted '$want', got '$got'"; exit 1; }
}
add() { mkdir -p "$(dirname "$1")" && echo x >"$1"; }

try "a document" "" add docs/new.md
try "web source" "web e2e" add web/src/b.ts
try "an API test" "api" add api/tests/t.py
try "source moved into docs" "web e2e" git mv web/src/a.ts docs/a.md
try "a path nobody named" "web api e2e" add new-folder/x
try "the workflow" "web api e2e" add .github/workflows/ci.yml
all_on() { [ "$(GITHUB_EVENT_NAME=$1 bash "$script" | grep -c '=true$')" = 3 ] || { echo "$2 must run everything"; exit 1; }; }
all_on pull_request "a commit with no parent"
add docs/more.md && git add -A && git commit -qm more
all_on pull_request "a head that is not a merge commit"
all_on push "the default branch"
echo "ci-scope: all cases pass"
```

**If the default branch is scoped too**, compare with the last run that was not replaced in the queue, not with
`github.event.before`: a replaced run never tested its files. And **if that run failed, run everything, and publish
again**. Compare with the failed run, and an unrelated push comes out green with the fault still in. Compare with the last
run that passed, and a revert shows no change, so a build that the failed run had already published stays live. Needs
`actions: read` and enough history. No answer means everything:

```bash
gh api "repos/$GITHUB_REPOSITORY/actions/workflows/ci.yml/runs?branch=main&status=completed&per_page=100" \
  --jq '[.workflow_runs[] | select(.event == "push" or .event == "workflow_dispatch")
    | select(.run_number < '"$GITHUB_RUN_NUMBER"')
    | select(.conclusion == "success" or .conclusion == "failure" or .conclusion == "timed_out")]
    | max_by(.run_number) | select(.conclusion == "success") | .head_sha // empty'
```

**Reusing a pass.** A job can also be skipped when an earlier run had identical files for it and **that job itself
ended in `success`** there; a green run in which the job was skipped proves nothing. List recent successful runs, read
their jobs, fetch the head with `--depth=1 --filter=blob:none`, and test `git diff-tree -r --quiet "$sha" HEAD -- <the
job's paths>`. Count only `push` runs, never a fork's. Any failure on the way must leave the job on, and tests that
depend on the date still need a scheduled run.

## Shards of equal time: `scripts/ci-shard.sh`

```bash
#!/usr/bin/env bash
# Prints the test files of shard $1 of $2: longest first, each into the emptiest shard so far.
# scripts/ci-test-times.txt holds "seconds path" lines. They only balance: a file without one counts as 60 s.
set -euo pipefail
n=$1 of=$2 times=$(dirname "$0")/ci-test-times.txt
found=$(find tests/e2e -name '*.spec.ts' | sort)
[ -n "$found" ] || { echo "no test files found" >&2; exit 1; }
mine=$(awk -v times="$times" '
  BEGIN { while ((getline line < times) > 0) { split(line, part, " "); sub(/^[^ ]+ /, "", line); seconds[line] = part[1] } }
  { print ($0 in seconds) ? seconds[$0] : 60, $0 }' <<<"$found" |
  sort -k1,1nr -k2 |
  awk -v n="$n" -v of="$of" '
  { to = 1; for (i = 2; i <= of; i++) if (sum[i] + 0 < sum[to] + 0) to = i; sum[to] += $1; if (to == n) { sub(/^[^ ]+ /, ""); print } }')
[ -n "$mine" ] || { echo "shard $n of $of is empty: use fewer shards" >&2; exit 1; }
printf '%s\n' "$mine"
```

Check that nothing is lost or run twice; this prints nothing when the shards add up:

```bash
diff <(find tests/e2e -name '*.spec.ts' | sort) <(for n in 1 2 3; do bash scripts/ci-shard.sh "$n" 3; done | sort)
```

- If the project already records times, read its file. If it has none, take the seconds from a job log.
- An empty shard must fail. Many runners take "no files" to mean "all files", and others pass with nothing run.
- Assign the list to a variable on a line of its own. In `run-tests $(script)` a failing script is ignored.
- Tests that rely on what an earlier file did must stay in one shard, in order. Make them independent, or cut elsewhere.
- Estimate before you split: set-up + (total ÷ shards), but never less than set-up + the longest file.
- When one file is most of the suite and nobody knows how long its tests take, print the time of each test first.
  Split by file now, and name the split of that file as the next step.

## One set-up, many copies

- **Postgres**: migrate `app_template` once, then for each worker or test
  `CREATE DATABASE app_test_7 TEMPLATE app_template` (nothing may be connected to the template). For a server that lives
  as long as the job, `fsync=off`, `synchronous_commit=off` and `full_page_writes=off` are safe.
- **SQLite**: migrate one file for each test process and copy it for each test. For an in-memory database, restore
  from it.
- **MySQL**: load one schema dump, and truncate or roll back between tests.
- **Browser**: sign in once, save the storage state, load it in each test.

Keep the real path for tests of the migrations themselves, and compare one copied database with a fresh one, table by
table. Write the fast helper's name in the contributor guide, or new tests go back to the slow one.

## Caches

- Save on the default branch and restore on pull requests: a cache saved by a pull request can be read only by that
  pull request. If CI does not run on the default branch (a merge queue, say), nothing writes it: add a small job there
  that does. `cache-mode: read` on a job stops it writing; `none` suits a release.
- One key for each kind of build. If race, release and coverage builds share a key, the first to finish fills it and the
  others restore something useless that looks like a hit.
- A cache of **test results** must not answer for the default branch's full run: write there, do not read.
- **Self-hosted**: keep dependencies and build output on the host's disk in two separate folders (cleaning deletes whole
  folders), and fall back to the hosted cache where the folder is missing. Never build what you ship from a folder that
  pull request jobs can write.
- **Images**: see below.

## Images

First read the log of a few default-branch runs: the seconds of `exporting cache`, `exporting layers` and `pushing
layers`, and how many steps say `CACHED`. Then:

- **Compile once, outside the image.** A compile inside an image cannot use the machine's compiler cache, and often a
  release job compiles the same program again. Build the files in one job that waits for nothing, pass them as an
  artifact, and put them in place of the Dockerfile's stage of that name: `build-contexts: build=dist/images`. For
  several architectures give each file its own name (`server-$TARGETARCH`), in that stage too. An artifact loses the
  execute bit, so copy with `COPY --chmod=755`. If people build from the Dockerfile, keep one job that still does.
- **An image that only copies files in needs no layer cache.** Saving one can take longer than the build: minutes a run,
  with no step reused, in a real case.
- **An image that installs things**: `cache-to: type=gha,mode=max,scope=<image>`. Without `scope`, images overwrite each
  other's cache; without `mode=max`, build stages are not saved. Copy the lockfile and install before the source.
  GitHub can drop a layer that its cache still lists, and the build then fails: let one step read the cache with
  `continue-on-error: true`, and build without it in the next step if that one failed.
- **Gigabytes of toolchains** do not fit in the Actions cache. Use the image you last published as the cache. Layers it
  already has are then neither built nor uploaded, and machines that pull the image do not download them again.
- **Cross-compile** where the compiler can: `FROM --platform=$BUILDPLATFORM golang AS build` with `GOARCH=$TARGETARCH`.
  Without the first part the compiler itself runs under emulation.

```yaml
      - uses: docker/build-push-action@v7 # or the version the repository already uses
        with:
          target: full
          push: ${{ github.event_name == 'push' }}
          tags: ghcr.io/OWNER/tools:edge
          build-args: VERSION=${{ github.sha }}
          cache-from: type=registry,ref=ghcr.io/OWNER/tools:edge
          cache-to: ${{ github.event_name == 'push' && 'type=inline' || '' }}
```

**A version argument can make every layer new.** A stage inherits the `ARG`s of the stage it is built `FROM`, and an `ARG`
in scope is part of what each later `RUN` is cached by, even if the command never uses it. So "labels last" is not enough
in a file with several images. Give the shared steps a stage without a version, and stamp each image at its own end:

```dockerfile
FROM ubuntu:24.04 AS docker-tools
RUN echo install the docker client

FROM docker-tools AS docker
ARG VERSION=dev
LABEL org.opencontainers.image.version="$VERSION"

FROM docker-tools AS full
RUN echo install the toolchains
ARG VERSION=dev
LABEL org.opencontainers.image.version="$VERSION"
```

**Prove it before you merge**: publish once with `cache-to: type=inline`, then build again with a different `VERSION`. Every
`RUN` must say `CACHED`. Afterwards compare two published commits: the `layers` in
`docker buildx imagetools inspect --raw` have the same digests. The first run after the merge still uploads everything.

**What this gives up**: packages under a reused layer stay as they were. Pin the base image by digest and let a scheduled
update move it, and the layers above it are built afresh.

## Checkouts

`fetch-depth: 0` downloads every version of every file there has ever been. Each job that does it pays again, and jobs that
publish often do it one after another. Compare the checkout step's seconds with those of a job that takes one commit.

- A job that runs no git command, and no script that does, takes the default single commit.
- A job that needs commits (a base to compare with, a tag to move) takes them without the old files:
  `with: { fetch-depth: 0, filter: "blob:none" }`. In a repository of 500 MB that was 19 seconds in place of 164.
- **The short name of a commit changes.** `git rev-parse --short` answers with fewer characters in a smaller clone, so a
  version or an image tag made from it changes shape. Write today's length out: `git rev-parse --short=9 HEAD`.
- Use `git diff --no-renames --name-only`. Looking for renames reads files that are no longer there and fetches them, and a
  scope script that ignores a failed fetch says that nothing changed.

## Keep the workflow honest

If the repository has a test suite, add a small test that reads the workflow as YAML and checks: the gate needs every
other job, every job has a time limit, and the shards cover every test file. A job added later and left out of the gate
fails without stopping anything, and nobody sees it.
